package gamerule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの境界

// 登録の境界。書くタグは、発行した ID のライフサイクル・2 つの spec のタグ（登録のイベントが付ける）と、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func GameRuleRegisterBoundary(gameRuleID ID, name Name) domain.Boundary[GameRuleRegisterState] {
	writeTags := []domain.Tag{
		GameRuleLifecycleTag(gameRuleID),
		GameRulePlayerSpecTag(gameRuleID),
		GameRuleMatchSpecTag(gameRuleID),
		GameRuleNameTag(name),
	}
	return domain.NewBoundary(
		writeTags, nil,
		func(events []domain.RecordedEvent) (GameRuleRegisterState, error) {
			return EvolveGameRuleRegister(gameRuleID, name, events)
		},
	)
}

// spec ごとに書くタグを分ける（互いに衝突せず、互いの revision を古くしない）

func GameRuleChangePlayerSpecBoundary(gameRuleID ID) domain.Boundary[GameRuleChangePlayerSpecState] {
	return domain.NewBoundary(
		[]domain.Tag{GameRulePlayerSpecTag(gameRuleID)}, nil,
		func(events []domain.RecordedEvent) (GameRuleChangePlayerSpecState, error) {
			return EvolveGameRuleChangePlayerSpec(gameRuleID, events)
		},
	)
}

func GameRuleChangeMatchSpecBoundary(gameRuleID ID) domain.Boundary[GameRuleChangeMatchSpecState] {
	return domain.NewBoundary(
		[]domain.Tag{GameRuleMatchSpecTag(gameRuleID)}, nil,
		func(events []domain.RecordedEvent) (GameRuleChangeMatchSpecState, error) {
			return EvolveGameRuleChangeMatchSpec(gameRuleID, events)
		},
	)
}
