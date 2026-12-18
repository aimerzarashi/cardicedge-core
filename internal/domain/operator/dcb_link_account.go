package operator

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 紐づけるオペレーターは、メールアドレスの名簿から決まるのでコマンドに持たせない
type LinkAccountCommand struct {
	Account Account
	Email   Email
}

// 紐づけは画面を通らず、自分の entity のタグも無い（紐づけるオペレーターは名簿から決まる）
func (c LinkAccountCommand) RevisionTags() []domain.Tag {
	return nil
}

// 紐づけのイベントは 2 つの名簿のタグを書く（アドレスを読むだけにすると、別のアカウントが同じアドレスに同時に紐づけられるため）
func (c LinkAccountCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{AccountTag(c.Account), EmailTag(c.Email)}
}

type LinkAccountState struct {
	// アカウントの今。もう紐づいていれば、紐づけずにその相手を返す
	Account AccountState
	// メールアドレスの今
	EmailUser       ID
	EmailRegistered bool
	EmailLinked     bool
}

func (c LinkAccountCommand) Evolve(events []domain.RecordedEvent) (LinkAccountState, error) {
	account, err := EvolveAccount(c.Account, events)
	if err != nil {
		return LinkAccountState{}, err
	}
	roster, rosterErr := evolveEmailRoster(c.Email, events)
	return LinkAccountState{
		Account:         account,
		EmailUser:       roster.user,
		EmailRegistered: roster.registered,
		EmailLinked:     roster.linked,
	}, rosterErr
}

// アドレスが 1 回だけ紐づけられることは、メールアドレスの名簿の版で守る。
// もう紐づいていれば、その相手を AccountAlreadyLinkedError で返す（同じアカウントの紐づけに先を越されたとき、読み直して相手を知るため）
func (c LinkAccountCommand) Decide(state LinkAccountState, now time.Time) ([]domain.Event, error) {
	if state.Account.Linked {
		return nil, &AccountAlreadyLinkedError{OperatorID: state.Account.Operator}
	}
	if !state.EmailRegistered {
		return nil, ErrEmailNotRegistered
	}
	if state.EmailLinked {
		return nil, ErrEmailAlreadyLinked
	}
	event := &AccountLinkedEvent{
		EventMeta:  domain.NewEventMeta(now),
		Email:      c.Email,
		Issuer:     c.Account.Issuer,
		Subject:    c.Account.Subject,
		OperatorID: state.EmailUser,
	}
	return []domain.Event{event}, nil
}
