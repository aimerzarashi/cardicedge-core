package npcavatar

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 入力は「この一覧にする」で、外す・割り当てるの差分は Decide が作る（画面が一覧を持って送るため）。
// 新しく割り当てるデッキが使用可かは Decide が、読んだデッキのライフサイクルと使用可否で確かめる
type SetDecksCommand struct {
	NPCAvatarID         ID
	NPCDeckIDs          []npcdeck.ID
	ChangedByOperatorID operator.ID
}

// 使う思考パターンと分けるのは、別の操作（別の画面の欄）で変え、互いに衝突させず revision も古くしないため
// （性能は衝突しない単位ごとに分ける。core#226 の決定 C）。ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る
func (c SetDecksCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.NPCAvatarID), DecksSpecTag(c.NPCAvatarID)}
}

// 割り当てるデッキのライフサイクルと使用可否のタグ（新しく割り当てるデッキが使用可かを見るため）。ほかのリソースのイベントなので、
// 画面の revision と比べず、保存のときに進んでいないことだけを確かめる（読んでから保存するまでの間に使用不可にされたら、
// 読み直して判断し直す）。デッキの側は NPC のアバターのタグを読まないので、デッキの使用可否の変更はこの操作を待たない。
// どのデッキが新しいかは読むまで分からないので、割り当てるデッキをすべて読む（今の一覧のデッキが使用不可になっても、
// 読み直して同じ判断になるだけ）。core#226 の決定 G（読むが衝突の条件に入れない）を、2026-12-14 に読むタグで保存の衝突に入れる形へ変えた
func (c SetDecksCommand) ReferenceTags() []domain.Tag {
	tags := make([]domain.Tag, 0, 2*len(c.NPCDeckIDs))
	for _, npcDeckID := range c.NPCDeckIDs {
		tags = append(tags, npcdeck.LifecycleTag(npcDeckID), npcdeck.AvailabilityTag(npcDeckID))
	}
	return tags
}

type SetDecksState struct {
	Lifecycle Lifecycle
	// 今割り当てているデッキ（割り当てた順）
	NPCDeckIDs []npcdeck.ID
	// 割り当てるデッキのライフサイクルの状態（読むタグで読む）。登録されていないデッキは npcdeck.Unregistered
	NPCDeckLifecycles map[npcdeck.ID]npcdeck.Lifecycle
	// 無い（登録していない・削除した）ものを除くのはライフサイクルの役目で、ここは使用可否だけを持つ
	NPCDeckAvailabilities map[npcdeck.ID]master.Availability
}

func (c SetDecksCommand) Evolve(events []domain.RecordedEvent) (SetDecksState, error) {
	lifecycle, err := EvolveLifecycle(c.NPCAvatarID, events)
	if err != nil {
		return SetDecksState{}, err
	}
	assigned, assignedErr := EvolveDecks(c.NPCAvatarID, events)
	if assignedErr != nil {
		return SetDecksState{}, assignedErr
	}
	npcDeckLifecycles := make(map[npcdeck.ID]npcdeck.Lifecycle, len(c.NPCDeckIDs))
	npcDeckAvailabilities := make(map[npcdeck.ID]master.Availability, len(c.NPCDeckIDs))
	for _, npcDeckID := range c.NPCDeckIDs {
		npcDeckLifecycle, npcDeckErr := npcdeck.EvolveLifecycle(npcDeckID, events)
		if npcDeckErr != nil {
			return SetDecksState{}, npcDeckErr
		}
		npcDeckLifecycles[npcDeckID] = npcDeckLifecycle
		npcDeckAvailability, availabilityErr := npcdeck.EvolveAvailability(npcDeckID, events)
		if availabilityErr != nil {
			return SetDecksState{}, availabilityErr
		}
		npcDeckAvailabilities[npcDeckID] = npcDeckAvailability
	}
	return SetDecksState{
		Lifecycle:             lifecycle,
		NPCDeckIDs:            assigned,
		NPCDeckLifecycles:     npcDeckLifecycles,
		NPCDeckAvailabilities: npcDeckAvailabilities,
	}, nil
}

// ライフサイクルの状態によらず変えられ、NPC のアバターの状態を見ない（状態をほかの情報と依存させないため。core#226 の決定 D）。
// 新しく割り当てるデッキ（今の一覧に無いデッキ）は使用可だけで、公開したことが無くてもよい（公開のときに確かめる。2026-12-19 オーナー。core#231）。今の一覧のデッキは、使用不可になっていても
// そのまま残せる（外さずに、ほかのデッキだけを変えられるように）。
// 外す → 割り当てるの順に出す。並べ替えだけでは差が出ない（一覧の順は割り当てた順のまま）。
// 変えても同じになる操作（同じ一覧）は、イベントを作らない（画面の revision を古くしないため）
func (c SetDecksCommand) Decide(state SetDecksState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if duplicated(c.NPCDeckIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(c.NPCDeckIDs, state.NPCDeckIDs)
	assigned := missingFrom(state.NPCDeckIDs, c.NPCDeckIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	unavailable := unavailableNPCDecks(assigned, state.NPCDeckLifecycles, state.NPCDeckAvailabilities)
	if unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &DecksUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			NPCAvatarID:            c.NPCAvatarID,
			NPCDeckIDs:             unassigned,
			UnassignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &DecksAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			NPCAvatarID:          c.NPCAvatarID,
			NPCDeckIDs:           assigned,
			AssignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 新しく割り当てるデッキ（割り当てる一覧の順）のうち、無い（登録していない・削除した）ものと、登録済みで使用可でないもの。
// 使えないものが無ければ nil
func unavailableNPCDecks(
	assigned []npcdeck.ID,
	lifecycles map[npcdeck.ID]npcdeck.Lifecycle,
	availabilities map[npcdeck.ID]master.Availability,
) *AssignmentUnavailableError[npcdeck.ID] {
	var unavailable AssignmentUnavailableError[npcdeck.ID]
	for _, npcDeckID := range assigned {
		_, registered := lifecycles[npcDeckID].(npcdeck.Registered)
		switch {
		case !registered:
			unavailable.NotFoundIDs = append(unavailable.NotFoundIDs, npcDeckID)
		case availabilities[npcDeckID] != master.AvailabilityAvailable:
			unavailable.UnavailableIDs = append(unavailable.UnavailableIDs, npcDeckID)
		}
	}
	if len(unavailable.NotFoundIDs) == 0 && len(unavailable.UnavailableIDs) == 0 {
		return nil
	}
	return &unavailable
}
