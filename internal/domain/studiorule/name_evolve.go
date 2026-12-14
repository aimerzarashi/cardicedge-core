package studiorule

import (
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

func EvolveStudioRuleNameUser(name Name, events []domain.RecordedEvent) (StudioRuleNameUserState, error) {
	studioRuleID, used, err := evolveNameUser(name, events)
	if err != nil {
		return StudioRuleNameUserState{}, err
	}
	return StudioRuleNameUserState{StudioRuleID: studioRuleID, Used: used}, nil
}

// 名前のタグ（比べ方をそろえた名前）を持つイベントだけを当てる。名簿には始まりが無く、最初のイベントがどのルールのものかも決まっていない
func evolveNameUser(name Name, events []domain.RecordedEvent) (ID, bool, error) {
	var user ID
	used := false
	tag := StudioRuleNameTag(name)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		e, ok := recorded.Event.(*StudioRuleNameRegisteredEvent)
		// 名簿の判定を通らずに同じ名前で 2 つ目が入るのは、壊れた記録
		if !ok || used {
			return 0, false, ErrInvalidStudioRuleNameState
		}
		user, used = e.StudioRuleID, true
	}
	return user, used, nil
}
