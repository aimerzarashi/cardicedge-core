package eventdriven

import (
	"context"
	"errors"
	"fmt"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
)

// event_subscribers.kind の値
type Kind string

const (
	KindProjection Kind = "projection"
	KindPolicy     Kind = "policy"
)

// 購読者。id は自動で振らず、コードで決める（DB ごと・起動の順番で変わりうるため。種別と同じ）
type Subscriber struct {
	ID   int16
	Kind Kind
	Name string
}

// 種類は RegisterProjection・RegisterPolicy が決める（宣言と食い違わせないため）
func NewSubscriber(id int16, name string) Subscriber {
	return Subscriber{ID: id, Name: name}
}

// 処理の単位の鍵。購読者がイベントの payload から取り出す。イベントは読み手を知らない（README の「読む側」）
type Unit string

func NewUnit(value string) Unit {
	return Unit(value)
}

func (u Unit) String() string {
	return string(u)
}

// 購読するイベントの種別と、そのイベントから単位の鍵を取り出す関数の組
type Subscription struct {
	eventType domain.EventName
	unit      func(domain.Event) (Unit, error)
}

// 種別名は型から引く（EventType() は値を見ないので、nil のポインタで呼べる）。名前を書き写すと、型と名前が食い違いうるため
func On[E domain.Event](unit func(E) Unit) Subscription {
	var zero E
	eventType := zero.EventType()
	return Subscription{
		eventType: eventType,
		unit: func(event domain.Event) (Unit, error) {
			typed, ok := event.(E)
			if !ok {
				return "", fmt.Errorf("eventdriven: event %T is not %s", event, eventType)
			}
			return unit(typed), nil
		},
	}
}

// 投影。Apply は read model の今の行にイベントを 1 つ当てる。ctx には取引が載り、受け箱の行を消すのと同じ取引で確定する（1 回だけ反映される）。
// position はイベントの位置（domain_events.id）。画面の revision はコマンドが Load で読む位置と同じ値にするため、read model が書けるように渡す
type Projection struct {
	Subscriber    Subscriber
	Subscriptions []Subscription
	Apply         func(ctx context.Context, position int64, event domain.Event) error
}

// ポリシー。Handle の ctx には DB が載るが取引は無く、コマンドが自分で rdb.Transact する。
// 成功してから受け箱の行を消すので少なくとも 1 回で、2 回目が来ても害が無いことはコマンドの側で守る
type Policy struct {
	Subscriber    Subscriber
	Subscriptions []Subscription
	Handle        func(ctx context.Context, event domain.Event) error
}

// Hub が持つ購読者。投影かポリシーのどちらか一方の関数だけを持つ
type registered struct {
	subscriber Subscriber
	units      map[domain.EventName]func(domain.Event) (Unit, error)
	// 購読するイベントの種別の id（Sync が event_subscriptions に合わせる）
	eventTypeIDs []domaindef.EventTypeID
	apply        func(ctx context.Context, position int64, event domain.Event) error
	handle       func(ctx context.Context, event domain.Event) error
}

// hasFunction は Apply・Handle が nil でないか（型の違う関数を any で受けると、nil の関数でも nil にならないため bool で受ける）
func newRegistered(registry *domaindef.Registry, subscriber Subscriber, subscriptions []Subscription, hasFunction bool) (*registered, error) {
	var errs []error
	if subscriber.ID < 1 {
		errs = append(errs, fmt.Errorf("id must be at least 1: %d", subscriber.ID))
	}
	if subscriber.Name == "" {
		errs = append(errs, errors.New("name is required"))
	}
	if !hasFunction {
		errs = append(errs, errors.New("function is required"))
	}
	if len(subscriptions) == 0 {
		errs = append(errs, errors.New("subscriptions is required"))
	}
	units := make(map[domain.EventName]func(domain.Event) (Unit, error), len(subscriptions))
	eventTypeIDs := make([]domaindef.EventTypeID, 0, len(subscriptions))
	for _, subscription := range subscriptions {
		if _, ok := units[subscription.eventType]; ok {
			errs = append(errs, fmt.Errorf("duplicate subscription: %s", subscription.eventType))
			continue
		}
		eventTypeID, err := registry.EventTypeID(subscription.eventType)
		if err != nil {
			errs = append(errs, err)
			continue
		}
		units[subscription.eventType] = subscription.unit
		eventTypeIDs = append(eventTypeIDs, eventTypeID)
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("eventdriven: %s %q: %w", subscriber.Kind, subscriber.Name, err)
	}
	return &registered{subscriber: subscriber, units: units, eventTypeIDs: eventTypeIDs}, nil
}

// 購読していない種別のイベントは来ない（受け箱に入るのは購読した種別だけ）ので、来たらエラーにする
func (r *registered) unitOf(event domain.Event) (Unit, error) {
	unit, ok := r.units[event.EventType()]
	if !ok {
		return "", fmt.Errorf("eventdriven: %s %q does not subscribe %s", r.subscriber.Kind, r.subscriber.Name, event.EventType())
	}
	return unit(event)
}
