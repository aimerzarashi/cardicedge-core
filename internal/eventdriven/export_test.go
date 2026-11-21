package eventdriven

import (
	"context"
	"fmt"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
)

// 登録した投影に、イベントの並びを当てて書かせる。Hub がイベントを拾って投影する流れを通さずに、テストから直接呼ぶ
func Project(ctx context.Context, hub *Hub, name string, events []eventstore.LoadedEvent) error {
	for _, registered := range hub.registered {
		if registered.name == name && registered.projection != nil {
			return registered.projection.project(ctx, events)
		}
	}
	return fmt.Errorf("projection %q is not registered", name)
}

// その種別を購読する購読者すべてに、集約を処理の列へ直接積む。やることの表を通さないので、積む順番をテストが決められる
func Enqueue(hub *Hub, entityTypeID domaindef.EntityTypeID, entityID int64) {
	for _, subscriberID := range hub.routes[entityTypeID] {
		hub.scheduler.enqueue(workKey{subscriberID: subscriberID, entityTypeID: entityTypeID, entityID: entityID})
	}
}
