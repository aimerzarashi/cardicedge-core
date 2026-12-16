package domain_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	ownerTag  = domain.NewTag(domain.NewTagType("test.owner"), domain.NewTagValue("1"))
	oldName   = domain.NewTag(domain.NewTagType("test.name"), domain.NewTagValue("old"))
	newName   = domain.NewTag(domain.NewTagType("test.name"), domain.NewTagValue("new"))
	targetTag = domain.NewTag(domain.NewTagType("test.target"), domain.NewTagValue("9"))
)

func recorded(position int64, tags ...domain.RecordedTag) domain.RecordedEvent {
	return domain.RecordedEvent{Position: position, Tags: tags}
}

func at(tag domain.Tag, version int64) domain.RecordedTag {
	return domain.RecordedTag{Tag: tag, Version: version}
}

func TestWriteVersions_CollectsTagsOfReadEventsExceptReadTags(t *testing.T) {
	events := []domain.RecordedEvent{
		recorded(10, at(ownerTag, 1), at(oldName, 1)),
		recorded(12, at(targetTag, 3)),
	}

	versions := domain.WriteVersions([]domain.Tag{ownerTag, newName}, []domain.Tag{targetTag}, events)

	require.Equal(t, domain.Versions{ownerTag: 1, newName: 0, oldName: 1}, versions)
}

func TestWriteVersions_TakesLatestVersionOfEachTag(t *testing.T) {
	events := []domain.RecordedEvent{
		recorded(10, at(ownerTag, 1)),
		recorded(11, at(ownerTag, 2)),
	}

	require.Equal(t, domain.Versions{ownerTag: 2}, domain.WriteVersions([]domain.Tag{ownerTag}, nil, events))
}

func TestReadVersions_HasOnlyReadTags(t *testing.T) {
	events := []domain.RecordedEvent{
		recorded(10, at(ownerTag, 1)),
		recorded(12, at(targetTag, 3), at(oldName, 2)),
	}

	versions := domain.ReadVersions([]domain.Tag{targetTag, newName}, events)

	require.Equal(t, domain.Versions{targetTag: 3, newName: 0}, versions)
}

func TestBoundary_PositionIsLastEventOfWriteTags(t *testing.T) {
	boundary := domain.NewBoundary([]domain.Tag{ownerTag}, []domain.Tag{targetTag}, func([]domain.RecordedEvent) (struct{}, error) {
		return struct{}{}, nil
	})
	events := []domain.RecordedEvent{
		recorded(10, at(ownerTag, 1)),
		recorded(12, at(targetTag, 1)),
	}

	require.Equal(t, int64(10), boundary.Position(events))
}

func TestBoundary_PositionCanBeNarrowed(t *testing.T) {
	boundary := domain.NewBoundary([]domain.Tag{ownerTag, newName}, nil, func([]domain.RecordedEvent) (struct{}, error) {
		return struct{}{}, nil
	}).WithPosition(func(events []domain.RecordedEvent) int64 {
		return domain.LastPositionOf([]domain.Tag{ownerTag}, events)
	})
	events := []domain.RecordedEvent{
		recorded(10, at(ownerTag, 1)),
		recorded(15, at(newName, 4)),
	}

	require.Equal(t, int64(10), boundary.Position(events))
}

func TestBoundary_ConditionSplitsWriteAndReadVersions(t *testing.T) {
	boundary := domain.NewBoundary([]domain.Tag{ownerTag}, []domain.Tag{targetTag}, func([]domain.RecordedEvent) (struct{}, error) {
		return struct{}{}, nil
	})
	events := []domain.RecordedEvent{
		recorded(10, at(ownerTag, 1)),
		recorded(12, at(targetTag, 2)),
	}

	write := domain.Versions{ownerTag: 1}
	read := domain.Versions{targetTag: 2}
	require.Equal(t, domain.SaveCondition{Write: write, Read: read}, boundary.Condition(events))
	require.Equal(t, []domain.Tag{ownerTag, targetTag}, boundary.Tags())
}
