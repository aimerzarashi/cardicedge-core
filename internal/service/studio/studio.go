// studio 用 GraphQL の入口。DCB での作り直しの途中（core#220）で、コマンド・問い合わせ・投影は Step ごとに足す
package studio

import (
	"database/sql"
	"io"

	"github.com/go-chi/chi/v5"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql"
)

// JWT の検証は外の世界（発行元の JWKS）に触れるため、作ったものを受け取る（テストでは idptest の鍵で作る）
type Config struct {
	Verifier *idp.Verifier
	// オペレーターへの紐づけを戻す Step 1（core#219）で使う
	Issuer string
}

type Studio struct {
	config Config
}

func New(config Config) *Studio {
	return &Studio{config: config}
}

func (c *Studio) Mount(mux chi.Router, db *sql.DB) {
	graphql.NewHandler(mux, &graphql.Resolver{}, db, c.config.Verifier)
}

// `app schema studio` が書く（入口の presentation の graphql パッケージは game と名前が重なり、cmd/app で並べて import できないため、
// サービスのパッケージから出す）
func WriteSchema(w io.Writer) {
	graphql.WriteSchema(w)
}
