package operator_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

func TestDecideLinkAccount_LinksAccountToRegisteredOperator(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	acc := account(t, "sub-1")
	history := register(t, id, address)

	events := link(t, acc, address, history...)

	require.Len(t, events, 1)
	linked, ok := events[0].(*operator.AccountLinkedEvent)
	require.True(t, ok)
	require.Equal(t, id, linked.OperatorID)
	require.Equal(t, address, linked.Email)
	require.Equal(t, acc, linked.Account())
}

func TestDecideLinkAccount_RejectsUnlinkableState(t *testing.T) {
	address := email(t, "a@example.com")
	acc := account(t, "sub-1")
	registered := register(t, operatorID(t, 1), address)
	tests := map[string]struct {
		history []domain.Event
		want    error
	}{
		"email_not_registered": {want: operator.ErrEmailNotRegistered},
		// 同じアカウントの紐づけに先を越された（呼ぶ側は紐づけ済みとして扱う）
		"account_already_linked": {
			history: append(registered, link(t, acc, address, registered...)...),
			want:    operator.ErrAccountAlreadyLinked,
		},
		// 前のアカウントで紐づけ済みのアドレス
		"email_linked_to_another_account": {
			history: append(registered, link(t, account(t, "sub-0"), address, registered...)...),
			want:    operator.ErrEmailAlreadyLinked,
		},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			err := decideError(t, operator.LinkAccountCommand{Account: acc, Email: address}, tt.history...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}

// アドレスは登録で版 1 まで進み、アカウントはまだ書かれていない。登録のイベントが持つライフサイクルのタグも書く版に入るが、
// 紐づけはそのタグを書かないので確かめには使わない
func TestLinkAccountCommand_WritesAccountAndEmailTags(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	acc := account(t, "sub-1")
	history := register(t, id, address)
	command := operator.LinkAccountCommand{Account: acc, Email: address}

	condition := domain.NewSaveCondition(readTags(command), load(command, history...), decide(t, command, history...))

	want := domain.Versions{
		operator.AccountTag(acc): 0, operator.EmailTag(address): 1, operator.LifecycleTag(id): 1,
	}
	require.Equal(t, want, condition.Write)
	require.Empty(t, condition.Read)
}

// 先を越されたときは、紐づいた相手を返す（ログインはその相手で続けるため）
func TestDecideLinkAccount_ReturnsTheLinkedOperatorWhenAlreadyLinked(t *testing.T) {
	id := operatorID(t, 1)
	address := email(t, "a@example.com")
	acc := account(t, "sub-1")
	registered := register(t, id, address)
	history := append(registered, link(t, acc, address, registered...)...)

	err := decideError(t, operator.LinkAccountCommand{Account: acc, Email: address}, history...)

	var linked *operator.AccountAlreadyLinkedError
	require.ErrorAs(t, err, &linked)
	require.Equal(t, id, linked.OperatorID)
}
