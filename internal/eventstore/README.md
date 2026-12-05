# internal/eventstore

> Dynamic Consistency Boundary（DCB）を入れる基本方針（core#218 で決めた）。マイルストーン「core に Dynamic Consistency Boundary（DCB）を導入する」の Step の順に作り直す。前の実装は core#220 で消した（消す前のリリース v0.21.0 のタグで読める）。前の実装の説明は README.backup.md（Step 1 で実装を作り直したら消す）。議論中の点は、表の「状態」に書いた Step で決める。

## 決まったこと（2026-12-04・2026-12-05 オーナーと決めた）

DCB の考え方

1. DCB の中心は「判定ごとに読む範囲を決め、読んだ後に先を越されていないかを確かめる」こと。集約は DCB そのものではない
2. `domain_events` に entity の ID も版も持たせない（持たせるとイベントが 1 つの集約の持ち物になり、DCB でなくなる）。どの境界のイベントかはタグで表し、イベントはタグ経由で読む

衝突（楽観ロック）

3. 衝突の条件は、副作用の対象（書くタグ）だけ。参照しただけのものは条件に入れない（下の「境界の決め方」）
4. 版はタグの側に持つ（`domain_event_tags.version`、`UNIQUE (タグ, 版)`）。今の `aggregate_version` を、集約からタグに移したもの。普通の INSERT をして、一意の制約の違反（SQLSTATE 23505）を衝突として扱う
5. 行ロック（UPDATE・FOR UPDATE・FOR SHARE によるもの）、全体の位置（追記を 1 本に並べる番号）、SERIALIZABLE は使わない。`ON CONFLICT`・`MERGE`・トリガー（plpgsql）も使わない

タグ

6. タグは「種類（`domain_tag_types`）＋値」。値の組み立て方はドメインが種類ごとに決め、ストアは中身を見ない
7. タグはイベントの型が中身から決める（`Tags()`）。同じ種類のイベントは、いつも同じ付き方になる
8. タグの粒度は境界付けそのもの。要件ごとに決める（下の「境界の決め方」）

書く流れ

9. `store.Load(ctx, tags...)` → Evolve（状態が、読んだタグの版を持つ）→ `Decide(状態, コマンド, now)`（イベントにタグと版を付ける）→ `store.Save(ctx, events)`
10. `Decide` はリソースごとに 1 つ。application 層がリソースごとの `Decide` を呼び、出てきたイベントをまとめて 1 回の `Save` に渡す（1 つの取引になる）
11. 判定の材料は、すべて Load → Evolve の状態にする。application 層で判定の材料を作らない
12. 新しく作るものは、今と同じく初期状態（`InitialState`）から判定する。初期状態は、自分のタグの版 0 を持つ
13. 読んだタグと書くタグの対応は `Decide` が守る（書くタグの版は、状態が持つ版からしか付けられない）
14. やることの表は、イベントストアが追記と同じ取引で入れる。やることの表と進み具合は、タグごとの版で持つ（今の集約の版と同じ意味）

モジュールとリソース

15. `internal/domain/{xxx}` は、集約ではなくモジュール（Evans の modules。関わりの深いリソースをまとめた単位）にする。リソースは、タグ・版・`Decide` を持つ単位で、今の集約と、一意性・上限の表の代わりになる名簿などが仲間。1 つのモジュールに複数のリソースが入る（例: デッキのモジュールに、デッキ自身と、プレイヤーのデッキの名簿）
16. モジュールの中の名前とファイルには、リソースの名前を必ず含める（`deck.DecideDeck`・`deck.RosterDeckRegisteredEvent`、`deck_decide.go`・`roster_decide.go`）。モジュールと同じ名前のリソースにも付ける（リソースが増えても並びが崩れないように。名前の重なりを避ける Go の慣習より、どのリソースのものかが名前で分かるほうを採る）

## 表（ER 図）

