package query

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/pagination"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/query/readmodel"
)

// 紐づいたオペレーターの行が read model に無い。登録の投影が遅れているあいだだけ起きる（待てば直る）
var ErrOperatorNotProjected = errors.New("query: operator is not projected")

// 認証のミドルウェアがオペレーターを載せていない。resolver が先に認可で断るので、ここに来たらコードの誤り
var ErrNoOperatorInContext = errors.New("query: no operator in context")

// presentation 層に read model の作りを見せず、表示に要る値だけを返す。配列は新しい順で、先頭が今の値
type Operator struct {
	ID           uuid.UUID
	RegisteredAt time.Time
	UpdatedAt    time.Time
	Emails       []readmodel.OperatorEmail
	Subjects     []readmodel.OperatorSubject
}

// 並び順（更新日時の新しい順 → 公開 ID）の位置と、最初のページを読んだ時点。項目名を 1 文字にするのはカーソルを短くするため
type OperatorListCursor struct {
	AsOf       time.Time `json:"a"`
	UpdatedAt  time.Time `json:"u"`
	OperatorID uuid.UUID `json:"i"`
}

func (c OperatorListCursor) Validate() error {
	if c.AsOf.IsZero() || c.UpdatedAt.IsZero() || c.OperatorID == uuid.Nil {
		return errors.New("as of, updated at and operator id are required")
	}
	return nil
}

// 読み出しの関数に渡す条件。AsOf より後に更新された行は読まない
type ListOperatorsCondition struct {
	AsOf  time.Time
	After *OperatorListCursor
	Limit int
}

type ListOperatorsFunc func(ctx context.Context, condition ListOperatorsCondition) ([]Operator, error)

// 無ければ ErrOperatorNotProjected
type GetOperatorFunc func(ctx context.Context, operatorID uuid.UUID) (Operator, error)

// 実装は domain.Identifier[operator.ID].PublicID
type OperatorPublicIDFunc func(ctx context.Context, operatorID operator.ID) (uuid.UUID, error)

type OperatorHandler struct {
	listOperators ListOperatorsFunc
	getOperator   GetOperatorFunc
	publicID      OperatorPublicIDFunc
	now           func() time.Time
}

func NewOperatorHandler(
	listOperators ListOperatorsFunc, getOperator GetOperatorFunc, publicID OperatorPublicIDFunc, now func() time.Time,
) *OperatorHandler {
	return &OperatorHandler{listOperators: listOperators, getOperator: getOperator, publicID: publicID, now: now}
}

// 紐づいたオペレーター自身。context の内部 ID を公開 ID に引き直して read model を読む
func (q *OperatorHandler) Me(ctx context.Context) (Operator, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return Operator{}, ErrNoOperatorInContext
	}
	publicID, err := q.publicID(ctx, operatorID)
	if err != nil {
		return Operator{}, err
	}
	return q.getOperator(ctx, publicID)
}

// 更新日時の新しい順に、最初のページを読んだ時点（AsOf）までに更新された行だけを読む。
// 時点で止めないと、読んでいる間に更新された行が先頭へ移り、次のページで重なったり飛んだりするため。
// 時点の後に変わった行は、画面が最初のページを読み直すと先頭に出る。
// 入力の誤りは input.Errors（まとめて返す）。項目名は GraphQL の引数の名前
func (q *OperatorHandler) List(ctx context.Context, first *int, after *string) (pagination.Connection[Operator], error) {
	page, err := pagination.NewCondition[OperatorListCursor](first, after)
	invalid := input.Errors{}
	if errors.Is(err, pagination.ErrFirstOutOfRange) {
		invalid = append(invalid, &input.OutOfRange{Field: "first", Min: pagination.MinFirst, Max: pagination.MaxFirst})
	}
	if errors.Is(err, pagination.ErrInvalidCursor) {
		invalid = append(invalid, &input.InvalidFormat{Field: "after"})
	}
	if len(invalid) > 0 {
		return pagination.Connection[Operator]{}, invalid
	}
	if err != nil {
		return pagination.Connection[Operator]{}, err
	}
	// DB の日時はマイクロ秒までなので、切り捨てて「この時点まで」に入る行を DB の比べ方とそろえる
	asOf := q.now().Truncate(time.Microsecond)
	if page.After != nil {
		asOf = page.After.AsOf
	}
	operators, err := q.listOperators(ctx, ListOperatorsCondition{AsOf: asOf, After: page.After, Limit: page.FetchLimit()})
	if err != nil {
		return pagination.Connection[Operator]{}, err
	}
	return pagination.BuildConnection(operators, page, func(row Operator) OperatorListCursor {
		return OperatorListCursor{AsOf: asOf, UpdatedAt: row.UpdatedAt, OperatorID: row.ID}
	})
}
