package starterset

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/presetdeck"
)

// 入力は「この一覧にする」で、外す・割り当てるの差分は Decide が作る（画面が一覧を持って送るため）。
// 新しく割り当てるものが公開中かは Decide が、読んだ相手のライフサイクルの状態で確かめる
type SetUnlockPresetDecksCommand struct {
	StarterSetID        ID
	PresetDeckIDs       []presetdeck.ID
	ChangedByOperatorID operator.ID
}

// 書くのは解放するプリセットデッキのタグだけだが、ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る
func (c SetUnlockPresetDecksCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.StarterSetID), UnlockPresetDecksSpecTag(c.StarterSetID)}
}

// 割り当てるプリセットデッキのライフサイクルのタグ（新しく割り当てるものが公開中かを見るため）。ほかのリソースのイベントなので、
// 画面の revision と比べず、保存のときに進んでいないことだけを確かめる（読んでから保存するまでの間に使用不可にされたら、
// 読み直して判断し直す）。相手の側はスターターセットのタグを読まないので、相手の公開・使用不可はこの操作を待たない。
// どれが新しいかは読むまで分からないので、割り当てるものをすべて読む。
// core#227 の決定 G（読むが衝突の条件に入れない）を、2026-12-14 に読むタグで保存の衝突に入れる形へ変えた
func (c SetUnlockPresetDecksCommand) ReferenceTags() []domain.Tag {
	tags := make([]domain.Tag, 0, len(c.PresetDeckIDs))
	for _, presetDeckID := range c.PresetDeckIDs {
		tags = append(tags, presetdeck.LifecycleTag(presetDeckID))
	}
	return tags
}

type SetUnlockPresetDecksState struct {
	Lifecycle Lifecycle
	// 今割り当てているプリセットデッキ（割り当てた順）
	PresetDeckIDs []presetdeck.ID
	// 割り当てるプリセットデッキのライフサイクルの状態（読むタグで読む）。登録していないプリセットデッキは presetdeck.Unregistered
	PresetDeckLifecycles map[presetdeck.ID]presetdeck.Lifecycle
}

func (c SetUnlockPresetDecksCommand) Evolve(events []domain.RecordedEvent) (SetUnlockPresetDecksState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return SetUnlockPresetDecksState{}, err
	}
	assigned, assignedErr := evolveUnlockPresetDecks(c.StarterSetID, events)
	if assignedErr != nil {
		return SetUnlockPresetDecksState{}, assignedErr
	}
	presetDeckLifecycles := make(map[presetdeck.ID]presetdeck.Lifecycle, len(c.PresetDeckIDs))
	for _, presetDeckID := range c.PresetDeckIDs {
		presetDeckLifecycle, presetDeckErr := presetdeck.EvolveLifecycle(presetDeckID, events)
		if presetDeckErr != nil {
			return SetUnlockPresetDecksState{}, presetDeckErr
		}
		presetDeckLifecycles[presetDeckID] = presetDeckLifecycle
	}
	return SetUnlockPresetDecksState{
		Lifecycle: lifecycle, PresetDeckIDs: assigned, PresetDeckLifecycles: presetDeckLifecycles,
	}, nil
}

// 解放するプリセットデッキのタグを持つイベントを順に当てて、今の一覧を作る。登録していなければ空（有るかはライフサイクルで見る）。
// 一覧は写して持つ（イベントのスライスと同じ配列を持つと、片方を書き換えたときにもう片方も変わるため）
func evolveUnlockPresetDecks(starterSetID ID, events []domain.RecordedEvent) ([]presetdeck.ID, error) {
	var assigned []presetdeck.ID
	tag := UnlockPresetDecksSpecTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			assigned = nil
		case *UnlockPresetDecksUnassignedEvent:
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id presetdeck.ID) bool { return slices.Contains(e.PresetDeckIDs, id) },
			)
		case *UnlockPresetDecksAssignedEvent:
			assigned = append(slices.Clone(assigned), e.PresetDeckIDs...)
		default:
			return nil, ErrInvalidStarterSetState
		}
	}
	return assigned, nil
}

// ライフサイクルの状態によらず変えられ、スターターセットの状態を見ない（状態をほかの情報と依存させないため。core#227 の決定 D）。
// 新しく割り当てるプリセットデッキ（今の一覧に無いもの）は公開中だけ（2026-12-14 オーナー。core#228）。今の一覧のものは、使用不可になっていても
// そのまま残せる。外す → 割り当てるの順に出す。並べ替えだけでは差が出ない（一覧の順は割り当てた順のまま）。
// 変えても同じになる操作（同じ一覧）は、イベントを作らない（画面の revision を古くしないため）
func (c SetUnlockPresetDecksCommand) Decide(state SetUnlockPresetDecksState, now time.Time) ([]domain.Event, error) {
	if _, err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if duplicated(c.PresetDeckIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(c.PresetDeckIDs, state.PresetDeckIDs)
	assigned := missingFrom(state.PresetDeckIDs, c.PresetDeckIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	if unavailable := state.unavailable(assigned); unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &UnlockPresetDecksUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			StarterSetID:           c.StarterSetID,
			PresetDeckIDs:          unassigned,
			UnassignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &UnlockPresetDecksAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			StarterSetID:         c.StarterSetID,
			PresetDeckIDs:        assigned,
			AssignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 新しく割り当てるもの（assigned。割り当てる一覧の順）のうち、無い（登録していない・削除した）ものと、公開中でないもの。
// 使えないものが無ければ nil。無いものと公開中でないものを分けるのは、画面の項目の誤りの型が違うため
func (s SetUnlockPresetDecksState) unavailable(assigned []presetdeck.ID) *AssignmentUnavailableError[presetdeck.ID] {
	var unavailable AssignmentUnavailableError[presetdeck.ID]
	for _, presetDeckID := range assigned {
		registered, ok := s.PresetDeckLifecycles[presetDeckID].(presetdeck.Registered)
		switch {
		case !ok:
			unavailable.NotFoundIDs = append(unavailable.NotFoundIDs, presetDeckID)
		case registered.Status != presetdeck.StatusPublished:
			unavailable.UnavailableIDs = append(unavailable.UnavailableIDs, presetDeckID)
		}
	}
	if len(unavailable.NotFoundIDs) == 0 && len(unavailable.UnavailableIDs) == 0 {
		return nil
	}
	return &unavailable
}
