package graphql

import (
	"fmt"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql/model"
)

// enum の値との対応を明示する（文字列から型を変換すると、対応が名前の一致に隠れるため）
func toAvailability(availability model.Availability) (readmodel.Availability, error) {
	switch availability {
	case model.AvailabilityAvailable:
		return readmodel.AvailabilityAvailable, nil
	case model.AvailabilityUnavailable:
		return readmodel.AvailabilityUnavailable, nil
	default:
		return "", fmt.Errorf("graphql: unknown availability: %q", availability)
	}
}

func fromAvailability(availability readmodel.Availability) (model.Availability, error) {
	switch availability {
	case readmodel.AvailabilityAvailable:
		return model.AvailabilityAvailable, nil
	case readmodel.AvailabilityUnavailable:
		return model.AvailabilityUnavailable, nil
	default:
		return "", fmt.Errorf("graphql: unknown availability: %q", availability)
	}
}

func toPublication(publication model.Publication) (readmodel.Publication, error) {
	switch publication {
	case model.PublicationUnpublished:
		return readmodel.PublicationUnpublished, nil
	case model.PublicationPublished:
		return readmodel.PublicationPublished, nil
	case model.PublicationChanged:
		return readmodel.PublicationChanged, nil
	default:
		return "", fmt.Errorf("graphql: unknown publication: %q", publication)
	}
}

func fromPublication(publication readmodel.Publication) (model.Publication, error) {
	switch publication {
	case readmodel.PublicationUnpublished:
		return model.PublicationUnpublished, nil
	case readmodel.PublicationPublished:
		return model.PublicationPublished, nil
	case readmodel.PublicationChanged:
		return model.PublicationChanged, nil
	default:
		return "", fmt.Errorf("graphql: unknown publication: %q", publication)
	}
}

// null（絞り込まない）と空のリスト（入力の誤り）は、application 層が見分けるため区別して渡す
func toAvailabilities(values []model.Availability) ([]readmodel.Availability, error) {
	if values == nil {
		return nil, nil
	}
	availabilities := make([]readmodel.Availability, 0, len(values))
	for _, value := range values {
		availability, err := toAvailability(value)
		if err != nil {
			return nil, err
		}
		availabilities = append(availabilities, availability)
	}
	return availabilities, nil
}

// null と空のリストを区別する理由は toAvailabilities と同じ
func toPublications(values []model.Publication) ([]readmodel.Publication, error) {
	if values == nil {
		return nil, nil
	}
	publications := make([]readmodel.Publication, 0, len(values))
	for _, value := range values {
		publication, err := toPublication(value)
		if err != nil {
			return nil, err
		}
		publications = append(publications, publication)
	}
	return publications, nil
}

func toMasterKind(kind model.MasterKind) (command.MasterKind, error) {
	switch kind {
	case model.MasterKindCard:
		return command.MasterKindCard, nil
	case model.MasterKindPresetDeck:
		return command.MasterKindPresetDeck, nil
	case model.MasterKindNpcDeck:
		return command.MasterKindNPCDeck, nil
	case model.MasterKindBoard:
		return command.MasterKindBoard, nil
	case model.MasterKindNpcMindset:
		return command.MasterKindNPCMindset, nil
	case model.MasterKindNpcAvatar:
		return command.MasterKindNPCAvatar, nil
	case model.MasterKindStarterSet:
		return command.MasterKindStarterSet, nil
	default:
		return "", fmt.Errorf("graphql: unknown master kind: %q", kind)
	}
}

func toQueryMasterKind(kind model.MasterKind) (query.MasterKind, error) {
	switch kind {
	case model.MasterKindCard:
		return query.MasterKindCard, nil
	case model.MasterKindPresetDeck:
		return query.MasterKindPresetDeck, nil
	case model.MasterKindNpcDeck:
		return query.MasterKindNPCDeck, nil
	case model.MasterKindBoard:
		return query.MasterKindBoard, nil
	case model.MasterKindNpcMindset:
		return query.MasterKindNPCMindset, nil
	case model.MasterKindNpcAvatar:
		return query.MasterKindNPCAvatar, nil
	case model.MasterKindStarterSet:
		return query.MasterKindStarterSet, nil
	default:
		return "", fmt.Errorf("graphql: unknown master kind: %q", kind)
	}
}

// null と空のリストを区別する理由は toAvailabilities と同じ
func toQueryMasterKinds(values []model.MasterKind) ([]query.MasterKind, error) {
	if values == nil {
		return nil, nil
	}
	kinds := make([]query.MasterKind, 0, len(values))
	for _, value := range values {
		kind, err := toQueryMasterKind(value)
		if err != nil {
			return nil, err
		}
		kinds = append(kinds, kind)
	}
	return kinds, nil
}

func toPublishCandidateFilter(filter *model.PublishCandidateFilter) (query.PublishCandidateFilter, error) {
	if filter == nil {
		return query.PublishCandidateFilter{}, nil
	}
	kinds, err := toQueryMasterKinds(filter.Kinds)
	if err != nil {
		return query.PublishCandidateFilter{}, err
	}
	publications, err := toPublications(filter.Publications)
	if err != nil {
		return query.PublishCandidateFilter{}, err
	}
	return query.PublishCandidateFilter{NameContains: filter.NameContains, Kinds: kinds, Publications: publications}, nil
}

