package testhelper

import (
	"context"
	"database/sql"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/idp/idptest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
)

// テストの前提として、オペレーターを用意する。オペレーターを登録する GraphQL の操作がまだ無いため、
// application 層のコマンドを直接呼ぶ（操作ができたら、それを呼ぶように変える）
type Operators struct {
	db         *sql.DB
	key        idptest.Key
	store      *eventstore.Store
	identifier domain.Identifier[operator.ID]
	commands   *command.OperatorHandler
}

func NewOperators(ctx context.Context, db *sql.DB, key idptest.Key) (*Operators, error) {
	registry, err := domaindef.Load(rdb.WithDB(ctx, db))
	if err != nil {
		return nil, err
	}
	store, err := eventstore.New(registry, operator.Types())
	if err != nil {
		return nil, err
	}
	operatorIDs := identifier.New(registry, operator.NewID)
	commands := command.NewOperatorHandler(store, operatorIDs, func() time.Time { return time.Now().UTC() })
	return &Operators{db: db, key: key, store: store, identifier: operatorIDs, commands: commands}, nil
}

// まだ紐づけていないオペレーターを登録し、その ID を返す
func (o *Operators) Register(t *testing.T, emailValue string) operator.ID {
	t.Helper()
	ctx := rdb.WithDB(t.Context(), o.db)
	require.NoError(t, o.commands.Register(ctx, emailValue))
	email, err := operator.NewEmail(emailValue)
	require.NoError(t, err)
	loaded, err := o.store.Load(ctx, operator.OperatorEmailTag(email))
	require.NoError(t, err)
	// 登録のイベントのうち、アドレスの名簿のイベントが登録したオペレーターを持つ
	for _, recorded := range loaded {
		if registered, ok := recorded.Event.(*operator.OperatorEmailRegisteredEvent); ok {
			return registered.OperatorID
		}
	}
	require.FailNow(t, "email not registered")
	return 0
}

// オペレーターを登録し、そのメールアドレスを確認済みにした JWT を返す（最初のリクエストで紐づく）
func (o *Operators) Token(t *testing.T) string {
	t.Helper()
	id := UniqueID(t)
	email := "operator-" + id + "@example.com"
	o.Register(t, email)
	return o.key.Sign(t, idptest.VerifiedClaims("operator-"+id, email))
}

// subject（studio の JWT の発行元）に紐づいたオペレーター
func (o *Operators) Linked(t *testing.T, subjectValue string) (operator.ID, bool) {
	t.Helper()
	issuer, err := operator.NewIssuer(idptest.Issuer)
	require.NoError(t, err)
	subject, err := operator.NewSubject(subjectValue)
	require.NoError(t, err)
	account := operator.Account{Issuer: issuer, Subject: subject}
	loaded, err := o.store.Load(rdb.WithDB(t.Context(), o.db), operator.OperatorAccountTag(account))
	require.NoError(t, err)
	accountState, err := operator.EvolveOperatorAccount(account, loaded)
	require.NoError(t, err)
	return accountState.Operator, accountState.Linked
}

// GraphQL が返す公開 ID と比べるため
func (o *Operators) PublicID(t *testing.T, operatorID operator.ID) uuid.UUID {
	t.Helper()
	publicID, err := o.identifier.PublicID(rdb.WithDB(t.Context(), o.db), operatorID)
	require.NoError(t, err)
	return publicID
}
