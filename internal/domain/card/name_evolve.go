package card

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// 名簿に無いカードは、無いカード
func EvolveCardRename(cardID ID, name Name, events []domain.RecordedEvent) (CardRenameState, error) {
	roster, err := evolveNameRoster(cardID, name, events)
	if err != nil {
		return CardRenameState{}, err
	}
	if !roster.registered {
		return CardRenameState{}, ErrCardNotFound
	}
	return CardRenameState{Current: roster.current, NameUser: roster.user, NameUsed: roster.used}, nil
}

// 読んだイベントのうち、名簿のイベントだけを集める（複数のタグを 1 回で Load すると、ほかのリソースのイベントも並ぶため）
func evolveNameRoster(cardID ID, name Name, events []domain.RecordedEvent) (nameRoster, error) {
	nameTag := CardNameTag(name)
	var roster nameRoster
	for _, recorded := range events {
		if !domain.HasTagOfType(recorded.Event, cardNameOwnerTagType) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *CardNameRegisteredEvent:
			if e.CardID == cardID {
				// 1 枚に名前の登録は 1 回だけ
				if roster.registered {
					return nameRoster{}, ErrInvalidCardNameState
				}
				roster.current, roster.registered = e.Name, true
			}
			if CardNameTag(e.Name) == nameTag {
				if err := roster.use(e.CardID); err != nil {
					return nameRoster{}, err
				}
			}
		case *CardNameChangedEvent:
			if e.CardID == cardID {
				if !roster.registered {
					return nameRoster{}, ErrInvalidCardNameState
				}
				roster.current = e.Name
			}
			if CardNameTag(e.PreviousName) == nameTag && roster.used && roster.user == e.CardID {
				roster.used = false
			}
			if CardNameTag(e.Name) == nameTag {
				if err := roster.use(e.CardID); err != nil {
					return nameRoster{}, err
				}
			}
		default:
			return nameRoster{}, ErrInvalidCardNameState
		}
	}
	return roster, nil
}

// 名簿の判定を通らずに、ほかのカードが使っている名前が入るのは、壊れた記録
func (r *nameRoster) use(cardID ID) error {
	if r.used && r.user != cardID {
		return ErrInvalidCardNameState
	}
	r.user, r.used = cardID, true
	return nil
}
