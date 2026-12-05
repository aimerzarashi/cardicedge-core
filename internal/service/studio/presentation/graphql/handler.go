package graphql

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"
	"github.com/go-chi/chi/v5"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/gqltrace"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
)

type TokenVerifier interface {
	Verify(token string) (idp.Claims, error)
}

// オペレーターへの紐づけは、DCB での作り直しの Step 1（core#219）で戻す
func NewHandler(mux chi.Router, resolver *Resolver, db *sql.DB, verifier TokenVerifier) {
	srv := handler.New(NewExecutableSchema(Config{Resolvers: resolver}))
	// GET（クエリ文字列）は受け付けない（ミューテーションを GET で実行させる CSRF を防ぐため。studio のサーバーは POST で呼ぶ）
	srv.AddTransport(transport.POST{})
	srv.Use(gqltrace.New())

	mux.Route("/studio/graphql", func(r chi.Router) {
		r.Use(rdb.Middleware(db))
		r.Use(authenticate(verifier))
		r.Handle("/", srv)
	})
}

// ネットワークの位置（内部からの呼び出しか）を信じず、すべての呼び出しで JWT を確かめる（game からも core に直接届くため。core#7）
func authenticate(verifier TokenVerifier) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
			if !ok || token == "" {
				unauthorized(w)
				return
			}
			if _, err := verifier.Verify(token); err != nil {
				unauthorized(w)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

// 失敗の理由（署名・期限・発行元のどれか）は返さない（攻撃者に手がかりを与えないため）
func unauthorized(w http.ResponseWriter) {
	writeError(w, http.StatusUnauthorized, "unauthenticated", "UNAUTHENTICATED")
}

func writeError(w http.ResponseWriter, status int, message, code string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"errors": []map[string]any{{"message": message, "extensions": map[string]string{"code": code}}},
	})
}
