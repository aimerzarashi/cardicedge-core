package studiorule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// コマンドごとの境界

// 登録の境界。書くタグは、発行した ID のライフサイクル・ボードの spec のタグ（登録のイベントが付ける）と、名前のタグ。
// ID は識別子を発行してから決まるので、登録は ID を発行した後に境界を作る
func StudioRuleRegisterBoundary(studioRuleID ID, name Name) domain.Boundary[StudioRuleRegisterState] {
	writeTags := []domain.Tag{
		StudioRuleLifecycleTag(studioRuleID),
		StudioRuleBoardSpecTag(studioRuleID),
		StudioRuleNameTag(name),
	}
	return domain.NewBoundary(
		writeTags, nil,
		func(events []domain.RecordedEvent) (StudioRuleRegisterState, error) {
			return EvolveStudioRuleRegister(studioRuleID, name, events)
		},
	)
}

func StudioRuleChangeBoardSpecBoundary(studioRuleID ID) domain.Boundary[StudioRuleChangeBoardSpecState] {
	return domain.NewBoundary(
		[]domain.Tag{StudioRuleBoardSpecTag(studioRuleID)}, nil,
		func(events []domain.RecordedEvent) (StudioRuleChangeBoardSpecState, error) {
			return EvolveStudioRuleChangeBoardSpec(studioRuleID, events)
		},
	)
}
