package starterset

import (
	"slices"
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/grantdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 入力は「この一覧にする」で、外す・割り当てるの差分は Decide が作る（画面が一覧を持って送るため）。
// 新しく割り当てるものが公開中かは Decide が、読んだ相手のライフサイクルの状態で確かめる
type SetGrantDecksCommand struct {
	StarterSetID        ID
	GrantDeckIDs        []grantdeck.ID
	ChangedByOperatorID operator.ID
}

// 書くのは配るデッキのタグだけだが、ライフサイクルのタグも読んで、画面が見た後に削除されていれば断る
func (c SetGrantDecksCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{LifecycleTag(c.StarterSetID), GrantDecksSpecTag(c.StarterSetID)}
}

// 割り当てる配布デッキのライフサイクルのタグ（新しく割り当てるものが公開中かを見るため）。ほかのリソースのイベントなので、
// 画面の revision と比べず、保存のときに進んでいないことだけを確かめる（読んでから保存するまでの間に使用不可にされたら、
// 読み直して判断し直す）。相手の側はスターターセットのタグを読まないので、相手の公開・使用不可はこの操作を待たない。
// どれが新しいかは読むまで分からないので、割り当てるものをすべて読む。
// core#227 の決定 G（読むが衝突の条件に入れない）を、2026-12-14 に読むタグで保存の衝突に入れる形へ変えた
func (c SetGrantDecksCommand) ReferenceTags() []domain.Tag {
	tags := make([]domain.Tag, 0, len(c.GrantDeckIDs))
	for _, grantDeckID := range c.GrantDeckIDs {
		tags = append(tags, grantdeck.LifecycleTag(grantDeckID))
	}
	return tags
}

type SetGrantDecksState struct {
	Lifecycle Lifecycle
	// 今割り当てている配布デッキ（割り当てた順）
	GrantDeckIDs []grantdeck.ID
	// 割り当てる配布デッキのライフサイクルの状態（読むタグで読む）。登録していない配布デッキは grantdeck.Unregistered
	GrantDeckLifecycles map[grantdeck.ID]grantdeck.Lifecycle
}

func (c SetGrantDecksCommand) Evolve(events []domain.RecordedEvent) (SetGrantDecksState, error) {
	lifecycle, err := EvolveLifecycle(c.StarterSetID, events)
	if err != nil {
		return SetGrantDecksState{}, err
	}
	assigned, assignedErr := evolveGrantDecks(c.StarterSetID, events)
	if assignedErr != nil {
		return SetGrantDecksState{}, assignedErr
	}
	grantDeckLifecycles := make(map[grantdeck.ID]grantdeck.Lifecycle, len(c.GrantDeckIDs))
	for _, grantDeckID := range c.GrantDeckIDs {
		grantDeckLifecycle, grantDeckErr := grantdeck.EvolveLifecycle(grantDeckID, events)
		if grantDeckErr != nil {
			return SetGrantDecksState{}, grantDeckErr
		}
		grantDeckLifecycles[grantDeckID] = grantDeckLifecycle
	}
	return SetGrantDecksState{
		Lifecycle: lifecycle, GrantDeckIDs: assigned, GrantDeckLifecycles: grantDeckLifecycles,
	}, nil
}

// 配るデッキのタグを持つイベントを順に当てて、今の一覧を作る。登録していなければ空（有るかはライフサイクルで見る）。
// 一覧は写して持つ（イベントのスライスと同じ配列を持つと、片方を書き換えたときにもう片方も変わるため）
func evolveGrantDecks(starterSetID ID, events []domain.RecordedEvent) ([]grantdeck.ID, error) {
	var assigned []grantdeck.ID
	tag := GrantDecksSpecTag(starterSetID)
	for _, recorded := range events {
		if !recorded.HasTag(tag) {
			continue
		}
		switch e := recorded.Event.(type) {
		case *RegisteredEvent:
			assigned = nil
		case *GrantDecksUnassignedEvent:
			assigned = slices.DeleteFunc(
				slices.Clone(assigned),
				func(id grantdeck.ID) bool { return slices.Contains(e.GrantDeckIDs, id) },
			)
		case *GrantDecksAssignedEvent:
			assigned = append(slices.Clone(assigned), e.GrantDeckIDs...)
		default:
			return nil, ErrInvalidStarterSetState
		}
	}
	return assigned, nil
}

// ライフサイクルの状態によらず変えられ、スターターセットの状態を見ない（状態をほかの情報と依存させないため。core#227 の決定 D）。
// 新しく割り当てる配布デッキ（今の一覧に無いもの）は公開中だけ（2026-12-14 オーナー。core#228）。今の一覧のものは、使用不可になっていても
// そのまま残せる。外す → 割り当てるの順に出す。並べ替えだけでは差が出ない（一覧の順は割り当てた順のまま）。
// 変えても同じになる操作（同じ一覧）は、イベントを作らない（画面の revision を古くしないため）
func (c SetGrantDecksCommand) Decide(state SetGrantDecksState, now time.Time) ([]domain.Event, error) {
	if _, err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if duplicated(c.GrantDeckIDs) {
		return nil, ErrAssignmentDuplicated
	}
	unassigned := missingFrom(c.GrantDeckIDs, state.GrantDeckIDs)
	assigned := missingFrom(state.GrantDeckIDs, c.GrantDeckIDs)
	if len(unassigned) == 0 && len(assigned) == 0 {
		return nil, nil
	}
	if unavailable := state.unavailable(assigned); unavailable != nil {
		return nil, unavailable
	}
	var events []domain.Event
	if len(unassigned) > 0 {
		events = append(events, &GrantDecksUnassignedEvent{
			EventMeta:              domain.NewEventMeta(now),
			StarterSetID:           c.StarterSetID,
			GrantDeckIDs:           unassigned,
			UnassignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	if len(assigned) > 0 {
		events = append(events, &GrantDecksAssignedEvent{
			EventMeta:            domain.NewEventMeta(now),
			StarterSetID:         c.StarterSetID,
			GrantDeckIDs:         assigned,
			AssignedByOperatorID: c.ChangedByOperatorID,
		})
	}
	return events, nil
}

// 新しく割り当てるもの（assigned。割り当てる一覧の順）のうち、無い（登録していない・削除した）ものと、公開中でないもの。
// 使えないものが無ければ nil。無いものと公開中でないものを分けるのは、画面の項目の誤りの型が違うため
func (s SetGrantDecksState) unavailable(assigned []grantdeck.ID) *AssignmentUnavailableError[grantdeck.ID] {
	var unavailable AssignmentUnavailableError[grantdeck.ID]
	for _, grantDeckID := range assigned {
		registered, ok := s.GrantDeckLifecycles[grantDeckID].(grantdeck.Registered)
		switch {
		case !ok:
			unavailable.NotFoundIDs = append(unavailable.NotFoundIDs, grantDeckID)
		case registered.Status != grantdeck.StatusPublished:
			unavailable.UnavailableIDs = append(unavailable.UnavailableIDs, grantDeckID)
		}
	}
	if len(unavailable.NotFoundIDs) == 0 && len(unavailable.UnavailableIDs) == 0 {
		return nil
	}
	return &unavailable
}
