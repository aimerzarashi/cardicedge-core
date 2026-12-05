// 部品を組み立てて動かす（HTTP の入口）。cmd/app と結合テストの両方が使い、本番と同じ組み立てをテストで通す。
// cmd/app に残すのはプロセスとしての起動（設定・シグナル・HTTP の Listen・Serve）だけ。
// DCB での作り直しの途中（core#220）で、種別の照合・初期のオペレーターとルール・イベントの購読は Step 1（core#219）から足す
package wiring

import (
	"context"
	"database/sql"
	"net/http"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/telemetry"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/game"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio"
)

type Config struct {
	// studio 用・game 用の DB（core#33）。テーブルは共有せず、どちらにも同じマイグレーションを流す
	StudioDB *sql.DB
	GameDB   *sql.DB
	Version  string
	Studio   studio.Config
	Game     game.Config
	// 初期オペレーターの登録を戻す Step 1（core#219）で使う
	InitialOperatorEmail string
}

type App struct {
	Handler http.Handler
}

func Start(_ context.Context, config Config) (*App, error) {
	mux := NewRouter(config.Version)
	studio.New(config.Studio).Mount(mux, config.StudioDB)
	game.New(config.Game).Mount(mux, config.GameDB)
	return &App{Handler: telemetry.HTTP(mux)}, nil
}
