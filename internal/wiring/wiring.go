// 部品を組み立てて動かす（種別と購読者の照合・初期オペレーター・イベントの購読・HTTP の入口）。cmd/app と結合テストの両方が使い、
// 本番と同じ組み立てをテストで通す。cmd/app に残すのはプロセスとしての起動（設定・シグナル・HTTP の Listen・Serve）だけ。
// DCB での作り直しの途中（core#220）で、初期のルールと game の購読は Step 1（core#219）の後の段から足す
package wiring

import (
	"context"
	"database/sql"
	"fmt"
	"net/http"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/starterset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventdriven"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/telemetry"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/game"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio"
)

type Config struct {
	// studio 用・game 用の DB（core#33）。テーブルは共有せず、どちらにも同じマイグレーションを流す
	StudioDB             *sql.DB
	GameDB               *sql.DB
	Version              string
	Studio               studio.Config
	Game                 game.Config
	InitialOperatorEmail string
	EventDriven          eventdriven.Options
}

type App struct {
	Handler http.Handler
	hubs    []*eventdriven.Hub
}

// HTTP の入口を返す前に Hub を動かす。止めるのは、呼び出し側が HTTP を止めた後に Stop を呼んで行う
func Start(ctx context.Context, config Config) (*App, error) {
	studioPrepared, err := rdb.Transact(rdb.WithDB(ctx, config.StudioDB), func(ctx context.Context) (preparedStudio, error) {
		return prepareStudio(ctx, config)
	})
	if err != nil {
		return nil, fmt.Errorf("studio: %w", err)
	}
	// game はまだ種別を使う部品が無いが、種別の行は両方の DB に同じものを入れる決まりなので、ここで合わせて照合する
	if _, err := rdb.Transact(rdb.WithDB(ctx, config.GameDB), syncTypes); err != nil {
		return nil, fmt.Errorf("game: %w", err)
	}
	if err := studioPrepared.studio.RegisterInitialOperator(rdb.WithDB(ctx, config.StudioDB), config.InitialOperatorEmail); err != nil {
		return nil, fmt.Errorf("studio: %w", err)
	}
	if err := studioPrepared.studio.RegisterInitialRules(rdb.WithDB(ctx, config.StudioDB)); err != nil {
		return nil, fmt.Errorf("studio: %w", err)
	}
	// 取り消されない ctx を渡す（シグナルで取り消される ctx だと HTTP より先に止まり、止める途中のリクエストが確定したイベントを処理できない）
	if err := studioPrepared.hub.Start(rdb.WithDB(context.WithoutCancel(ctx), config.StudioDB)); err != nil {
		return nil, fmt.Errorf("studio: %w", err)
	}

	mux := NewRouter(config.Version)
	studioPrepared.studio.Mount(mux, config.StudioDB)
	game.New(config.Game).Mount(mux, config.GameDB)
	return &App{Handler: telemetry.HTTP(mux), hubs: []*eventdriven.Hub{studioPrepared.hub}}, nil
}

// HTTP を止めた後に呼ぶ
func (a *App) Stop() {
	for _, hub := range a.hubs {
		hub.Stop()
	}
}

type preparedStudio struct {
	studio *studio.Studio
	hub    *eventdriven.Hub
}

// 種別と購読者の行を、コードの宣言に合わせてから組み立てる（行はマイグレーションでは入れない。core#33）。
// 1 つの取引で行い、複数台が同時に起動しても syncTypes の錠で順番に動くようにする（後の台は何も足さない）
func prepareStudio(ctx context.Context, config Config) (preparedStudio, error) {
	registry, err := syncTypes(ctx)
	if err != nil {
		return preparedStudio{}, err
	}
	studioService, err := studio.New(config.Studio, registry)
	if err != nil {
		return preparedStudio{}, err
	}
	hub, err := newHub(registry, config.EventDriven)
	if err != nil {
		return preparedStudio{}, err
	}
	if err := studioService.RegisterProjections(hub, studioSubscribers); err != nil {
		return preparedStudio{}, err
	}
	if err := hub.Sync(ctx); err != nil {
		return preparedStudio{}, fmt.Errorf("event subscribers do not match code: %w", err)
	}
	return preparedStudio{studio: studioService, hub: hub}, nil
}

// 読み戻しは起動するすべてのモジュールを知るストアで行う（受け箱の行が指すイベントは、購読者のサービスのモジュールに限らないため）
func newHub(registry *domaindef.Registry, options eventdriven.Options) (*eventdriven.Hub, error) {
	loader, err := eventstore.New(registry, modules()...)
	if err != nil {
		return nil, err
	}
	return eventdriven.NewHub(registry, loader, options)
}

// 起動するすべてのモジュールの宣言。種別の照合とイベントストアの読み戻しに使う
func modules() []domain.ModuleTypes {
	return []domain.ModuleTypes{operator.Types(), gamerule.Types(), studiorule.Types(), card.Types(), presetdeck.Types(), npcdeck.Types(), board.Types(), npcmindset.Types(), npcavatar.Types(), starterset.Types()}
}

// 一覧（domaindef.Types）を DB に合わせ、ドメインの宣言と DB を両方向に照合する（core#20・core#33）。
// 合わせる取引を advisory lock で core どうし順にするのは、複数台が同時に起動しても行を足す順がぶつからないようにするため
func syncTypes(ctx context.Context) (*domaindef.Registry, error) {
	exec, err := rdb.GetExecutor(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := exec.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('core.sync'))`); err != nil {
		return nil, fmt.Errorf("failed to lock for sync: %w", err)
	}
	if err := domaindef.Sync(ctx, domaindef.Types); err != nil {
		return nil, fmt.Errorf("domain types do not match catalog: %w", err)
	}
	registry, err := domaindef.Load(ctx)
	if err != nil {
		return nil, err
	}
	if err := registry.Verify(modules()...); err != nil {
		return nil, fmt.Errorf("domain types do not match code: %w", err)
	}
	return registry, nil
}
