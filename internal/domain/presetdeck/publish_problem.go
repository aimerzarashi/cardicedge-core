package presetdeck

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain/card"

// 使用可で公開できない理由
type PublishProblem interface {
	isPublishProblem()
}

// 合計が決まりの枚数とちょうど同じでない
type TotalCardCountMismatched struct {
	TotalCount    int
	RequiredCount int
}

// 同じカードの枚数の上限を超えている
type CardDuplicatesExceeded struct {
	CardIDs  []card.ID
	MaxCount int
}

type CardsUnavailable struct {
	CardIDs []card.ID
}

type CardsUnpublished struct {
	CardIDs []card.ID
}

func (TotalCardCountMismatched) isPublishProblem() {}
func (CardDuplicatesExceeded) isPublishProblem()   {}
func (CardsUnavailable) isPublishProblem()         {}
func (CardsUnpublished) isPublishProblem()         {}