// 種類は query（読む側）と command（公開する側）で同じ文字列
func fromMasterKind(kind string) (model.MasterKind, error) {
	switch kind {
	case string(command.MasterKindCard):
		return model.MasterKindCard, nil
	case string(command.MasterKindPresetDeck):
		return model.MasterKindPresetDeck, nil
	case string(command.MasterKindNPCDeck):
		return model.MasterKindNpcDeck, nil
	case string(command.MasterKindBoard):
		return model.MasterKindBoard, nil
	case string(command.MasterKindNPCMindset):
		return model.MasterKindNpcMindset, nil
	case string(command.MasterKindNPCAvatar):
		return model.MasterKindNpcAvatar, nil
	case string(command.MasterKindStarterSet):
		return model.MasterKindStarterSet, nil
	default:
		return "", fmt.Errorf("graphql: unknown master kind: %q", kind)
	}
}

func fromPublishCandidates(candidates []query.PublishCandidate) (*model.PublishCandidates, error) {
	converted := make([]*model.PublishCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		kind, err := fromMasterKind(string(candidate.Kind))
		if err != nil {
			return nil, err
		}
		availability, err := fromAvailability(candidate.Availability)
		if err != nil {
			return nil, err
		}
		publication, err := fromPublication(candidate.Publication)
		if err != nil {
			return nil, err
		}
		converted = append(converted, &model.PublishCandidate{
			Kind: kind, ID: candidate.ID, Name: candidate.Name,
			Availability: availability, Publication: publication, Revision: candidate.Revision,
		})
	}
	return &model.PublishCandidates{Candidates: converted}, nil
}

func toPublishRequests(masters []*model.PublishMasterInput) ([]command.PublishRequest, error) {
	requests := make([]command.PublishRequest, 0, len(masters))
	for _, master := range masters {
		kind, err := toMasterKind(master.Kind)
		if err != nil {
			return nil, err
		}
		requests = append(requests, command.PublishRequest{Kind: kind, ID: master.ID, Revision: master.Revision})
	}
	return requests, nil
}

func fromPublishResults(results []command.PublishResult) (*model.PublishMastersSuccess, error) {
	converted := make([]*model.PublishMasterResult, 0, len(results))
	for _, result := range results {
		kind, err := fromMasterKind(string(result.Kind))
		if err != nil {
			return nil, err
		}
		outcome, err := fromPublishOutcome(result.Outcome)
		if err != nil {
			return nil, err
		}
		converted = append(converted, &model.PublishMasterResult{Kind: kind, ID: result.ID, Outcome: outcome})
	}
	return &model.PublishMastersSuccess{Results: converted}, nil
}

func fromPublishOutcome(outcome command.PublishOutcome) (model.PublishMasterOutcome, error) {
	switch o := outcome.(type) {
	case command.Published:
		return &model.MasterPublished{Revision: o.Revision}, nil
	case command.PublishRefused:
		problems := make([]model.PublishProblem, 0, len(o.Problems))
		for _, problem := range o.Problems {
			converted, err := fromPublishProblem(problem)
			if err != nil {
				return nil, err
			}
			problems = append(problems, converted)
		}
		return &model.MasterPublishRefused{Problems: problems}, nil
	case command.PublishConflicted:
		return &model.RevisionConflictError{Message: "revision conflict"}, nil
	case command.PublishTargetNotFound:
		return &model.MasterNotFoundError{Message: "master not found"}, nil
	default:
		return nil, fmt.Errorf("graphql: unknown publish outcome: %T", outcome)
	}
}

// 理由を application 層に足したのに写し方を足し忘れたら、黙って捨てずに止める
func fromPublishProblem(problem command.PublishProblem) (model.PublishProblem, error) {
	switch p := problem.(type) {
	case command.SpellEffectMissing:
		return &model.SpellEffectMissingProblem{Message: "spell has no effect"}, nil
	case command.DeckTotalCardCountMismatched:
		return &model.DeckTotalCardCountMismatchedProblem{
			Message: "deck total card count does not match", TotalCount: p.TotalCount, RequiredCount: p.RequiredCount,
		}, nil
	case command.DeckCardDuplicatesExceeded:
		cards, err := fromMasterReferences(p.Cards)
		if err != nil {
			return nil, err
		}
		return &model.DeckCardDuplicatesExceededProblem{
			Message: "deck has too many copies of the same card", Cards: cards, MaxCount: p.MaxCount,
		}, nil
	case command.AssignmentMissing:
		kind, err := fromMasterKind(string(p.Kind))
		if err != nil {
			return nil, err
		}
		return &model.AssignmentMissingProblem{Message: "assignment is missing", Kind: kind}, nil
	case command.ReferencesUnavailable:
		references, err := fromMasterReferences(p.References)
		if err != nil {
			return nil, err
		}
		return &model.ReferencesUnavailableProblem{Message: "references are unavailable", References: references}, nil
	case command.ReferencesUnpublished:
		references, err := fromMasterReferences(p.References)
		if err != nil {
			return nil, err
		}
		return &model.ReferencesUnpublishedProblem{Message: "references are unpublished", References: references}, nil
	case command.BoardPublishProblem:
		return fromBoardPublishProblem(string(p.Kind), fromCommandPositions(p.Positions))
	default:
		return nil, fmt.Errorf("graphql: unknown publish problem: %T", problem)
	}
}

func fromMasterReferences(references []command.MasterReference) ([]*model.MasterReference, error) {
	converted := make([]*model.MasterReference, 0, len(references))
	for _, reference := range references {
		kind, err := fromMasterKind(string(reference.Kind))
		if err != nil {
			return nil, err
		}
		converted = append(converted, &model.MasterReference{Kind: kind, ID: reference.ID, Name: reference.Name})
	}
	return converted, nil
}
