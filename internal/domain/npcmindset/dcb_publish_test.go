package npcmindset_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
)

// 公開した時点の姿をまるごと持ち、公開のタグだけを書く。中身が同じでも、公開するたびに出す
func TestDecidePublish_EmitsTheSnapshotEveryTime(t *testing.T) {
	f := newFixture(t)
	history := f.publishable(t)

	first := f.publish(t, history...)
	second := f.publish(t, then(history, first)...)

	want := []domain.Event{f.snapshot(t, master.AvailabilityAvailable, aggressiveActionWeights(t), aggressiveCriterionWeights(t))}
	require.Equal(t, want, first)
	require.Equal(t, want, second)
	require.Equal(t, []domain.Tag{npcmindset.PublicationTag(f.id)}, first[0].WriteTags())
}

// 公開に満たす条件は無いので、使用不可でも公開でき、使用不可であることを持つ
func TestDecidePublish_PublishesUnavailableToo(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.changeAvailability(t, master.AvailabilityUnavailable, history...))

	events := f.publish(t, history...)

	require.Equal(t, []domain.Event{
		f.snapshot(t, master.AvailabilityUnavailable, npcmindset.DefaultActionWeights(), npcmindset.DefaultCriterionWeights()),
	}, events)
}

// 公開のタグは書くが、画面の revision と比べない（公開で画面を古くしないため）。中身のタグは読んで比べる
func TestPublishCommand_WritesThePublicationTagWithoutComparingIt(t *testing.T) {
	f := newFixture(t)
	history := f.published(t)
	command := f.publishCommand()
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(1), condition.Write[npcmindset.PublicationTag(f.id)])
	require.NotContains(t, condition.Read, npcmindset.PublicationTag(f.id))
	require.Equal(t, int64(2), condition.Read[npcmindset.ActionWeightsSpecTag(f.id)])
	require.Equal(t, int64(2), condition.Read[npcmindset.CriterionWeightsSpecTag(f.id)])
	// 最後に中身を変えたイベントの位置。その後の公開は数えない
	require.Equal(t, int64(len(history)-1), domain.LastPositionOf(command.RevisionTags(), loaded))
}

func TestDecidePublish_RejectsUnregisteredAndDeleted(t *testing.T) {
	tests := map[string]struct {
		history func(f fixture, t *testing.T) []domain.Event
		want    error
	}{
		"unregistered": {history: func(fixture, *testing.T) []domain.Event { return nil }, want: npcmindset.ErrNPCMindsetNotFound},
		"deleted":      {history: fixture.deleted, want: npcmindset.ErrNPCMindsetDeleted},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.publishCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
