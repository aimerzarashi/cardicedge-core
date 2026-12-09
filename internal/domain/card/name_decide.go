package card

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 種類をまたいで 1 つの名簿なので、クリーチャーが使う名前はアイテム・スペルにも使えない
func DecideCardNameRegister(state CardNameState, cmd CardNameRegisterCommand, now time.Time) ([]domain.Event, error) {
	if _, used := state.Users[domain.NormalizeName(cmd.Name.String())]; used {
		return nil, ErrCardNameAlreadyRegistered
	}
	event := &CardNameRegisteredEvent{EventMeta: domain.NewEventMeta(now), Name: cmd.Name, CardID: cmd.CardID}
	return []domain.Event{event}, nil
}
