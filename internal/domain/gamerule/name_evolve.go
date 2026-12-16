package gamerule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

func EvolveGameRuleNameUser(name Name, events []domain.RecordedEvent) (GameRuleNameUserState, error) {
	gameRuleID, used, err := evolveNameUser(name, events)
	if err != nil {
		return GameRuleNameUserState{}, err
	}
	return GameRuleNameUserState{GameRuleID: gameRuleID, Used: used}, nil
}

// 名前のタグ（比べ方をそろえた名前）を持つイベントだけを当てる。名簿には始まりが無く、最初のイベントがどのルールのものかも決まっていない
func evolveNameUser(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := GameRuleNameTag(name)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		e, ok := recorded.Event.(*GameRuleNameRegisteredEvent)
		// 名簿の判定を通らずに同じ名前で 2 つ目が入るのは、壊れた記録
		if !ok || used {
			return 0, false, ErrInvalidGameRuleNameState
		}
		user, used = e.GameRuleID, true
	}
	return user, used, nil
}