```mermaid
erDiagram
  domain_entity_types ||--o{ domain_entities : "種別"
  domain_event_types ||--o{ domain_events : "種別"
  domain_tag_types ||--o{ domain_tags : "種類"
  domain_events ||--|{ domain_event_tags : "付けたタグ"
  domain_tags ||--o{ domain_event_tags : "タグ"
  event_subscribers ||--|{ event_subscriptions : "購読"
  domain_tag_types ||--o{ event_subscriptions : "単位にするタグの種類"
  domain_event_types ||--o{ event_subscriptions : "受け取るイベントの種別"
  event_subscribers ||--o{ event_subscriber_pending : "やること"
  event_subscribers ||--o{ event_subscriber_checkpoints : "進み具合"
  event_subscribers ||--o{ event_subscriber_failures : "失敗の記録"
  domain_tags ||--o{ event_subscriber_pending : "単位のタグ"
  domain_tags ||--o{ event_subscriber_checkpoints : "単位のタグ"
  domain_tags ||--o{ event_subscriber_failures : "単位のタグ"

  domain_entity_types {
    smallint id PK
    text name UK
  }
  domain_entities {
    bigint id PK "内部 ID。種類をまたいで重ならない通番"
    smallint entity_type_id FK
    uuid public_id UK
    timestamptz created_at
  }
  domain_event_types {
    smallint id PK
    text name UK "過去形の事実名"
  }
  domain_tag_types {
    smallint id PK
    text name UK "例: deck / deck_roster / board_name"
  }
  domain_tags {
    bigint id PK
    smallint tag_type_id FK
    text value "ドメインが組み立てる。(tag_type_id, value) で一意"
  }
  domain_events {
    bigint id PK "採番の順。順番の判定には使わない"
    smallint event_type_id FK
    int event_type_version
    jsonb payload
    timestamptz occurred_at "アプリが入れる発生時刻"
    text traceparent "無ければ NULL"
  }
  domain_event_tags {
    bigint event_id PK, FK
    bigint tag_id PK, FK
    bigint version "そのタグの中で何番目か。(tag_id, version) で一意"
  }
  event_subscribers {
    smallint id PK
    text kind "projection / policy"
    text name
  }
  event_subscriptions {
    smallint subscriber_id PK, FK
    smallint tag_type_id PK, FK "単位にするタグの種類"
    smallint event_type_id PK, FK "受け取るイベントの種別"
  }
  event_subscriber_pending {
    smallint subscriber_id PK, FK
    bigint tag_id PK, FK
    bigint version "入った、購読するイベントのうち最新の版"
  }
  event_subscriber_checkpoints {
    smallint subscriber_id PK, FK
    bigint tag_id PK, FK
    bigint last_version "最後に処理した版"
    timestamptz updated_at
  }
  event_subscriber_failures {
    smallint subscriber_id PK, FK
    bigint tag_id PK, FK
    int failure_count
    timestamptz last_failed_at
  }
```

### DDL（案）

マイグレーションにはまだしない。方針が決まったら、後続の Issue でマイグレーションの並びを作り直し（リリース前のため。migrations/BASELINE）、このファイルを migrations に置き換える。

[schema.sql](schema.sql)

- タグの持ち方は議論中（点 J）。schema.sql は仮に、タグの辞書の表 `domain_tags` を置き、ほかの表は `tag_id` で指す形で書いた
- `domain_event_tags` の主キーは `(event_id, tag_id)`（1 つのイベントに同じタグは 1 つ）。`UNIQUE (tag_id, version)` が、タグの中の版を 1 つずつに保つ。版は 1 から隙間なく増える（`Decide` が状態の版＋1 から付けるため）
- 1 つのイベントが複数のタグを持つと、版はタグごとに違う（例: デッキのタグでは 8 番目、名簿のタグでは 3 番目）。版はイベントではなく「イベントとタグの組」のもの
- `domain_entities` は、ID の発行と公開 ID の引き直しのために残す。タグとは別のもの（タグの値に内部 ID を入れることはあるが、外部キーではつながない）
- 図に無い今の表: 一意性・参照・上限の表（domain_unique_keys・domain_references・domain_quotas と種別の表）。置き換えたものから消す。どこまで置き換えるかは議論中の点 H
- 購読者の表は今の形を元に、単位を「購読者 × 集約」から「購読者 × タグ」に替えた。版の意味は今と同じ

