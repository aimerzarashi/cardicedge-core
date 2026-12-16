package command_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/identifier"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
)

const testIssuer = "https://studio.example.com"

func TestOperatorHandler_AuthenticateLinksVerifiedRegisteredEmail(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler := newOperatorHandler(t, ctx)
	email := uniqueEmail()
	require.NoError(t, handler.Register(ctx, email))
	subject := uuid.NewString()

	linked, err := handler.Authenticate(ctx, testIssuer, subject, email, true)
	require.NoError(t, err)
	// 2 回目からは (iss, sub) の名簿で引く。アドレスが確認済みでなくても、紐づいたアカウントならオペレーター
	again, err := handler.Authenticate(ctx, testIssuer, subject, email, false)

	require.NoError(t, err)
	linkedID, ok := authentication.Operator(linked)
	require.True(t, ok)
	againID, ok := authentication.Operator(again)
	require.True(t, ok)
	require.Equal(t, linkedID, againID)
}

func TestOperatorHandler_AuthenticateWithoutOperator(t *testing.T) {
	tests := []struct {
		name          string
		register      bool
		emailVerified bool
	}{
		{name: "unverified_email", register: true, emailVerified: false},
		{name: "unregistered_email", register: false, emailVerified: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := rdbtest.Tx(t)
			handler := newOperatorHandler(t, ctx)
			email := uniqueEmail()
			if tt.register {
				require.NoError(t, handler.Register(ctx, email))
			}

			authenticated, err := handler.Authenticate(ctx, testIssuer, uuid.NewString(), email, tt.emailVerified)

			require.NoError(t, err)
			require.False(t, authentication.HasOperator(authenticated))
		})
	}
}

// DB の作り直し・iss の変更の後に、同じアドレスで別のアカウントが来た場面
func TestOperatorHandler_AuthenticateRejectsEmailLinkedToAnotherAccount(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler := newOperatorHandler(t, ctx)
	email := uniqueEmail()
	require.NoError(t, handler.Register(ctx, email))
	_, err := handler.Authenticate(ctx, testIssuer, uuid.NewString(), email, true)
	require.NoError(t, err)

	authenticated, err := handler.Authenticate(ctx, testIssuer, uuid.NewString(), email, true)

	require.NoError(t, err)
	require.False(t, authentication.HasOperator(authenticated))
}

func TestOperatorHandler_AuthenticateRejectsBlankCredentials(t *testing.T) {
	tests := []struct {
		name    string
		issuer  string
		subject string
	}{
		{name: "blank_issuer", issuer: " ", subject: uuid.NewString()},
		{name: "blank_subject", issuer: testIssuer, subject: ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			ctx := rdbtest.Tx(t)
			handler := newOperatorHandler(t, ctx)

			_, err := handler.Authenticate(ctx, tt.issuer, tt.subject, uniqueEmail(), true)

			require.ErrorIs(t, err, command.ErrInvalidCredentials)
		})
	}
}

// 同じアカウントの初めてのリクエストが同時に来ても、どちらも同じオペレーターになる（後の方は衝突して読み直す）
func TestOperatorHandler_AuthenticateConcurrentlyLinksOnce(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler := newOperatorHandler(t, ctx)
	email := uniqueEmail()
	require.NoError(t, handler.Register(ctx, email))
	subject := uuid.NewString()

	const requests = 2
	operatorIDs := make([]operator.ID, requests)
	errs := make([]error, requests)
	var wg sync.WaitGroup
	for i := range requests {
		wg.Go(func() {
			authenticated, err := handler.Authenticate(ctx, testIssuer, subject, email, true)
			errs[i] = err
			operatorIDs[i], _ = authentication.Operator(authenticated)
		})
	}
	wg.Wait()

	for _, err := range errs {
		require.NoError(t, err)
	}
	require.NotZero(t, operatorIDs[0])
	require.Equal(t, operatorIDs[0], operatorIDs[1])
}

// 同じアドレスの登録が同時に来ても 1 人だけが登録され、後の方は衝突して読み直し、登録済みのアドレスとして断られる
func TestOperatorHandler_RegisterConcurrentlyRejectsSameEmail(t *testing.T) {
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler := newOperatorHandler(t, ctx)
	email := uniqueEmail()

	const requests = 2
	errs := make([]error, requests)
	var wg sync.WaitGroup
	for i := range requests {
		wg.Go(func() {
			errs[i] = handler.Register(ctx, email)
		})
	}
	wg.Wait()

	succeeded := 0
	for _, err := range errs {
		if err == nil {
			succeeded++
			continue
		}
		require.ErrorIs(t, err, command.ErrOperatorEmailAlreadyRegistered)
	}
	require.Equal(t, 1, succeeded)
}

// 投影 operators は、登録で行を作り、アドレスの登録をその行に当てる。単位の中は id の順に当たるので、登録の id が小さいことを守る
func TestOperatorHandler_RegisterSavesOperatorBeforeEmail(t *testing.T) {
	ctx := rdbtest.Tx(t)
	handler := newOperatorHandler(t, ctx)

	require.NoError(t, handler.Register(ctx, uniqueEmail()))

	exec, err := rdb.GetExecutor(ctx)
	require.NoError(t, err)
	// rdbtest.Tx の取引の中なので、見えるのはこのテストが保存した行だけ
	rows, err := exec.QueryContext(ctx, `SELECT et.name FROM domain_events e
		JOIN domain_event_types et ON et.id = e.event_type_id
		ORDER BY e.id`)
	require.NoError(t, err)
	defer rows.Close()
	var eventTypes []string
	for rows.Next() {
		var eventType string
		require.NoError(t, rows.Scan(&eventType))
		eventTypes = append(eventTypes, eventType)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorEmailRegisteredEvent"}, eventTypes)
}

func TestOperatorHandler_RegisterInitialOnlyWhenNoOperatorWasRegistered(t *testing.T) {
	// オペレーターが 1 人もいない DB を前提にするので、ほかのテストの行が無い DB で確かめる
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	handler := newOperatorHandler(t, ctx)

	first, err := handler.RegisterInitial(ctx, uniqueEmail())
	require.NoError(t, err)
	// 環境変数のアドレスを変えて起動し直しても増やさない
	second, err := handler.RegisterInitial(ctx, uniqueEmail())

	require.NoError(t, err)
	require.True(t, first)
	require.False(t, second)
}

func newOperatorHandler(t *testing.T, ctx context.Context) *command.OperatorHandler {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	store, err := eventstore.New(registry, operator.Types())
	require.NoError(t, err)
	return command.NewOperatorHandler(store, identifier.New(registry, operator.NewID), time.Now)
}

// 共有の core_test で同時に動くほかのテストとタグが重ならないよう、毎回変える
func uniqueEmail() string {
	return uuid.NewString() + "@example.com"
}
