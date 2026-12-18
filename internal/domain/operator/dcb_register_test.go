package operator_test

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func TestDecideRegister_RegistersOperatorAndEmailInOneSave(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	publicID := uuid.New()

	events := decide(t, operator.RegisterCommand{OperatorID: id, PublicID: publicID, Email: address})

	require.Len(t, events, 2)
	registered, ok := events[0].(*operator.RegisteredEvent)
	require.True(t, ok)
	require.Equal(t, id, registered.OperatorID)
	require.Equal(t, publicID, registered.PublicID)
	emailRegistered, ok := events[1].(*operator.EmailRegisteredEvent)
	require.True(t, ok)
	require.Equal(t, address, emailRegistered.Email)
	require.Equal(t, id, emailRegistered.OperatorID)
}

// 同じアドレスの登録が同時に来て、後の保存が衝突した。読み直すと、先に登録したオペレーターがアドレスを使っている
func TestDecideRegister_RejectsEmailRegisteredByAnotherOperator(t *testing.T) {
	address := email(t, "a@example.com")
	history := register(t, operatorID(t, 1), address)

	err := decideError(t, registerCommand(operatorID(t, 2), address), history...)

	require.ErrorIs(t, err, operator.ErrEmailAlreadyRegistered)
}

func TestDecideRegister_RejectsRegisteredOperator(t *testing.T) {
	id := operatorID(t, 1)
	history := register(t, id, email(t, "a@example.com"))

	err := decideError(t, registerCommand(id, email(t, "b@example.com")), history...)

	require.ErrorIs(t, err, operator.ErrInvalidOperatorState)
}

// 発行したばかりの ID とまだ誰も使っていないアドレスを、どちらも版 0 から書く
func TestRegisterCommand_WritesIDAndEmailTagsFromZero(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	command := registerCommand(id, address)

	condition := domain.NewSaveCondition(readTags(command), load(command), decide(t, command))

	want := domain.Versions{operator.LifecycleTag(id): 0, operator.EmailTag(address): 0}
	require.Equal(t, want, condition.Write)
	require.Empty(t, condition.Read)
}