## 書く流れ

### リソースごとの Decide と application 層

`Decide` は、今と同じく「判定して、そのまま保存できるイベントを作る」もの。リソース（デッキ、プレイヤーのデッキの名簿 等）ごとに 1 つ置き、自分のリソースのタグだけを付けたイベントを作る。複数のリソースにまたがる操作は、application 層がそれぞれの `Decide` を呼び、出てきたイベントをまとめて 1 回の `Save` に渡す。今の「application 層が一意の枠・上限の確保と集約の保存を 1 つの取引で組み合わせる」と同じ形で、確保の表の代わりに、名簿などのリソースのイベントになる。

例はデッキの作成と名前の変更（名前・型は仮）。デッキの名前の一意性と数の上限は、デッキのモジュールの中の、プレイヤーのデッキの名簿（`Roster`）というリソースの決まりにする。

共通の型（`domain.Tag`・`domain.Versions`・`domain.NewEventMeta`）は internal/domain に、リソースの型と Decide は internal/domain の下のモジュールのパッケージに、組み合わせは application 層のコマンドに置く（今の置き場所と同じ）。

[internal/domain](../domain)（共通の型。今の event.go の `EventMeta` 等と同じ場所）

```go
package domain

// タグは種類と値の組。値の組み立て方は、モジュールが種類ごとの関数に閉じる
type Tag struct {
	Type  TagType
	Value string
}

// 読んだタグごとの版。イベントが無いタグは 0
type Versions map[Tag]int64

// 渡したタグに版 0 を持たせる。新しく作るものの初期状態が使う
func NewVersions(tags ...Tag) Versions

// 書くタグに、読んだ版＋1 から版を付ける。読んでいないタグ（versions に無いタグ）があれば誤り
// 同じ判定で同じタグのイベントを複数作るとき（＋1、＋2…）の数え方は、この関数の形と合わせて実装で決める
func NewEventMeta(tags []Tag, now time.Time, versions Versions) (EventMeta, error)
```

[internal/domain/deck](../domain/deck)（デッキのモジュール。リソースはデッキ自身 `Deck` と、プレイヤーのデッキの名簿 `Roster` の 2 つ。議論中の点 N）

```go
package deck

// deck_event.go
func (e *DeckCreatedEvent) Tags() []domain.Tag {
	return []domain.Tag{DeckTag(e.ID)}
}

// deck_state.go
type UncreatedDeck struct {
	Versions domain.Versions
}

type Deck struct {
	ID       ID
	Player   player.ID
	Versions domain.Versions
}

// 新しいデッキは、自分のタグの版 0 から始まる
func DeckInitialState(deckID ID) DeckState {
	return UncreatedDeck{Versions: domain.NewVersions(DeckTag(deckID))}
}

// deck_evolve.go。初期状態にイベントを順に当て、読んだ版を持たせる
func EvolveDeck(initial DeckState, loaded domain.Loaded) DeckState

// deck_decide.go
func DecideDeck(state DeckState, cmd DeckCommand, now time.Time) ([]DeckEvent, error) {
	switch c := cmd.(type) {
	case *DeckCreateCommand:
		s, ok := state.(UncreatedDeck)
		if !ok {
			return nil, ErrDeckAlreadyCreated
		}
		ev := &DeckCreatedEvent{…}
		meta, err := domain.NewEventMeta(ev.Tags(), now, s.Versions) // デッキのタグの版 1
		…
	case *DeckRenameCommand:
		…
	}
}

// roster_event.go
func (e *RosterDeckRegisteredEvent) Tags() []domain.Tag {
	return []domain.Tag{RosterTag(e.Player)}
}

// roster_state.go。名簿は空。名簿のタグの版 0
func RosterInitialState(playerID player.ID) RosterState

// roster_evolve.go
func EvolveRoster(initial RosterState, loaded domain.Loaded) RosterState

// roster_decide.go
func DecideRoster(state RosterState, cmd RosterCommand, now time.Time) ([]RosterEvent, error) {
	switch c := cmd.(type) {
	case *RosterRegisterCommand: // 名前の重なりと上限を見て、登録のイベントを作る
	case *RosterRenameCommand: // 自分以外が使っていないかを見て、名前の変更のイベントを作る
	}
}
```

