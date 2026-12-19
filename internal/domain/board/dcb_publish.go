package board

import (
	"time"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
)

// 公開した時点の姿（Snapshot）を出す。中身が前と同じでも出す（公開は何度もする操作で、変わったかはここで見ない。core#231）
// 大きさの範囲を値で受け取るのは、studio_rules のタグを読むには studiorule を import することになり、循環するため
// （studiorule が SizeRange のために board を import している）。範囲を変えた直後の公開は、変える前の範囲で通ることがある
type PublishCommand struct {
	BoardID               ID
	SizeRange             SizeRange
	PublishedByOperatorID operator.ID
}

// 公開する中身のタグは、画面が見た後に変わっていれば断る。公開のタグを revision と比べないのは、公開しただけで画面を古くしないため
func (c PublishCommand) RevisionTags() []domain.Tag {
	return []domain.Tag{
		LifecycleTag(c.BoardID),
		AvailabilityTag(c.BoardID),
		NameOwnerTag(c.BoardID),
		LayoutSpecTag(c.BoardID),
		DefaultRulesSpecTag(c.BoardID),
	}
}

func (c PublishCommand) ReferenceTags() []domain.Tag {
	return []domain.Tag{PublicationTag(c.BoardID)}
}

type PublishState struct {
	Lifecycle    Lifecycle
	Availability master.Availability
	Name         Name
	Layout       Layout
	DefaultRules DefaultRules
}

func (c PublishCommand) Evolve(events []domain.RecordedEvent) (PublishState, error) {
	lifecycle, err := EvolveLifecycle(c.BoardID, events)
	if err != nil {
		return PublishState{}, err
	}
	availability, availabilityErr := EvolveAvailability(c.BoardID, events)
	if availabilityErr != nil {
		return PublishState{}, availabilityErr
	}
	name, nameErr := EvolveCurrentName(c.BoardID, events)
	if nameErr != nil {
		return PublishState{}, nameErr
	}
	layout, layoutErr := evolveLayout(c.BoardID, events)
	if layoutErr != nil {
		return PublishState{}, layoutErr
	}
	defaultRules, rulesErr := evolveDefaultRules(c.BoardID, events)
	return PublishState{
		Lifecycle: lifecycle, Availability: availability, Name: name, Layout: layout, DefaultRules: defaultRules,
	}, rulesErr
}

// 使用不可なら中身を確かめない（card.PublishCommand と同じ）
func (c PublishCommand) Decide(state PublishState, now time.Time) ([]domain.Event, error) {
	if err := requireRegistered(state.Lifecycle); err != nil {
		return nil, err
	}
	if state.Availability == master.AvailabilityAvailable {
		if problems := state.Layout.PublishProblems(c.SizeRange); len(problems) > 0 {
			return nil, &NotPublishableError{Problems: problems}
		}
	}
	event := &PublishedEvent{
		EventMeta:             domain.NewEventMeta(now),
		BoardID:               c.BoardID,
		Name:                  state.Name,
		Availability:          state.Availability,
		Size:                  state.Layout.Size(),
		Tiles:                 state.Layout.Tiles(),
		Connections:           state.Layout.Connections(),
		Pairs:                 state.Layout.Pairs(),
		DefaultRules:          state.DefaultRules,
		PublishedByOperatorID: c.PublishedByOperatorID,
	}
	return []domain.Event{event}, nil
}
