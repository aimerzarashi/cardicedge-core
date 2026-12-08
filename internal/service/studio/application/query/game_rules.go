package query

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/gamerules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 読むルールの行が read model に無い。起動時の登録の投影が遅れているあいだだけ起きる（待てば直る）。
// 既定の値に黙って戻さないのは、登録したルールと違う値を見せないため
var ErrGameRulesNotProjected = errors.New("query: game rules is not projected")

// presentation 層に read model の作りを見せず、表示に要る値だけを返す
type GameRules struct {
	ID    uuid.UUID
	Name  string
	Rules readmodel.GameRulesValuesMetadata
}

// 比べ方をそろえた名前で 1 件読む。無ければ ErrGameRulesNotProjected
type GetGameRulesByNameFunc func(ctx context.Context, normalizedName string) (GameRules, error)

type GameRulesHandler struct {
	getByName GetGameRulesByNameFunc
}

func NewGameRulesHandler(getByName GetGameRulesByNameFunc) *GameRulesHandler {
	return &GameRulesHandler{getByName: getByName}
}

// 起動時に登録した既定の名前のルール。ルールを選べるようにするまでは、画面はこれだけを読む
func (q *GameRulesHandler) GetDefault(ctx context.Context) (GameRules, error) {
	return q.getByName(ctx, domain.NormalizeName(gamerules.DefaultName))
}
