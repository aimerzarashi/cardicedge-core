package domain

import (
	"context"
	"encoding/json/v2"
	"time"
)

// イベントの種別名（domain_event_types の名前）。各モジュールだけが生成関数で宣言する
type EventName string

func NewEventName(name string) EventName {
	return EventName(name)
}

func (n EventName) String() string {
	return string(n)
}

// domain_events の列から作るため、payload には含めない。
// タグをここにだけ書くのは、各イベントが埋め込むだけで（埋め込みにタグを付けずに）payload から外れるため
type EventMeta struct {
	OccurredAt time.Time `json:"-"`
}

func (m EventMeta) GetMeta() EventMeta {
	return m
}

type Event interface {
	GetMeta() EventMeta
	// タグはイベントの型が中身から決める。同じ種類のイベントは、いつも同じ付き方になる。
	// そのタグで Load して判断するコマンドが使うイベントに付け、書くときに衝突を確かめる
	WriteTags() []Tag
	// 種別名を型名からリフレクションで取り出さず宣言させるのは、型の名前を変えただけで domain_event_types と食い違うのを防ぐため
	EventType() EventName
	SchemaVersion() int
}

// 版はイベントではなく保存 × タグのものなので、Decide は付けない。EventStore.Save が読んだ版から振る
func NewEventMeta(now time.Time) EventMeta {
	return EventMeta{OccurredAt: now}
}

// 保存した payload からイベントを作る。schemaVersion は保存したときの版で、古い版の payload を読み替えるために渡す
type EventDecoder func(meta EventMeta, schemaVersion int, payload []byte) (Event, error)

// payload の名前はイベントの Go の項目名そのもの（タグを書かない）。map の並びを毎回そろえるのは、
// 同じイベントが同じ payload になり、golden と比べられるようにするため（v2 は既定で並べない）
func MarshalPayload(event Event) ([]byte, error) {
	return json.Marshal(event, json.Deterministic(true))
}

// 知らない名前をエラーにするのは、項目名を変えたときに、保存済みの値が黙ってゼロの値で読まれないようにするため
// （v2 は大文字・小文字を区別し、既定では知らない名前を無視する）
func UnmarshalPayload(payload []byte, event Event) error {
	return json.Unmarshal(payload, event, json.RejectUnknownMembers(true))
}

// 記録したイベント 1 つ。表の関係（イベント・そのタグ・タグでの版）をそのまま持ち、最後の版や位置は使う側が当てながら取る
type RecordedEvent struct {
	// domain_events.id。同じタグの中では id の順と commit の順が一致する（画面の revision に使う）
	Position int64
	Event    Event
	Tags     []RecordedTag
}

// イベントに付けたタグと、そのタグでの版（そのタグが付いたイベントの通し番号）
type RecordedTag struct {
	Tag     Tag
	Version int64
}

type EventStore interface {
	// 渡したタグを持つイベントを id の順に読む
	Load(ctx context.Context, tags ...Tag) ([]RecordedEvent, error)
	// 1 つの取引で入れ、書いたイベントを読んだときと同じ形で返す。condition.Write は判定に使ったイベントを Load で読んだときの書くタグごとの最後の版で、
	// 書くイベントのタグの版はそこから 1 つずつ振る（保存の時点の最新から振ると、読んだ後にほかが書いていても空いた版に入り、古い状態での判定が通るため）。
	// タグが condition.Write に無ければ ErrUnreadTag、同じタグの同じ版がもうあれば ErrConflict。
	// condition.Read のタグは書かず、読んだ版より後の版があれば ErrConflict
	Save(ctx context.Context, condition SaveCondition, events []Event) ([]RecordedEvent, error)
	// その種類のタグが一度でも書かれたか。値を決めずに種類だけで読み、衝突の確かめの外にあるので、
	// 起動時の 1 回だけの判断（初期オペレーター）に限って使う
	HasTagType(ctx context.Context, tagType TagType) (bool, error)
}

// イベントが、渡した種類のタグを持つか。複数のタグを 1 回で Load したときに、
// リソースの Evolve が自分の判断に使うイベントだけを選ぶために使う
func HasTagOfType(event Event, tagType TagType) bool {
	for _, tag := range event.WriteTags() {
		if tag.Type == tagType {
			return true
		}
	}
	return false
}

// 読んだイベントが、渡したタグ（種類と値）を持つか。境界は複数のタグを 1 回で読むので、Evolve が対象のイベントを値で選ぶために使う
// （種類で選ぶと、同じ種類のタグで読んだほかの対象のイベントも当ててしまう）
func (r RecordedEvent) HasTag(tag Tag) bool {
	for _, recorded := range r.Tags {
		if recorded.Tag == tag {
			return true
		}
	}
	return false
}