[internal/service/game/application/command](../service/game/application/command)（今の deck.go の `DeckHandler`。`Create` は今の形を書き換えたもの。名前の変更は今は無い操作で、例として足した）

```go
package command

// デッキを作る
func (c *DeckHandler) Create(ctx context.Context, …) error {
	return retryOnConflict(func() error {
		rosterLoaded, err := c.store.Load(ctx, deck.RosterTag(playerID))
		if err != nil {
			return err
		}
		r := deck.EvolveRoster(deck.RosterInitialState(playerID), rosterLoaded)

		deckID, err := c.identifier.Issue(ctx)
		if err != nil {
			return err
		}
		rosterEvents, err := deck.DecideRoster(r, &deck.RosterRegisterCommand{Deck: deckID, Name: name, Limit: limit}, c.now())
		if err != nil {
			return err
		}
		// 新しいデッキは Load せず、初期状態から（今と同じ）
		deckEvents, err := deck.DecideDeck(deck.DeckInitialState(deckID), &deck.DeckCreateCommand{ID: deckID, …}, c.now())
		if err != nil {
			return err
		}
		return c.store.Save(ctx, append(deckEvents, rosterEvents...))
	})
}

// 名前を変える（今は無い操作）
func (c *DeckHandler) Rename(ctx context.Context, …) error {
	return retryOnConflict(func() error {
		deckLoaded, err := c.store.Load(ctx, deck.DeckTag(deckID))
		if err != nil {
			return err
		}
		d := deck.EvolveDeck(deck.DeckInitialState(deckID), deckLoaded)

		rosterLoaded, err := c.store.Load(ctx, deck.RosterTag(playerID))
		if err != nil {
			return err
		}
		r := deck.EvolveRoster(deck.RosterInitialState(playerID), rosterLoaded)

		deckEvents, err := deck.DecideDeck(d, &deck.DeckRenameCommand{…}, c.now())
		if err != nil {
			return err
		}
		rosterEvents, err := deck.DecideRoster(r, &deck.RosterRenameCommand{Deck: deckID, Name: newName}, c.now())
		if err != nil {
			return err
		}
		return c.store.Save(ctx, append(deckEvents, rosterEvents...))
	})
}
```

[internal/eventstore](.)（ストア。ドメインの interface を実装する）

```go
package eventstore

// タグの付いたイベントを読み、タグごとの版（イベントが無ければ 0）と一緒に返す
func (s *Store) Load(ctx context.Context, tags ...domain.Tag) (domain.Loaded, error)

// 1 つの取引で、イベント・タグ（初めてのタグは辞書に足す）・版・やることの表を入れる。
// 一意の制約の違反は、衝突（domain.ErrConflict）として返す
func (s *Store) Save(ctx context.Context, events []domain.Event) error
```

### 部品ごとの役目

| 部品 | パッケージ | 役目 |
|---|---|---|
| `Store.Load(ctx, tags...)` | eventstore | タグの付いたイベントを読み、タグごとの版（そのタグの最大の版。イベントが無ければ 0）と一緒に返す |
| `Evolve(初期状態, 読んだもの)` | モジュール（リソースごとに `EvolveDeck`・`EvolveRoster` 等） | 初期状態にイベントを順に当て、読んだ版を状態に持たせる。イベントが無ければ初期状態の版 0 のまま |
| `InitialState(id)` | モジュール（`DeckInitialState` 等） | 自分のタグの版 0 を持つ。新しく作るものは、Load せずにこれから判定する（ID は識別子の発行で取るので、まだ誰も書いていない） |
| `Decide(状態, コマンド, now)` | モジュール（`DecideDeck` 等）。版を付けるのは domain の `NewEventMeta` | 自分のリソースの決まりで判定し、イベントを作る。書くタグの版は、状態の版＋1 から順に付ける（同じ判定で同じタグのイベントが続けば＋1、＋2…）。状態に版の無いタグには付けられない |
| 組み合わせ | service/game/application/command 等 | リソースごとに Load・Evolve・Decide を呼び、イベントをまとめて Save に渡す。衝突したら、読むところからやり直す |
| `Store.Save(ctx, events)` | eventstore | 1 つの取引で、イベント・タグ（初めてのタグは辞書に足す）・版・やることの表を入れる。一意の制約の違反は、衝突（`ErrConflict`）として返す |

