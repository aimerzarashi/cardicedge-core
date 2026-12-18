# internal/eventstore

Dynamic Consistency Boundary（DCB）のイベントストア。イベントは 1 つの集約の持ち物ではなく、判断の境界をタグで表す。コマンドは判断に要るタグで読み（`Load`）、読んだ版を添えて書く（`Save`）。書くイベントのタグに、読んだ後でほかが書いていれば衝突にする。

方針は core#218 で決め、マイルストーン「core に Dynamic Consistency Boundary（DCB）を導入する」の Step の順に作り直している（Step 1 の core#219 でオペレーターを、Step 2 の core#221 でゲーム全体のルールと studio_rules を載せた）。前の実装（集約ごとの版）は core#220 で消した。読むときは .reference/core-main（v0.21.0）を見る。

## 考え方

- DCB の中心は「判定ごとに読む範囲を決め、読んだ後に先を越されていないかを確かめる」こと。集約は DCB そのものではない
- `domain_events` に entity の ID も版も持たせない（持たせるとイベントが 1 つの集約の持ち物になり、DCB でなくなる）。どの境界のイベントかはタグで表し、イベントはタグで読む
- タグは「種類＋値」で、判断の境界だけを表す。コマンドが Load で読んで判断に使い、付いたイベントを書くときに衝突を確かめる。投影・ポリシーには使わない（dcb.events の [Tags](https://dcb.events/topics/tags/) も、タグの目的を一貫性に限る）
- どのタグを付けるかは、イベントの型が中身から決める（`Event.WriteTags()`。dcb.events も「Tags must be derivable from the event payload」）
- 衝突の条件は、書くイベントのタグだけ。参照しただけのもの（Load したが、そのタグを付けたイベントを書かない）は条件に入れない
- 行ロック（UPDATE・FOR UPDATE・FOR SHARE）、全体の位置（追記を 1 本に並べる番号）、SERIALIZABLE は使わない。タグの行は足すだけで、衝突は一意の制約の違反で知る（2026-12-04・2026-12-07 オーナー）
- 要件をそれぞれの DB で実現できればよく、SQL の書き方は DB ごとに違ってよい。PostgreSQL にしか無い仕組みに要件を頼らない。今使っている一意の制約の違反・`ON CONFLICT DO NOTHING`・アドバイザリーロック・`BIGSERIAL`・`JSONB` は、主な DB に同じ働きのものがある（MySQL なら 1062・`INSERT IGNORE`・`GET_LOCK`・`AUTO_INCREMENT`・`JSON`）。違反の見分け方は `rdb.IsUniqueViolation` の 1 か所で読む（2026-12-07 オーナー）

## 表

```mermaid
erDiagram
  domain_entity_types ||--o{ domain_entities : "種別"
  domain_event_types ||--o{ domain_events : "種別"
  domain_events ||--|{ domain_event_tags : "付けたタグ"
  domain_tag_types ||--o{ domain_event_tags : "種類"
  event_subscribers ||--|{ event_subscriptions : "購読"
  domain_event_types ||--o{ event_subscriptions : "受け取るイベントの種別"
  event_subscribers ||--o{ event_subscriber_inbox : "受け箱"
  domain_events ||--o{ event_subscriber_inbox : "届けるイベント"
  event_subscribers ||--o{ event_subscriber_failures : "失敗の記録"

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
    text name UK "例: OperatorLifecycleTag"
  }
  domain_events {
    bigint id PK "採番の順。同じタグの中では commit の順と一致する"
    smallint event_type_id FK
    int event_type_version
    jsonb payload
    timestamptz occurred_at "アプリが入れる発生時刻"
    text traceparent "無ければ NULL"
  }
  domain_event_tags {
    bigint event_id PK, FK
    smallint tag_type_id PK, FK
    text value PK "ドメインが組み立てる"
    bigint version "そのタグのイベントの通し番号。(tag_type_id, value, version) で一意"
  }
  event_subscribers {
    smallint id PK
    text kind "projection / policy"
    text name
  }
  event_subscriptions {
    smallint subscriber_id PK, FK
    smallint event_type_id PK, FK "受け取るイベントの種別"
  }
  event_subscriber_inbox {
    smallint subscriber_id PK, FK
    bigint event_id PK, FK
  }
  event_subscriber_failures {
    smallint subscriber_id PK, FK
    text unit PK "購読者が payload から取り出した単位の鍵"
    int failure_count
    timestamptz last_failed_at
  }
```

DDL と、人が調べるための view（`domain_events_view` 等。タグを `種類:値` で添える）は [migrations/0001_eventstore.sql](../../migrations/0001_eventstore.sql)、購読者の表は [migrations/0002_eventdriven.sql](../../migrations/0002_eventdriven.sql)（使い方は [internal/eventdriven](../eventdriven/README.md)）。

- `domain_event_tags` は、Load（どのイベントにどのタグが何番目として付いたか）と衝突の確かめ（同じタグの同じ版は 1 つ）の両方に使う。追記だけ
- `domain_event_tags` の主キーは `(event_id, tag_type_id, value)`（1 つのイベントに同じタグは 1 つ）。一意の制約 `(tag_type_id, value, version)` の索引を、タグで読む索引にも使う
- タグの辞書の表は置かず、イベントに付けたタグの行に種類と値を直に持つ
- 版の表を別に置かない（判断のタグだけを付けるので、どのタグの行も版を持つ。core#222 で `domain_tag_versions` をまとめた）
- `domain_entities` は、ID の発行と公開 ID の引き直しのために持つ（internal/identifier）。タグとは別のもの（タグの値に内部 ID を入れることはあるが、外部キーではつながない）
- 種別（entity・タグ・イベント）の id と名前は、コードの一覧（internal/domaindef/catalog.go）から起動時に入れ、モジュールの宣言（`domain.ModuleTypes`）と照合する

## タグ

- 種類の名前は「リソースの名前 ＋ `Tag`」（`OperatorLifecycleTag`・`OperatorEmailTag`・`OperatorAccountTag`）で、モジュールが `domain.NewTagType` で宣言する。イベントの名前（「リソースの名前 ＋ 起きたこと ＋ `Event`」）とそろえる。タグを作る関数は、パッケージの名前がリソースを表すので頭を付けない（`operator.LifecycleTag`。DB・ログの種類の名前は全体で一意にするため頭を付けたまま。core#229）。値の中身（ID・アドレス等）は名前に入れない（何で 1 つを指すかはリソースで決まり、値の作り方は関数が持つため。2026-12-08 オーナー）。種類の id と名前は変えない（変えたいときは新しい種類を足す）
- 値の組み立て方はモジュールが種類ごとの関数に閉じ（`operator.LifecycleTag`・`EmailTag`・`AccountTag`）、ストアは中身を見ない
- 中身を索引とログに残したくない値（メールアドレス・JWT の (iss, sub)）は `domain.NewHashedTagValue` でハッシュにする（今は SHA-256。値の頭に方式の名前 `sha256:` を付ける。方式はこの関数だけで決める。2026-12-07 オーナー）。payload は中身をそのまま持つ
- 複数の値をつなぐときは、区切りのあいまいさを避ける（`OperatorAccountTag` は iss の文字数を頭に付ける）

## 書く流れ

```
コマンド（RevisionTags・ReferenceTags・Evolve・Decide）→ store.Load(ctx, 読むタグ...) → revision の比べ → Evolve（状態は版を持たない）
→ Decide（イベントを作る。版は付けない）→ store.Save(ctx, 読んだイベントと出すイベントから作った保存の条件, events)
```

2026-12-18 に、境界（`domain.Boundary`）と Decide の関数を分ける形から、コマンドがタグ・Evolve・Decide を持つ形に変えた（core#229。考え方は [domain の README](../domain/README.md) の「DCB の制御」）。card・grantdeck・operator・gamerule・studiorule・board・npcdeck・npcmindset が新しい形で、ほかのパッケージは移している途中（境界と `ExecuteBoundarySince`・`ExecuteBoundary`・`ExecuteBoundaryOnce`。core#228 の形）。

- コマンドと State・Evolve・Decide は 1 対 1 対 1。コマンド（`domain.Command[S]`）は、ドメインのパッケージの `dcb_<コマンド>.go` に、State と並べて置く（ファイルの分け方は [domain の README](../domain/README.md) の「パッケージの中のファイル」）（`card.PublishCommand`・`grantdeck.SetCardCountsCommand` 等）
- コマンドは、読むタグを 2 つに分けて持つ: revision のタグ（自分の entity のタグ。画面の revision と比べる）と参照のタグ（ほかの entity のイベントも載るタグ。比べない）。流れは 2 つを合わせて 1 回で読む。書くタグはコマンドに言わせず、イベントの型が `WriteTags()` で決める
- 書くタグは読んだタグの中だけ。保存の条件 `domain.SaveCondition{Write, Read}` は、流れが読んだイベントと出すイベントから作る（`domain.NewSaveCondition`）。書く版は、読むタグを版 0 にし、読んだイベントが持つすべてのタグの最後の版で上書きする（名前の変更の古い名前のように、読む前に値が分からないタグも書く版に入る）。読む版は、読むタグのうち書かないものの最後の版
- State は判断の材料だけを持ち、版・位置を持たない
- 判定の材料は、すべて Load → Evolve の状態にする。application 層で判定の材料を作らない
- 1 回で読んだイベントのうち、どれを当てるかは Evolve がタグの値で選ぶ（複数のタグを読むと、ほかの値のイベントも並ぶため）
- Load も Save も、イベントごとに位置（`domain_events.id`）と付いたタグの版を添えた `[]domain.RecordedEvent` を返す
- Load は取引の外で読み、取引は一緒に確定させたいもの（ID の発行と Save）だけにする（取引の中で読んでも READ COMMITTED では読んだ行をロックせず、守りは変わらない。外で読めば、同じタグに書くほかの取引を待たせるのが、版の行を入れてから確定するまでだけになる。2026-12-07 オーナー）。登録は ID の発行と同じ取引で読むが、読んでから確定するまでの間は短い
- 流れは domain の直下（command.go。コマンドの型 `domain.Command` の隣）に置き、studio と game のコマンドが共通に使う（サービスごとに縦に切る決まり（core#34）の例外。流れはコマンドの型と対で、サービスごとに違う扱いが無いため。2026-12-14 オーナー）。画面の revision と比べる `ExecuteSince` と、比べない 1 回分の `ExecuteOnce` に分ける（比べない操作に、比べる値の代わりに決め打ちの数を渡す形にしないため。名前は「画面が見た時点から」かどうかで分ける）

例は配布デッキの登録（[command/grant_deck.go](../service/studio/application/command/grant_deck.go) の `Register`）。読むタグは発行した ID のタグと名前のタグで、ID を発行するまで決まらないので、取引の中でコマンドを組み立てる。

```go
registered, err := domain.RetryOnConflict(ctx, func() (ChangedGrantDeck, error) {
	return rdb.Transact(ctx, func(ctx context.Context) (ChangedGrantDeck, error) {
		grantDeckID, publicID, err := c.identifier.Issue(ctx)
		// 読む → Evolve → Decide → 読んだイベントから作った条件で保存
		command := grantdeck.RegisterCommand{GrantDeckID: grantDeckID, PublicID: publicID, Name: name, RegisteredByOperatorID: operatorID}
		saved, err := domain.ExecuteOnce(ctx, c.store, command, c.now())
		...
	})
})
```

衝突のやり直しは取引の外で囲む（一意の制約の違反で中断した取引を使い続けないため）。やり直すたびに ID を発行し直し、衝突した取引の ID は取り消しで残らない。

### 部品ごとの役目

| 部品 | 置き場所 | 役目 |
|---|---|---|
| `Store.Load(ctx, tags...)` | eventstore | タグの付いたイベントを id の順に読み、イベントごとに位置と、付いたすべてのタグ（読んでいないタグも）の版を添えて返す（`[]domain.RecordedEvent`） |
| `<コマンド>Command` | モジュール（`dcb_<コマンド>.go`） | `domain.Command` を満たす。`RevisionTags`・`ReferenceTags` で読むタグを答え、`Evolve` で読んだイベントのうち自分の値のタグを持つものを順に当てて判断の材料を状態に持たせ（版は持たない）、`Decide` で自分のリソースの決まりで判定してイベントを作る（版は付けない） |
| イベントの型 | モジュール | `WriteTags()` で付けるタグを決める |
| 流れ | domain（command.go） | コマンドの読むタグで読み、revision のタグで画面と比べ、Evolve・Decide を呼び、`NewSaveCondition` で作った条件で Save する（`ExecuteSince`・`ExecuteOnce`） |
| `Store.Save(ctx, condition, events)` | eventstore | 書くイベントのタグがすべて書く版にあるかを確かめ、1 つの取引で、イベント・受け箱・版つきのタグの行を入れ、読む版が進んでいないかを確かめる。Load と同じ形で保存したイベントを返す |
| `Store.HasTagType(ctx, 種類)` | eventstore | その種類のタグの行が 1 つでもあるか。起動時の 1 回だけの判断に限る（下の「境界の決め方」） |
| `Store.LoadByIDs(ctx, ids)` | eventstore（loader.go） | 受け箱の行が指すイベントを id の順に読む。読む側（eventdriven）が使い、保存したときのトレース（`SpanContext`）を添える |

### ログとトレース

- 保存したイベントは、取引が確定した後に INFO のログ `eventstore: event saved`（`event_id`・`event_type`・`tags`（`種類:値`）・`occurred_at`）を 1 イベント 1 行で出す（`rdb.AfterCommit`。取り消された保存は残さない）
- 保存したときの ctx のスパンを `domain_events.traceparent`（W3C の traceparent）に残し、`LoadByIDs` が `StoredEvent.SpanContext` で返す。payload には入れない

## 版と衝突

版はタグの行に、追記だけで持つ。版は「そのタグを付けたイベントの通し番号」で、イベント × タグに 1 つ（同じ保存で同じタグのイベントが 2 つあれば、続けて 2 つ進む）。

1. Load が、読むタグの行から event_id を、その event_id のイベントを、そのイベントのすべてのタグの行を読む（3 段。下の「測ったこと」）。流れが、読んだイベントのタグから書く版・読む版を作る（`domain.NewSaveCondition`。移している途中のパッケージは境界。イベントが無いタグは版 0）
2. Save が、書くイベントのタグがすべて書く版にあるかを確かめる。無ければ `domain.ErrUnreadTag`（コードの誤り。読む版にだけあるタグも同じ）
3. Save が、イベントごと・タグごとに「読んだ最後の版＋1」から順に版を振る
4. 1 つの取引で、イベント・受け箱を入れてから、版つきのタグの行を普通の INSERT で入れる。タグの行はタグの種類の id → 値 → 版の順に入れる（2 つの取引が同じ 2 つのタグを逆の順に入れると、互いに待ってデッドロックになるため。下の「測ったこと」）
5. ほかの保存が先に同じタグの同じ版を入れていたら、一意の制約の違反になる。取引ごと戻して `domain.ErrConflict` を返し、application 層が読むところからやり直すか、利用者に返す
6. タグの行を入れた後に、読むタグに、読んだ版より大きい版の行があれば `domain.ErrConflict` を返す（下の「読むタグ」）

同じタグに同時に入れようとする取引は、一意の索引で先の取引の確定まで待たされる（DB の普通の挙動。明示のロックは取らない）。版 v+1 を書けた保存は、版 v を確定した後に読んでおり、イベントの id はその Load の後に取るので、同じタグの中では版の順・id の順・commit の順が一致する（イベントをタグの行より先に入れても崩れない。衝突した取引の id は使われずに抜ける）。

例: 同じメールアドレスで 2 人のオペレーターを同時に登録する。どちらも `{OperatorEmailTag:<アドレス>: 0, OperatorLifecycleTag:<自分>: 0}` を渡し、`(OperatorEmailTag, <アドレス>, 1)` を入れようとする。後の取引は先の commit を待ち、一意の制約に当たって衝突する。

| 守ること | どこで |
|---|---|
| 同じタグの同じ版は 1 つ | DB の `UNIQUE (tag_type_id, value, version)` |
| 版は 1 以上 | DB の `CHECK (version >= 1)` |
| 版は読んだ最後の版＋1 から隙間なく | `Save`（渡した版から振る） |
| 書くイベントのタグを読んでいる | `Save`。渡した版に無いタグがあれば `ErrUnreadTag` |
| 1 回の保存に、別々の時点で読んだ同じタグの版を混ぜない | 流れ（`NewSaveCondition`）は 1 回の Load から条件を作る |
| 読むタグは、読んだ後に進んでいない | `Save`。進んでいれば `ErrConflict` |
| リソースごとの Decide を呼び忘れない | application 層。テストで押さえる |

衝突したときの扱いは操作ごとに決める。今あるもの:

- オペレーターの登録: ID を発行し直して読み直す（上限まで。`RetryOnConflict`）。同じアドレスの登録に先を越されたのなら、読み直せば登録済みのアドレス（`ErrOperatorEmailAlreadyRegistered`）になる。初期オペレーターの登録（起動時）は、それを登録しなかったとして成功にする（同じ設定の複数台が同時に起動しても 1 人になる）（core#228）
- 初めてのログインでの紐づけ: 紐づけの境界を読み直す（上限まで。`domain.Execute`）。境界がアカウントのタグも読むので、同じアカウントの紐づけに先を越されたのなら、読み直せば紐づけ済みが見える（core#228）
- カード・ルール・デッキ・ボード・NPC の思考パターンとアバターの登録: 読み直して判断し直す（上限まで。`domain.RetryOnConflict`）。同じ名前の登録が同時に来たのなら、読み直せば名前が使われている（`CardNameAlreadyInUseError` 等）になる。登録には画面の revision が無く、判断し直すので、後の操作が黙って勝つことはない（core#223・core#226）
- 画面の revision を受け取る変える操作（カードの公開・使用不可・性能・名前、ボードのレイアウト、NPC のアバターの割り当て等）: 読み直して判断し直す（上限まで。`domain.ExecuteSince`）。間に対象が変わっていれば、Decide の後の比べで「先に変えられた」（`RevisionConflictError`）になるので、画面が見ていない変更の上に黙って書くことはない。上限まで衝突し続けたら「先に変えられた」にする（core#223）

画面の revision は、画面が見た時点（read model の行に最後に当てたイベントの位置 `domain_events.id`）にする（core#222・core#223。2026-12-09 オーナー）。変える操作は、コマンドの revision のタグ（`RevisionTags`）の中で一番進んだ位置が、見た時点**より後**なら「先に変えられた」にする（一致は求めない）。比べるのは Decide の後で、Decide の誤り（削除済み・準備中でない等）を先に返す（削除はライフサイクルのタグを書くので、比べを先にすると、画面が持つ削除の前の revision で必ず古くなり、削除済みが画面に届かないため。2026-12-18 オーナー。core#229）。一致を求めると、画面は別の境界のイベント（名前の変更等）も当てた時点を送ってくるので、画面に映すものが増えるほど断る範囲が広がるため。投影は、コマンドが対象に関わるとみなすイベントのどれでも revision を進める（進めないイベントがあると、そのイベントの後に見た画面が、古い時点を送ってしまう）。比べる流れは汎用の関数 1 つ（`domain.ExecuteSince`）に置き、コマンドごとの読み方（タグ・Evolve）と判断（Decide）だけをドメインのパッケージに書く（`card.RenameCommand` 等。移している途中のパッケージは境界）。タグの版にしないのは、読む側（read model の行）が複数のタグのイベントからできるときに、行の revision をどのタグの版で表すかが決まらないため。位置ならイベントに 1 つで、同じタグの中では commit の順と一致するので、投影も同じ値を書ける。GraphQL では `BigInt`（10 進の文字列）で返す（`domain_events.id` は BIGINT で、Int（32 ビット）・JavaScript の number に収まらないことがあるため）

## 読むタグ

判断に読むが、書くイベントには付けないタグ（保存の条件の `SaveCondition.Read`。コマンドの形では、参照のタグ（`ReferenceTags`）と、revision のタグのうち書くイベントが付けないもの（削除が読む性能のタグ等）。移している途中のパッケージは `domain.Boundary` の読むタグ。core#228。オーナーの案 .reference/discussion/2/dcb_boundary_draft.md で、前に採らなかった案を仕様に戻した）。

- 新しいイベントに付けない。付けると、そのタグを読むほかの操作どうしが互いの版を進め、関係の無い操作が衝突するため
- 保存のとき、読んだ後にほかの保存が版を進めていれば衝突にする（`SaveCondition.Read`）。衝突したら書くタグと同じく、読み直して判断し直す
- 参照のタグは画面の revision と比べない（比べるのは revision のタグだけ。移している途中のパッケージは `Boundary.Position`）。画面が見ていない相手の変更で「先に変えられた」にしないため
- 確かめるのは、書くタグの行を入れた後。書くタグで先の取引の確定を待った後に確かめるので、読んでから確定するまでの隙間が狭まる。隙間は残る（同時に確定する取引どうしは、互いの行を見ずに通りうる）。取引の分離のレベルは READ COMMITTED のままにし、すり抜けは保存の時点で無くそうとしない。最終的に対象を選ぶとき（選べないようにする）・使う直前のコマンドを最後の確かめとして、そこで弾く（2026-12-14 オーナー）。読むタグは、その手前で狭める役目
- 読むタグに書こうとするのはコードの誤りで、`ErrUnreadTag` にする（書くタグと読むタグは重ねない）
- どの判断に使うかは、境界を決めるときに 1 つずつ決める。今使っているのは、別のリソースを新しく入れる・割り当てる操作で、相手のライフサイクルのタグを読み、新しく入れるものが公開中かを確かめる（core#228。2026-12-14 オーナー）
  - 配布デッキ・NPC のデッキの枚数の変更（`grantdeck.SetCardCountsCommand` の参照のタグ・`npcdeck.SetCardCountsCommand` の参照のタグ）: 入れるカードの `card.LifecycleTag`
  - NPC のアバターの割り当て（`npcavatar.NPCAvatarSetDecksBoundary`・`NPCAvatarSetMindsetsBoundary`）: NPC のデッキ・思考パターンのライフサイクルのタグ
  - スターターセットの割り当て（`starterset.StarterSetSetGrantDecksBoundary` 等）: 配布デッキ・ボード・NPC のアバターのライフサイクルのタグ
- どれが新しく入れるものかは読んだ後でないと分からないので、入力のものをすべて読む。すでに入っているものは使用不可でも残せるので、その状態が変わって衝突しても、読み直せば同じ判断になる（やり直しが 1 回増えるだけ）
- NPC のアバター・スターターセットの割り当ては、core#226・core#227 では衝突の条件に入れずに読んでいた（決定 G）。配布デッキと形をそろえるため、core#228 で読むタグにした。どちらの形でも、使う時点（選ぶとき・使うとき）の確かめは残す（読むタグで守れるのは保存までで、その後に相手が使用不可になることは止めないため）

## 読む側

読む側（投影・ポリシー）は、購読者 × イベントの種別で購読する（dcb.events の [Projections](https://dcb.events/topics/projections/) も「The Event Type is the main criteria for filtering Events」）。仕組みは [internal/eventdriven](../eventdriven/README.md)。

- **届け方:** Save が追記と同じ取引で、その種別を購読する購読者ごとに受け箱 `event_subscriber_inbox` へ行を入れる（購読者の一覧は手元に持たず、`event_subscriptions` から 1 つの文で入れる）。後から位置（済んだ id より後）や時刻で拾う形は、遅れて commit された小さい id を取りこぼす（下の「測ったこと」）
- **単位:** 処理の単位（read model のどの行か等）は、購読者が種別ごとに payload から取り出す鍵で決める（投影 operators なら `OperatorID`。dcb.events も read model は「can be partitioned by any suitable criteria」）。イベントは読み手を知らない。後から足す購読者も、過去のイベントを種別で引いて受け取れる（2026-12-07 オーナー）
- **投影:** 受け箱の行を消すのと同じ取引で、read model の今の行にイベントを 1 つずつ当てる（1 回だけ反映され、進み具合の表は要らない）
- **ポリシー:** イベントを 1 つずつ処理し、成功したら行を消す（少なくとも 1 回。2 回目が来ても害が無いことはコマンドの側で守る）
- **順:** 単位の中は id の順に処理する。同じタグを書く取引どうしは id の順が commit の順と一致するので、単位の鍵は、その単位のイベントを書く取引どうしが同じタグを書く値にする（eventdriven の README の「単位の中の順」）。タグを共有しないイベントどうしの順は保証しない（互いを見ずに書いたイベントなので、並びに意味は無い）
- **複数台:** 単位ごとにアドバイザリーロックで 1 台だけが処理する（下の「測ったこと」）

## 境界の決め方

- **衝突の条件は、副作用の対象だけ。** 別々のプレイヤーが、それぞれのデッキに同じカードを入れる操作は、カードを参照しただけで、副作用の対象（それぞれのデッキ）は重ならない。同じデッキへの操作どうしは競合させる
- **参照しているものが同時に変わったら失敗させたい要件**（例: 使用不可にした瞬間のカードをデッキに入れるのを止める）があれば、参照しているもののタグを読むタグにする（上の「読むタグ」。core#228 で、副作用として表す前の案から変えた。副作用にすると、そのタグを読むほかの操作どうしが互いの版を進めて衝突するため）。配布デッキに新しく入れるカードが公開中かがこれ（core#228。オーナーの決定）
- **判断に読むが、衝突の条件に入れないものがある。** 書く側で読む値が、読んだ後に変わっても今の操作を止める必要が無いなら、Load で読んで判断に使い、Save の版には入れない（そのタグを書く操作と互いに待たせない）。ボードの大きさの範囲（「デフォルト」の `studio_rules`）、デッキの決まり（「デフォルト」の `game_rules`）がこれ（core#226）。保存しない読み出しなので、境界（`domain.Boundary`）を作らず、タグで読んで Evolve だけを当てる（`GameRuleHandler.GetDefault`）。NPC のアバターの割り当ての相手も前はここに入れていたが、core#228 で読むタグにした（上の「読むタグ」）
- **タグは、そのタグで Load して判断するコマンドが、そのイベントを使うかで決める。** 判断に使わないイベントにタグを付けると、関係ない操作どうしが衝突する。読む側の都合では付けない
- **決まりの持ち主の境界で判断する。** 同じ値（オペレーターの ID）を持つイベントでも、その決まりがどの境界のものかでタグを選ぶ。オペレーターの認証（core#219）では、初めてのログインで、確認済みのメールアドレスから名簿に載ったオペレーターを引き、(iss, sub) に紐づける。「1 つの (iss, sub) は 1 人に」は (iss, sub) の名簿、「名簿のアドレスは 1 回だけ紐づけられる」（前のアカウントで紐づけ済みのアドレスに、DB の作り直し・iss の変更で別の (iss, sub) が来たら断る）はメールアドレスの名簿の決まりで、オペレーターの判断には入らない

  | イベント | タグ | 投影 operators の単位（payload） |
  |---|---|---|
  | `OperatorRegisteredEvent` | `OperatorLifecycleTag` | `OperatorID` |
  | `OperatorEmailRegisteredEvent` | `OperatorEmailTag` | `OperatorID` |
  | `OperatorAccountLinkedEvent` | `OperatorEmailTag`・`OperatorAccountTag` | `OperatorID` |

  | 認証の順 | Load するタグ | いつ |
  |---|---|---|
  | ① | `OperatorAccountTag`（JWT の (iss, sub)） | 毎回。紐づいていれば終わり（紐づけのコマンドを通さない速い道） |
  | ② | 紐づけのコマンド `operator.LinkAccountCommand` の参照のタグ（`OperatorAccountTag`・`OperatorEmailTag`。どちらも書くタグ） | ① で見つからないとき。名簿に無いアドレス・前のアカウントで紐づけ済みのアドレスならオペレーターでない |
  | 書く | ② で読んだイベントから作った条件で Save | ② でまだ紐づいていないとき。衝突したら ② を読み直す（アカウントが紐づけ済みなら、Decide が `AccountAlreadyLinkedError` でそのオペレーターを返す） |

- **値を決めずに種類だけで読むのは、起動時の 1 回だけの判断に限る。** 初期オペレーターは「`OperatorLifecycleTag` が 1 つも無ければ登録する」で判断する（`HasTagType`）。衝突の確かめの外の読み出しなので、ふだんの判断には使わない。同じ設定の複数台が同時に起動しても、同じメールアドレスのタグを取り合って 1 人になる。版の行は消えないので「一度でも登録されたか」の判断で、オペレーターの削除を作るときに見直す。ゲーム全体のルール・studio_rules（core#221）も同じ形で、「`GameRuleLifecycleTag`（`StudioRuleLifecycleTag`）が 1 つも無ければ、名前「デフォルト」で登録する」。複数台は同じ名前のタグを取り合って 1 つになる

  | イベント | タグ | 投影 game_rules の単位（payload） |
  |---|---|---|
  | `GameRuleRegisteredEvent` | `GameRuleLifecycleTag`・`GameRulePlayerSpecTag`・`GameRuleMatchSpecTag` | `GameRuleID` |
  | `GameRuleNameRegisteredEvent` | `GameRuleNameTag`（`domain.NormalizeName` した名前ごと） | `GameRuleID` |
  | `GameRulePlayerSpecChangedEvent` | `GameRulePlayerSpecTag` | `GameRuleID` |
  | `GameRuleMatchSpecChangedEvent` | `GameRuleMatchSpecTag` | `GameRuleID` |

  登録は名前のタグと、発行したばかりの ID のルールのライフサイクル・spec のタグを Load し（登録のコマンドの revision のタグ。ほかのコマンドと同じく、自分のライフサイクルのタグを読む）、2 つのイベントを 1 回で Save する（studio_rules も同じ。spec は `StudioRuleBoardSpecTag` の 1 つ）。登録の入力は名前だけで、登録のイベントが既定の spec を明示して持つ。spec は互いに衝突しない単位（プレイヤー・対戦）ごとにタグと変更の操作を分け、ほかの spec の変更で revision を古くしない（2026-12-12 オーナー）
- **名簿のタグは値ごとに付け、今の値を変える・手放す操作のために、持ち主の ID のタグも付ける。** 値の無いタグ（名簿全体で 1 つ）にすると、関係の無い値の操作どうしも衝突し、名簿のすべてを読むことになる（core#223 で一度そうして、同時の登録が衝突し続けた）。値の組み立て方（正規化、区切りのあいまいさを避ける）はドメインの関数に閉じる。カードの名前（core#223）:

  | イベント | タグ |
  |---|---|
  | `CardNameRegisteredEvent` | `CardNameTag`（名前）・`CardNameOwnerTag`（カードの ID） |
  | `CardNameChangedEvent` | `CardNameTag`（前の名前）・`CardNameTag`（新しい名前）・`CardNameOwnerTag`（カードの ID） |

  | 操作 | Load するタグ | 守ること |
  |---|---|---|
  | 登録 | 名前 | 名前が重ならない。発行したばかりの ID の `CardNameOwnerTag` はイベントが無いので読まない |
  | 名前の変更 | カードの ID・新しい名前 | 1 枚に名前は 1 つ（同じカードの変更は `CardNameOwnerTag` で衝突）・名前が重ならない（新しい名前のタグで衝突） |

  - 前の名前のタグは読まずに書く。その版は、カードがその名前を得たイベント（`CardNameOwnerTag` で読んだもの）に付いた版で、カードが持っている間はほかの誰もその名前のタグを書けない（登録も変更も使われている名前を断る）ので、それが最後の版になる。ほかが書いていても、保存のときに衝突して安全な側に倒れる。前の名前のタグを書くのは、後でその名前を登録する操作が、その名前のタグだけを読んで「手放した」を知るため
  - 持ち主の ID のタグを、持ち主そのもののタグ（`CardSpecTag`・`CardLifecycleTag`）と分けるのは、性能・状態の変更と名前の変更を衝突させず、互いの revision も古くしないため
  - game のプレイヤーごとの名簿（デッキの名前等）は、値に持ち主のプレイヤーの ID を含める見込み（境界はプレイヤーの中）

## モジュールとリソース

- `internal/domain/<モジュール>` は、集約ではなくモジュール（Evans の modules。関わりの深いリソースをまとめた単位）。リソースは、タグ・版・`Decide` を持つ単位で、今までの集約と、一意性・上限の表の代わりになる名簿などが仲間。1 つのモジュールに複数のリソースが入る（`operator` には、オペレーター自身 `Operator` と、メールアドレスごとの `OperatorEmail`・外のアカウント（JWT の (iss, sub)）ごとの `OperatorAccount`）
- モジュールの中の名前とファイルには、リソースの名前を必ず含める（`operator.DecideOperatorRegister`・`OperatorEmailRegisteredEvent`、`operator_decide.go`・`email_decide.go`）。モジュールと同じ名前のリソースにも付ける（リソースが増えても並びが崩れないように。名前の重なりを避ける Go の慣習より、どのリソースのものかが名前で分かるほうを採る）。ファイルのリソースの名前には、モジュールの名前を重ねない（`email_decide.go`。`operator_email_decide.go` にすると、モジュールと同じ名前のリソースのファイルの間に入り込み、リソースごとにまとまらない）。どのリソースのものでもないモジュール共通のファイル（`module.go`・`error.go`・`tag.go`・`vo.go`）には接頭辞を付けない（2026-12-07 オーナー）。core#229 で、コマンドごとのファイルに移したパッケージは、Go の名前とファイルからパッケージのリソースの頭を外す（`grantdeck.PublishBoundary`・`dcb_publish.go`。DB とログに出る文字列の名前は頭を付けたまま。決まりは [domain の README](../domain/README.md) の「パッケージの中のファイル」。2026-12-16 オーナー）。移している途中で、ほかのパッケージはまだこの行の形
- モジュールは種別（entity・タグ・イベントと読み戻し方）を `Types()` で宣言し、`eventstore.New` と起動時の照合に渡す。イベントの種別名は全体で一意にする（名前にリソース名を含める）

## 測ったこと

### 追記と読みの量（2026-12-04。手元の WSL、postgres:18.6）

| 測ったこと | 結果 |
|---|---|
| 追記の量（全員 NPC の対戦 20 本を同時に、ベンチ） | 対戦中は対戦 1 本あたり約 1.5 取引/秒、1 取引で約 5 件。準備（20 人の登録・配布）で最大 152 取引/秒 |
| 追記の量（開発で手で遊んだ分） | 1 秒の最大で取引 10・イベント 17 |
| 集約 1 つ（約 20 件）を読む | タグ経由 0.45 ms、`domain_events` に entity の ID を持つ形なら 0.15 ms |
| 対戦（約 1,500 件。開発の対戦は平均 882・最大 1,342 件）を読む | タグ経由で温まった状態 6.7 ms、初めて読むとき 210 ms（1 件ずつイベントを引くため） |

### Load の読み方（2026-12-05。core#219。手元の WSL、postgres:18.6）

タグの辞書（`domain_tags`）と版つきの `domain_event_tags` の形で測った。その後に表の形を変えた（2026-12-07 に `domain_event_tags` に種類と値を直に持って版を `domain_tag_versions` に分け、2026-12-09 に版を `domain_event_tags` に戻した。core#222）が、読み方の段の数と使う索引は同じなので、測り直していない。今の 3 段目は、読んだイベントのすべてのタグの行を主キーで読む（イベントごとのタグの版を返すため）。

周りに 5 万件のイベントを入れ、`VACUUM ANALYZE` の後の温まった状態で、Go から `Load` を丸ごと測った（3 回。往復と読み戻しを含む）。

| 読み方 | A: 1 つの文 | B: 3 段（採った形） | C: 2 段 |
|---|---|---|---|
| タグ 1 つ・20 件 | 1.15〜1.54 ms | 1.13〜1.15 ms | 1.51〜1.66 ms |
| タグ 1 つ・1,500 件 | 20.4〜22.7 ms | 10.2〜10.9 ms | 13.7〜14.5 ms |
| タグ 2 つ・100 件 | 1.79〜1.93 ms | 2.00〜2.05 ms | 2.24〜2.85 ms |

- A: `EXISTS`（読むタグを `unnest` で結合）と、イベントごとにそのイベントのタグを集める副問い合わせ（`json_agg`）。副問い合わせがイベントの数だけ動き、1,500 件で 13,520 ページを読む
- B: タグごとの版 → `domain_event_tags` の event_id → その event_id の `domain_events` を主キーで。往復が 3 回になるが、件数が少ないときの差は 0.2 ms ほど
- C: イベントを `EXISTS`（タグの id を `ANY` で渡す）で読み、版は B と同じく別に読む。PostgreSQL は `domain_events` を全件読む計画を選び、全体の件数に比例して遅くなる

B を採った。対戦の件数で差が大きく、全体の件数が増えても、読む件数だけに比例するため。INNER JOIN でイベントとタグを結ぶ形は、複数のタグで読むときに同じイベントが重なるので採らない。

### 配達と衝突（2026-12-07。スクラッチの DB、postgres:18.6）

| 測ったこと | 結果 |
|---|---|
| AFTER INSERT のトリガー・遅延のトリガー（DEFERRABLE INITIALLY DEFERRED）で入れた時刻 | どちらも commit の前に決まる（遅延のトリガーも COMMIT の中の同じ取引で動く）。時刻の順は commit の順にならない |
| 位置（済んだ id より後）で拾う | 遅れて commit された小さい id を取りこぼした |
| 追記と同じ取引で、購読者 × イベントの受け箱に入れる | 取りこぼさない |
| 投影の進み具合を id の最大値で持つ | 遅れて commit された小さい id を取りこぼした |
| 2 台が同じ単位をロックなしで処理する | 同じイベントを重ねて処理した |
| 2 台が単位ごとのアドバイザリーロックで処理する | 1 回ずつ、順どおり |
| 2 台が受け箱の行を `FOR UPDATE SKIP LOCKED` で分け合う | 単位の中の順が崩れた（plpgsql の FOR は 10 行ずつ先に読むので、12 行で現れた） |
| 版の表（`domain_tag_versions`。core#222 で `domain_event_tags` にまとめた）の形で、同じタグの版 1 に同時に入れる（先の取引は 3 秒 commit しない） | 後の取引は約 1.9 秒待ち、先の commit の直後に一意の制約の違反になった。やり直しは版 1 を読んで版 2 を入れ、イベントの id は先の取引の 1 の次の 2 になった |
| 2 つの取引が、タグ X・Y の版の行を逆の順に入れる（同じ表の形） | デッドロックになり、片方が `deadlock detected` で戻った（一意の制約の違反ではなく、約 1 秒の deadlock_timeout の後） |
| 同じく、両方が X → Y の順に入れる | 後の取引は X で待ち、一意の制約の違反になった。デッドロックは起きない |
| 重ならないタグ（X・Y と P・Q）に同時に入れる | 待たずに両方が commit した |

## 採らなかった案

| 案 | 採らなかった理由 |
|---|---|
| 全体の位置を 1 本に並べ、「読んだ位置より後に、条件に合うイベントが無い」で判定する（dcb.events の仕様どおり） | 位置の順と commit の順を一致させるには、追記を全体で直列にする必要がある。並列に弱い |
| タグごとに今の版を 1 行で持ち、条件つきの UPDATE で進める | UPDATE をロックの代わりに使う（2026-12-04 オーナー）。版を上書きで持つ（2026-12-07 オーナー） |
| FOR UPDATE・FOR SHARE でタグの行をロックする | 明示のロックを使う（2026-12-04 オーナー） |
| SERIALIZABLE に任せる | DB ごとに動きが違い、関係ない失敗も出る。衝突の条件を書くイベントのタグだけにしたので要らない |
| タグごとの鎖（`previous_event_id`。直前のイベントの id につなぐ） | 版で足りる。ストアが同じ取引の中で直前の id を数える処理が要らない |
| 読んだタグも衝突の条件に入れる | 参照しただけの操作どうしが競合する。衝突の条件は副作用の対象だけ、で要らなくなった |
| 1 つの判定に部品（名簿の確かめ等）を組み合わせ、1 つの Decide で全部を判定する | 名簿の確かめが「判定だけ」になり、名簿がイベントを作らない。リソースごとに Decide を置き、application 層で組み合わせる |
| `domain_events` に entity の ID を持たせて読みを速くする | イベントが 1 つの集約の持ち物になり、DCB でなくなる |
| 版を `Decide` が付ける（2026-12-04 に一度決めた形） | 付けたタグがすべて版を持ち、衝突を確かめるタグと読む側のために付けるタグを分けられなかった（読む側のタグは後に無くした）。版は Decide でなく Save が振る形を残し、イベント × タグの版を Save が読んだ版から振る（2026-12-07 に保存 × タグの版を Save が振る形にし、2026-12-09 にイベント × タグに戻した。core#222） |
| タグの辞書の表（`domain_tags (id, tag_type_id, value)`）を置き、ほかの表は `tag_id` で指す | 得るのは行の短さと 1 つの数で指せることだけで、初めてのタグを先に入れて同時の一意の制約の違反をやり直す手間と、種類と値を id に引き直す手間の方が大きい（2026-12-07 オーナー） |
| 版を保存 × タグに 1 行で、別の表（`domain_tag_versions`）に持つ（2026-12-07 に決めた形） | 読む側のためのタグ（購読タグ）を付けないことにした後は、どのタグも判断のタグで版を持つので、表を分ける理由が無くなった。分けたままだと、Load がイベントごとにどの版で書かれたかを返せない（2026-12-09 オーナー。core#222） |
| 版の表が、イベントに付けたタグの行（`domain_event_tags`）を指す | タグの行はイベントごとにできるので、別のイベントの同じタグどうしが一意の制約に当たらない。読んだだけのタグ・まだイベントの無いタグの行も無い |
| 読む側に届けるためのタグ（購読タグ）を、判断のタグとは別の種類でイベントに付ける（2026-12-07 に一度決めた形） | イベントが読み手を知ることになり、後から読む側を足すと、イベントの型を変えなければならず、過去のイベントにはタグが無い。読む側は種別で購読し、単位は payload から決める（2026-12-07 オーナー） |
| 紐づけのイベントに `OperatorLifecycleTag` を付け、「1 人は 1 つの (iss, sub) にだけ」をオペレーターで判断する | 同じメールアドレスのアカウントは同時に 2 つ無い（better-auth の user.email は一意で、変更・削除も無効）。別の (iss, sub) が来るのは DB の作り直し・iss の変更の後だけで、メールアドレスの名簿で判断できる（2026-12-07 オーナー） |
| 初期オペレーターの印のイベントとタグを足す | `OperatorLifecycleTag` が 1 つも無いかで足りる（2026-12-07 オーナー） |
| 配達を、イベントの id・時刻の位置で拾う（時刻をトリガーで入れる形を含む） | id も時刻も commit の前に決まり、遅れて commit された小さい id・早い時刻を取りこぼす（実測） |
| 複数台で受け箱の行を `FOR UPDATE SKIP LOCKED` で分け合う | 単位の中の順が崩れる（実測）。明示のロックでもある |
| 投影の受け箱を単位に 1 行（変わった印と数）で持つ | 保存のたびに単位の行を足すか更新することになり、同じ単位の別々の保存が、同じ行を待つか一意の制約の違反でつながる（タグが重ならない保存どうしを衝突させない、に反する）。書き方（upsert 等）によらない（2026-12-07 オーナー） |
| 投影が単位のイベントをすべて読み直して作り直す | 購読者 × 鍵 → イベントの索引が別に要る。イベントを 1 つずつ当て、受け箱の行を同じ取引で消せば、進み具合の表も要らない（2026-12-07） |

## 議論中の点

要件ごとに、その要件を作り直す Step で決める。

| # | 論点 | 状態 |
|---|---|---|
| A | entity でないものの決まり（名前の一意性・全体で 1 つ） | 値のタグ（名前ごと・範囲ごと）で表す方向。全体で 1 つのもの（公開中のスターターセットは 1 つ 等）を、どのタグで表すかは要件ごとに決める。公開中のスターターセットは、すべてのセットの公開・使用不可に付ける全体で 1 つのタグ `StarterSetPublicationTag`（公開の枠）で表した。公開と使用不可はこのタグも書くので互いに衝突して読み直し、画面の revision と比べるのはそのセットのライフサイクルの状態だけにした（core#227） |
| B | 画面の revision | 決めた（core#222）。対象のタグの最後のイベントの位置。「版と衝突」の最後。対戦の revision の意味は対戦を作り直す Step で決める |
| D | 衝突のときのやり直し | 今あるものは「版と衝突」の最後。画面から変える操作はやり直さず「先に変えられた」を返す（カードで決めた。core#222）。ポリシーは失敗の記録と流し直しに乗せる。ポリシーを作る Step で決める |
| E | 表が大きくなったとき | 今は分けない |
| F | イベントの形の進化・投影の作り直し | 1.0 まではリリース前として、版を上げず今の形と golden を書き直す |
| H | どこまで DCB に置き換えるか | 一意性（前の `domain_unique_keys`）は値ごとのタグ、数の上限（前の `domain_quotas`）は範囲のタグで置き換えられる見込み。参照されている間は消せない（前の `domain_references`）は、参照する側のイベントに参照先のタグを付ければ、消す側の Load に参照が入り、同時の割り当てと削除も衝突する（「境界の決め方」の副作用として表す形）。オペレーターの一意性（メールアドレス・(iss, sub)）は名簿のタグで置き換えた（core#219） |
| K | リソースの名前 | 名簿（`Roster`）は仮の名前。デッキを作り直す Step で決める |
| L | 操作する人が持ち主かの確かめ | 名前の変更等で、リソースの状態に持ち主を持たせて Decide で見るか、操作した人（context のプレイヤー）で名簿を引くか。デッキを作り直す Step で決める |
| M | 件数の多いタグを初めて読むときの遅さ | 困ったら考える（判定の状態のスナップショット等） |
| N | モジュールへの組み替え | ① 今までの集約をどのモジュールにまとめるか（例: `creature`・`item`・`spell` をカードに、`npcavatar`・`npcdeck`・`npcmindset` を NPC に）は、各 Step の着手のとき。internal/domain/README.md の段も描き直す。Step 5 では、`board`・`npcmindset`・`npcavatar` を別々のモジュールにした（それぞれの種別は 1600・1700・1800 から。2026-12-12 オーナー。core#226）。Step 6 では `starterset` を 1900 からのモジュールにした（core#227）。② 種別の名前の型（`domain.EntityType`・`EventName` 等）と、その一覧（catalog.go）の置き場所をタグの考え方に合わせて見直すか |
| O | 関係のタグ・参照のタグ | まだ作らない（2026-12-11 オーナー。core#223）。関係のタグは、あるリソースが別のリソースを使う・指す関係（依存元・依存先）を表すタグで、参照のタグ（参照されている間は消せない。H）はその一つ。ライフサイクルの状態をほかの情報から独立させ、公開の条件を使うとき・選ぶときに確かめる形にしたので、今は境界をまたいで読む判断が無い。NPC のアバターの割り当て（Step 5）は、相手のライフサイクルのタグを衝突の条件の外で読むだけで足り、関係のタグは作らなかった（相手の NPC のデッキ・思考パターンは準備中のものだけ消せ、公開した後は準備中に戻らないので、割り当てたものが消えることは無い。core#226）。スターターセットの割り当て（Step 6）も同じ形で足り、関係のタグは作らなかった（core#227）。境界をまたいで読む判断が要るときに、どちらの側のイベントに付けるかと一緒に決める |
