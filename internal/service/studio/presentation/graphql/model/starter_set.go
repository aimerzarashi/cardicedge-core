package model

import (
	"time"

	"github.com/google/uuid"
)

// gqlgen.yml でこの型を StarterSet に使わせる（生成させない）。unlockPresetDecks・unlockBoards は resolver がプリセットデッキ・ボードを引いて
// 並べてから返すため、read model から読んだ公開 ID を、resolver に渡すまで UnlockPresetDeckIDs・UnlockBoardIDs に持つ
// （NpcAvatar の DeckIDs と同じ。スキーマの項目ではない）
type StarterSet struct {
	ID                  uuid.UUID
	Name                string
	Availability        Availability
	Publication         Publication
	Revision            int64
	RegisteredAt        time.Time
	UpdatedAt           time.Time
	UnlockPresetDeckIDs []uuid.UUID
	UnlockBoardIDs      []uuid.UUID
	UnlockNPCAvatarIDs  []uuid.UUID
}

func (StarterSet) IsStarterSetResult() {}