ドメインの側で変わること:

- `EventMeta` の `AggregateVersion` は、タグごとの版に替わる。付ける手順は、今と同じく `Decide` の中（状態の版＋1）
- `EntityID` は、自分のタグとして `Tags()` に並べる
- 状態は、自分の ID と版の代わりに、読んだタグの版（`domain.Versions`）を持つ
- `OccurredAt` は今のまま、`Decide` に渡した `now` を入れる

## 版と衝突

### 書く側

1. Load が、タグごとの最大の版を返す（`UNIQUE (tag_id, version)` の索引の端を引く）
2. `Decide` が、書くタグに「読んだ版＋1」を付ける
3. Save が、イベントを 1 つずつ `domain_events` に入れ、続けてタグの行を普通の INSERT で入れる
4. ほかの追記が先に同じタグの同じ版を入れていたら、一意の制約の違反（23505）になる。取引ごと戻して衝突を返し、application 層が読むところからやり直す

同じタグに同時に入れようとする取引は、一意の索引で、先の取引の確定まで待たされる（DB の普通の挙動。明示のロックは取らない）。初めてのタグを同時に辞書へ入れたときも、同じく一意の制約の違反になり、衝突として扱う。

例: 同じプレイヤーが同時に 2 つのデッキを作る。どちらも名簿の版 4 を読み、版 5 の登録のイベントを作る。後から入れたほうが `UNIQUE (tag_id, version)` に当たって衝突し、やり直す。やり直しでは版 5 を読むので、名前の重なりと上限を、先に作ったデッキを含めて判定し直す。

### 守る分担

| 守ること | どこで |
|---|---|
| 同じタグの同じ版は 1 つ | DB の `UNIQUE (tag_id, version)` |
| 版は 1 以上 | DB の `CHECK (version >= 1)` |
| 版は読んだ版＋1 から隙間なく | `Decide`（版を付ける手伝いの関数を 1 つ置き、状態の版からしか付けられないようにする） |
| 書くタグを読んでいる | `Decide`。状態に版の無いタグには版を付けられない |
| リソースごとの Decide を呼び忘れない | application 層（今の一意の枠の確保と同じ）。テストで押さえる |

### 読む側（投影・ポリシー）

同じタグの中では、版の順と commit の順が一致する。次の版は、前の版が commit された後に読んだ版＋1 でしか入らないため。読む側は、タグごとに「版の順に、最後に処理した版より後」を読めば取りこぼさない（今の「集約の版の順に、last_version より後」と同じ）。タグをまたいだ順は使わない。

| 今 | DCB |
|---|---|
| 購読は「購読者 × 集約の種別」 | 「購読者 × 単位にするタグの種類 × 受け取るイベントの種別」（`event_subscriptions`）。例: 投影 `decks` は、デッキのタグの付いた、デッキのイベントの種別だけを受け取る |
| やることの表は「購読者 × 集約」と、入ったイベントの最新の版。トリガーが入れる | 「購読者 × タグ」と、入った購読するイベントの最新の版（`event_subscriber_pending`）。イベントストアが追記と同じ取引で入れる |
| 進み具合は `last_version` | `last_version`（タグごと）。今より大きいときだけ書く |
| 失敗の記録・複数台のアドバイザリーロックは「購読者 × 集約」 | 「購読者 × タグ」 |

