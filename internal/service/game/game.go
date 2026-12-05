// game 用 GraphQL の入口。DCB での作り直しの途中（core#220）で、コマンド・問い合わせ・投影・ポリシーは Step ごとに足す
package game

import (
	"database/sql"
	"io"
	"time"

	"github.com/go-chi/chi/v5"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/game/presentation/graphql"
)

// JWT の検証は外の世界（発行元の JWKS）に触れるため、作ったものを受け取る（テストでは idptest の鍵で作る）
type Config struct {
	Verifier *idp.Verifier
	// プレイヤーの特定を戻す Step 8 で使う
	Issuer string
	// 対戦の進みの Subscription を戻す Step 11 で使う
	MatchProgressInterval time.Duration
}

type Game struct {
	config Config
}

func New(config Config) *Game {
	return &Game{config: config}
}

func (c *Game) Mount(mux chi.Router, db *sql.DB) {
	graphql.NewHandler(mux, &graphql.Resolver{}, db, c.config.Verifier)
}

// `app schema game` が書く（入口の presentation の graphql パッケージは studio と名前が重なり、cmd/app で並べて import できないため、
// サービスのパッケージから出す）
func WriteSchema(w io.Writer) {
	graphql.WriteSchema(w)
}
