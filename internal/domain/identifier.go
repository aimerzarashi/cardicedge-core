package domain

import (
	"context"

	"github.com/google/uuid"
)

type ID interface {
	~int64
	Int64() int64
	// 種別名をパッケージ名からリフレクションで取り出さず宣言させるのは、パッケージの名前を変えただけで
	// domain_entity_types と食い違うのを防ぐため。基底型がたまたま int64 の型を ID として渡せないようにする役目も兼ねる
	EntityType() EntityType
}

// entity の種別名（domain_entity_types の名前）。ほかの名前（イベントの種別名・タグの種類）と同じ string にしないのは、
// 取り違えてもコンパイルが通ってしまうため
type EntityType string

func NewEntityType(name string) EntityType {
	return EntityType(name)
}

func (t EntityType) String() string {
	return string(t)
}

type Identifier[I ID] interface {
	Issue(context.Context) (I, uuid.UUID, error)
	// 無ければ ErrEntityNotFound
	Resolve(context.Context, uuid.UUID) (I, error)
	// 複数の公開 ID を 1 回で引く。無い（種類が違うものを含む）公開 ID は結果に入れない
	ResolveAll(context.Context, []uuid.UUID) (map[uuid.UUID]I, error)
	// 内部 ID から公開 ID を引く。無ければ ErrEntityNotFound
	PublicID(context.Context, I) (uuid.UUID, error)
	// 複数の内部 ID を 1 回で引く。無い（種類が違うものを含む）内部 ID は結果に入れない
	PublicIDs(context.Context, []I) (map[I]uuid.UUID, error)
}