- 購読をイベントの種別で絞るので、ほかの境界のイベントに同じタグが付いても届かない
- 1 つのイベントに複数のタグがあれば、購読する種類のタグごとの単位に届く
- 版は隙間なく増えるので、読んだ並びに抜けがあれば（版が 1 つ飛ぶ）、コードの誤りとして処理を止められる

## 境界の決め方

- **衝突の条件は、副作用の対象だけ。** 別々のプレイヤーが、それぞれのデッキに同じカードを入れる操作は、カードを参照しただけで、副作用の対象（それぞれのデッキ）は重ならない。そもそも競合させるべきではない。同じデッキへの操作どうしは競合させる
- **参照しているものが同時に変わったら失敗させたい要件**（例: 使用不可にした瞬間のカードをデッキに入れるのを止める）があれば、参照ではなく副作用として表す。今のマスタは公開したら変わらず、参照で実際に止めた例は無いので、今は無い見込み
- **タグの粒度は、範囲が小さく同時に使われにくいなら範囲で 1 つ、範囲が大きいなら値ごと。**
  - デッキの名前（プレイヤーごとに一意）と、デッキの数の上限（プレイヤーごと）は、プレイヤーのデッキの名簿のタグ 1 つにまとめる。同じプレイヤーが別々の名前を同時に付けても衝突するが、まず起きず、数の上限で読む量も小さい
  - マスタの名前（全体で一意）は、名前ごとのタグにする（範囲で 1 つにすると、すべてのオペレーターの名前の操作が衝突し、すべての名前を読むことになる）。値の組み立て方（正規化、区切りのあいまいさを避ける）は、今の `deck.NameKey` 等と同じくドメインの関数に閉じる

## 測ったこと（2026-12-04。手元の WSL、postgres:18.6）

| 測ったこと | 結果 |
|---|---|
| 追記の量（全員 NPC の対戦 20 本を同時に、ベンチ） | 対戦中は対戦 1 本あたり約 1.5 取引/秒、1 取引で約 5 件。準備（20 人の登録・配布）で最大 152 取引/秒 |
| 追記の量（開発で手で遊んだ分） | 1 秒の最大で取引 10・イベント 17 |
| 集約 1 つ（約 20 件）を読む | タグ経由 0.45 ms、`domain_events` に entity の ID を持つ形なら 0.15 ms |
| 対戦（約 1,500 件。開発の対戦は平均 882・最大 1,342 件）を読む | タグ経由で温まった状態 6.7 ms、初めて読むとき 210 ms（1 件ずつイベントを引くため） |

タグ経由の読みは、`EXISTS`（タグごとの条件を中に書く）で書く。INNER JOIN だと、複数のタグで読むときに同じイベントが重なる。PostgreSQL は `EXISTS` をタグの索引から引く計画にし、タグが 1 つなら INNER JOIN と同じ速さだった。

## 退けた案

| 案 | 退けた理由 |
|---|---|
| 全体の位置を 1 本に並べ、「読んだ位置より後に、条件に合うイベントが無い」で判定する（dcb.events の仕様どおり） | 位置の順と commit の順を一致させるには、追記を全体で直列にする必要がある。並列に弱い |
| 種別 × タグ、またはタグごとの版の行を UPDATE してロックする | UPDATE をロックの代わりに使う（2026-12-04 オーナー） |
| FOR UPDATE・FOR SHARE でタグの行をロックする | 明示のロックを使う（2026-12-04 オーナー） |
| SERIALIZABLE に任せる | DB ごとに動きが違い、関係ない失敗も出る。衝突の条件を書くタグだけにしたので要らない |
| タグごとの鎖（`previous_event_id`。直前のイベントの id につなぐ） | 版で足りる。版なら Decide が付けられ、ストアが同じ取引の中で直前の id を数える処理が要らず、購読の側も今の版と同じ意味で持てる |
| 読んだタグも衝突の条件に入れる（読むだけのタグを書かせる、または目印のタグに分ける） | 参照しただけの操作どうしが競合する。衝突の条件は副作用の対象だけ、で不要になった |
| 1 つの判定に部品（名簿の確かめ等）を組み合わせ、1 つの Decide で全部を判定する | 名簿の確かめが「判定だけ」になり、名簿がイベントを作らない。リソースごとに Decide を置き、application 層で組み合わせる |
| `domain_events` に entity の ID を持たせて読みを速くする | イベントが 1 つの集約の持ち物になり、DCB でなくなる |
| 読んだ版を、引数（read token）や session の中に持たせて Save に渡す | Save は ctx とイベントだけを受け取る。版は状態が持ち、Decide がイベントに付ける（今の `AggregateVersion` と同じ流れ） |

