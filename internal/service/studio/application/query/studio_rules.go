package query

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 起きる場面と、既定の値に戻さない理由は ErrGameRulesNotProjected と同じ
var ErrStudioRulesNotProjected = errors.New("query: studio rules is not projected")

// presentation 層に read model の作りを見せず、表示に要る値だけを返す
type StudioRules struct {
	ID    uuid.UUID
	Name  string
	Rules readmodel.StudioRulesValuesMetadata
}

// 比べ方をそろえた名前で 1 件読む。無ければ ErrStudioRulesNotProjected
type GetStudioRulesByNameFunc func(ctx context.Context, normalizedName string) (StudioRules, error)

type StudioRulesHandler struct {
	getByName GetStudioRulesByNameFunc
}

func NewStudioRulesHandler(getByName GetStudioRulesByNameFunc) *StudioRulesHandler {
	return &StudioRulesHandler{getByName: getByName}
}

// 起動時に登録した既定の名前のルール。ルールを選べるようにするまでは、画面はこれだけを読む
func (q *StudioRulesHandler) GetDefault(ctx context.Context) (StudioRules, error) {
	return q.getByName(ctx, domain.NormalizeName(studiorules.DefaultName))
}
