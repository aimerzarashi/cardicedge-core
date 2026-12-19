package npcmindset_test

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/require"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset/npcmindsettest"
)

// 削除は、ライフサイクルの状態のタグと、名簿の持ち主・今の名前のタグを書く（性能のタグは書かない）。名前を手放し、ほかの思考パターンが使える
func TestDecideDelete_DeletesTheDraftAndReleasesItsName(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)

	events := f.delete(t, history...)

	require.Equal(t, []domain.Event{&npcmindset.DeletedEvent{
		EventMeta: domain.NewEventMeta(changedAt), NPCMindsetID: f.id,
		Name: npcmindsettest.Name(t, "バランス"), DeletedByOperatorID: f.operatorID,
	}}, events)
	require.Equal(t, []domain.Tag{
		npcmindset.LifecycleTag(f.id), npcmindset.NameTag(npcmindsettest.Name(t, "バランス")), npcmindset.NameOwnerTag(f.id),
	}, events[0].WriteTags())
	f.other(t, 41).register(t, "バランス", then(history, events)...)
}

// 今の名前のタグは読む前に分からないが、持ち主のタグで読んだ名前のイベントに付いた版で書く
// （ほかの思考パターンが手放したあとに得た名前でも、手放したイベントの分まで数えた版になる）。比べる位置は持ち主のイベントまで含む。
// 2 つの重みのタグは読むだけで、書く版には入れず、進んでいないことだけを確かめる
func TestDecideDelete_WritesTheCurrentNameTagAtItsVersion(t *testing.T) {
	f := newFixture(t)
	other := f.other(t, 41)
	history := other.register(t, "バランス")
	history = then(history, f.register(t, "侵略型", history...))
	history = then(history, other.rename(t, "育成型", history...))
	history = then(history, f.rename(t, "バランス", history...))
	command := f.deleteCommand()
	loaded := load(command, history...)
	events := decide(t, command, history...)

	condition := domain.NewSaveCondition(slices.Concat(command.RevisionTags(), command.ReferenceTags()), loaded, events)

	require.Equal(t, int64(3), condition.Write[npcmindset.NameTag(npcmindsettest.Name(t, "バランス"))])
	require.Equal(t, int64(4), domain.LastPositionOf(command.RevisionTags(), loaded))
	require.Equal(t, int64(1), condition.Read[npcmindset.ActionWeightsSpecTag(f.id)])
	require.Equal(t, int64(1), condition.Read[npcmindset.CriterionWeightsSpecTag(f.id)])
}

// 画面が見た後に重みが変わっていれば、削除の revision の比べで断れるよう、重みのイベントの位置も比べる位置に入る
func TestDecideDelete_ComparesTheWeightsPositions(t *testing.T) {
	f := newFixture(t)
	history := f.draft(t)
	history = then(history, f.setActionWeights(t, aggressiveActionWeights(t), history...))
	history = then(history, f.setCriterionWeights(t, aggressiveCriterionWeights(t), history...))
	command := f.deleteCommand()

	position := domain.LastPositionOf(command.RevisionTags(), load(command, history...))

	require.Equal(t, int64(3), position)
}

// 公開したことがあるものは NPC のアバターから使われうるため、使用不可にしても消せない
func TestDecideDelete_RejectsAfterPublished(t *testing.T) {
	tests := map[string]func(f fixture, t *testing.T) []domain.Event{
		"published": fixture.published,
		"unavailable_after_published": func(f fixture, t *testing.T) []domain.Event {
			history := f.published(t)
			return then(history, f.changeAvailability(t, master.AvailabilityUnavailable, history...))
		},
	}
	for name, history := range tests {
		t.Run(name, func(t *testing.T) {
			f := newFixture(t)

			err := decideError(t, f.deleteCommand(), history(f, t)...)

			require.ErrorIs(t, err, npcmindset.ErrAlreadyPublished)
		})
	}
}

// 削除は、使用可否と重み 2 つのタグも読んで、画面が見た後に変わっていれば断る。公開のタグは読むだけで、画面の revision と比べない
func TestDeleteCommand_ReadsTheSpecAndAvailabilityTagsToo(t *testing.T) {
	f := newFixture(t)
	command := f.deleteCommand()

	require.ElementsMatch(t, []domain.Tag{
		npcmindset.LifecycleTag(f.id), npcmindset.AvailabilityTag(f.id), npcmindset.NameOwnerTag(f.id),
		npcmindset.ActionWeightsSpecTag(f.id), npcmindset.CriterionWeightsSpecTag(f.id),
	}, command.RevisionTags())
	require.Equal(t, []domain.Tag{npcmindset.PublicationTag(f.id)}, command.ReferenceTags())
}

func TestDecideDelete_RejectsUnregisteredAndDeleted(t *testing.T) {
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

			err := decideError(t, f.deleteCommand(), tt.history(f, t)...)

			require.ErrorIs(t, err, tt.want)
		})
	}
}