## 議論中の点

| # | 論点 | 状態 |
|---|---|---|
| A | entity でないものの決まり（名前の一意性・全体で 1 つ） | 決まり 6・8 で、値のタグ（名前ごと・範囲ごと）で表す方向。全体で 1 つのもの（公開中のスターターセットは 1 つ 等）を、どのタグで表すかは要件ごとに決める |
| B | 画面の revision | 未定。案は「その境界の自分のタグの版」。今の集約の版と同じ意味になる。Step 1（core#219）で決める |
| C | どのイベントにどのタグを付けるか | 決まり 3・7・8 で方針は決まった。要件ごとの具体のタグは、置き換えるときに決める |
| D | 衝突のときのやり直し | 未定。上の例は `retryOnConflict` で読み直す形。画面の操作は、やり直しても Load の直後の revision の確かめで「先に変えられた」を返すので、後の変更が黙って勝つことはない見込み。ポリシーは今の失敗の記録と流し直しに乗せる。Step 1（core#219）で決める |
| E | 表が大きくなったとき | 今は分けない |
| F | イベントの形の進化・投影の作り直し | 1.0 まではリリース前として、版を上げず今の形と golden を書き直す |
| G | DB への依存の度合い | 決まり 4・5 で決着。普通の INSERT と一意の制約の違反だけを使う |
| H | どこまで DCB に置き換えるか | 未定。デッキの名前と数の上限は、名簿のリソースで置き換えられる見込み。参照・状態の確かめは、決まり 3 で多くが要らなくなる見込み。要件ごとに、その要件の Step で決める |
| I | 読むだけのタグ | 決まり 3 で閉じた |
| J | タグの持ち方 | 未定。ア: タグの辞書の表（`domain_tags`。schema.sql は仮にこれ）。イ: `domain_event_tags` に種類と値を直に持つ（辞書が要らず、初めてのタグの INSERT も無い。代わりに、購読の表の鍵が種類と値の 2 列になる）。Step 1（core#219）で決める |
| K | リソースの名前 | 未定。名簿（`Roster`）は仮の名前。置き場所は決まり 15・16（デッキのモジュールの中の、デッキとは別のリソース）で決まった。Step 8 で決める |
| L | 操作する人が持ち主かの確かめ | 未定。名前の変更で、デッキの状態に持ち主を持たせて Decide で見るか、操作した人（context のプレイヤー）で名簿を引くか。Step 8 で決める |
| M | 件数の多いタグを初めて読むときの遅さ | 困ったら考える（判定の状態のスナップショット等） |
| N | モジュールへの組み替え | 呼び名（モジュール）とファイルの分け方（`<リソース>_<種類>.go`）は決まった（決まり 15・16）。③ の進め方は、外から見た約束を残して中を作り直すと決めた（2026-12-05 オーナー。順はマイルストーンの説明の Step）。未定は ①・② の 2 つ。① は各 Step の着手のとき、② は Step 1（core#219）で決める。① 今の集約をどのモジュールにまとめるか（例: `creature`・`item`・`spell` をカードに、`npcavatar`・`npcdeck`・`npcmindset` を NPC に）。internal/domain/README.md の段も描き直す。② 種別の名前（catalog.go）。イベント・タグの種類の名前にリソースを含め、名前の型（`domain.EntityType`・`EventName` 等）と、その一覧の置き場所をタグの考え方に合わせて見直す。③ 進め方。既存のコードを組み替えるか、作り直すか |
