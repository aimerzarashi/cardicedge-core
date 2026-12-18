package npcmindset

import "errors"

var (
	ErrInvalidNPCMindsetState     = errors.New("npc mindset: invalid state")
	ErrInvalidNPCMindsetNameState = errors.New("npc mindset: invalid name state")
	ErrNameAlreadyRegistered      = errors.New("npc mindset: name already registered")
	// 登録していない思考パターンを操作しようとした
	ErrNPCMindsetNotFound = errors.New("npc mindset: not found")
	// 削除した思考パターンを操作しようとした（登録していないのとは分ける。画面が「もう消えた」と「そんな ID は無い」を出し分けるため）
	ErrNPCMindsetDeleted = errors.New("npc mindset: deleted")
	ErrNameEmpty         = errors.New("npc mindset: name is empty")
	ErrNameTooLong       = errors.New("npc mindset: name is too long")
	ErrStatusUnknown     = errors.New("npc mindset: unknown status")
	// 準備中の思考パターンを使用不可にしようとした
	ErrInvalidStatusTransition = errors.New("npc mindset: invalid status transition")
	// 準備中でない思考パターンを削除しようとした
	ErrNotDraft = errors.New("npc mindset: not draft")
	// 重みが 0〜100 の範囲にない
	ErrWeightOutOfRange = errors.New("npc mindset: weight is out of range")
	ErrCriterionUnknown = errors.New("npc mindset: unknown criterion")
	// 行動の種類ごとの重みが、matchaction.Actions() のすべてと過不足なく一致しない（足りない・余分・知らない種類）
	ErrActionWeightsMismatch = errors.New("npc mindset: action weights do not match the actions")
	// 採点基準ごとの重みが、Criteria() のすべてと過不足なく一致しない（足りない・余分・知らない基準）
	ErrCriterionWeightsMismatch = errors.New("npc mindset: criterion weights do not match the criteria")
)
