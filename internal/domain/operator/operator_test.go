package operator_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func TestDecideOperatorRegister_RegistersOperatorAndEmailInOneSave(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	publicID := uuid.New()
	b := operator.OperatorRegisterBoundary(id, address)

	events, err := operator.DecideOperatorRegister(
		evolve(t, b),
		operator.OperatorRegisterCommand{OperatorID: id, PublicID: publicID, Email: address},
		registeredAt,
	)

	require.NoError(t, err)
	require.Len(t, events, 2)
	registered, ok := events[0].(*operator.OperatorRegisteredEvent)
	require.True(t, ok)
	require.Equal(t, id, registered.OperatorID)
	require.Equal(t, publicID, registered.PublicID)
	emailRegistered, ok := events[1].(*operator.OperatorEmailRegisteredEvent)
	require.True(t, ok)
	require.Equal(t, address, emailRegistered.Email)
	require.Equal(t, id, emailRegistered.OperatorID)
}

// 同じアドレスの登録が同時に来て、後の保存が衝突した。読み直すと、先に登録したオペレーターがアドレスを使っている
func TestDecideOperatorRegister_RejectsEmailRegisteredByAnotherOperator(t *testing.T) {
	address := email(t, "a@example.com")
	history := register(t, operatorID(t, 1), address)

	_, err := operator.DecideOperatorRegister(
		evolve(t, operator.OperatorRegisterBoundary(operatorID(t, 2), address), history...),
		operator.OperatorRegisterCommand{OperatorID: operatorID(t, 2), PublicID: uuid.New(), Email: address},
		registeredAt,
	)

	require.ErrorIs(t, err, operator.ErrOperatorEmailAlreadyRegistered)
}

func TestDecideOperatorRegister_RejectsRegisteredOperator(t *testing.T) {
	id := operatorID(t, 1)
	history := register(t, id, email(t, "a@example.com"))
	other := email(t, "b@example.com")

	_, err := operator.DecideOperatorRegister(
		evolve(t, operator.OperatorRegisterBoundary(id, other), history...),
		operator.OperatorRegisterCommand{OperatorID: id, PublicID: uuid.New(), Email: other},
		registeredAt,
	)

	require.ErrorIs(t, err, operator.ErrInvalidOperatorState)
}

// 発行したばかりの ID とまだ誰も使っていないアドレスを、どちらも版 0 から書く
func TestOperatorRegisterBoundary_WritesIDAndEmailTagsFromZero(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	b := operator.OperatorRegisterBoundary(id, address)

	condition := b.Condition(load(b))

	want := domain.Versions{operator.OperatorLifecycleTag(id): 0, operator.OperatorEmailTag(address): 0}
	require.Equal(t, want, condition.Write)
	require.Empty(t, condition.Read)
}

func TestDecideOperatorAccountLink_LinksAccountToRegisteredOperator(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	acc := account(t, "sub-1")
	history := register(t, id, address)

	events, err := operator.DecideOperatorAccountLink(
		evolve(t, operator.OperatorAccountLinkBoundary(acc, address), history...),
		operator.OperatorAccountLinkCommand{Account: acc, Email: address},
		linkedAt,
	)

	require.NoError(t, err)
	require.Len(t, events, 1)
	linked, ok := events[0].(*operator.OperatorAccountLinkedEvent)
	require.True(t, ok)
	require.Equal(t, id, linked.OperatorID)
	require.Equal(t, address, linked.Email)
	require.Equal(t, acc, linked.Account())
}

func TestDecideOperatorAccountLink_RejectsUnlinkableState(t *testing.T) {
	address := email(t, "a@example.com")
	acc := account(t, "sub-1")
	registered := register(t, operatorID(t, 1), address)
	tests := map[string]struct {
		history []domain.Event
		want    error
	}{
		"email_not_registered": {want: operator.ErrOperatorEmailNotRegistered},
		// 同じアカウントの紐づけに先を越された（呼ぶ側は紐づけ済みとして扱う）
		"account_already_linked": {history: append(registered, link(t, acc, address, registered...)...), want: operator.ErrOperatorAccountAlreadyLinked},
		// 前のアカウントで紐づけ済みのアドレス
		"email_linked_to_another_account": {
			history: append(registered, link(t, account(t, "sub-0"), address, registered...)...),
			want:    operator.ErrOperatorEmailAlreadyLinked,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := operator.DecideOperatorAccountLink(
				evolve(t, operator.OperatorAccountLinkBoundary(acc, address), tt.history...),
				operator.OperatorAccountLinkCommand{Account: acc, Email: address},
				linkedAt,
			)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// アドレスは登録で版 1 まで進み、アカウントはまだ書かれていない
func TestOperatorAccountLinkBoundary_WritesAccountAndEmailTags(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	acc := account(t, "sub-1")
	b := operator.OperatorAccountLinkBoundary(acc, address)

	condition := b.Condition(load(b, register(t, id, address)...))

	want := domain.Versions{operator.OperatorAccountTag(acc): 0, operator.OperatorEmailTag(address): 1}
	require.Equal(t, want, condition.Write)
	require.Empty(t, condition.Read)
}

func TestEvolveOperatorAccount_ReturnsLinkedOperator(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	acc := account(t, "sub-1")
	registered := register(t, id, address)
	history := append(registered, link(t, acc, address, registered...)...)
	var accountEvents []domain.RecordedEvent
	for _, recorded := range recordedEvents(history...) {
		if _, ok := recorded.Event.(*operator.OperatorAccountLinkedEvent); ok {
			accountEvents = append(accountEvents, recorded)
		}
	}

	state, err := operator.EvolveOperatorAccount(acc, accountEvents)

	require.NoError(t, err)
	require.True(t, state.Linked)
	require.Equal(t, id, state.Operator)
}
