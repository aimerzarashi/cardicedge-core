# internal/eventdriven

domain_events に保存されたイベントを受け取り、購読者に渡す仕組み。購読者は 2 種類ある。投影（Projection）は read model を作る。ポリシー（Policy）はイベントを受けてコマンドを動かす。

購読者はイベントの種別で購読し、処理の単位（単位の鍵）はイベントの payload から自分で決める（タグは書く側の判断の境界で、読む側には使わない。考え方は internal/eventstore/README.md の「読む側」）。イベントストアが保存と同じ取引で、その種別を購読する購読者ごとに受け箱（event_subscriber_inbox）へ行を入れ、Poller が間隔ごとに受け箱を読んで拾う（LISTEN/NOTIFY は使わない。DB を PostgreSQL に縛らないためと、commit のときの通知のキューのロックを無くすため）。

受け取る道（受け箱・Poller・単位ごとの順番・ロック）は投影とポリシーで共有し、1 件の処理と失敗の扱いを分ける。

## 全体

```mermaid
flowchart LR
  subgraph DB[PostgreSQL]
    events[(domain_events)]
    subscriptions[(event_subscriptions<br/>購読者 × イベントの種別)]
    inbox[(event_subscriber_inbox<br/>受け箱)]
    subs[(event_subscribers)]
    failures[(event_subscriber_failures<br/>ポリシーの失敗の記録)]
    rm[(read model<br/>cards など)]
  end

  subgraph eventdriven
    Poller
    Hub
    Workers
    Projection
    Policy
  end

  Store[eventstore.Store<br/>Save・LoadByIDs]

  Store -- "保存と同じ取引" --> events
  Store -- "保存と同じ取引" --> inbox
  subscriptions -. どの購読者に入れるか .-> inbox
  Poller -- "起動時・短い間隔・長い間隔で読む" --> inbox
  Poller -- "増えた行のイベントを読む" --> Store
  Poller -- "(購読者, 単位) ごとに積む" --> Workers
  Hub -- 起動時に合わせる --> subs
  Hub -- 起動時に合わせる --> subscriptions
  Workers -- "受け箱の行を消すのと同じ取引で 1 件ずつ" --> Projection
  Projection -- "今の行にイベントを当てる" --> rm
  Workers -- "イベントを 1 件ずつ" --> Policy
  Policy -- "コマンド（自分の取引）" --> DB
  Workers -- "成功したら受け箱の行を消す" --> inbox
  Workers -- "ポリシーの失敗・成功" --> failures
```

## 1 つのイベントが read model に届くまで

```mermaid
sequenceDiagram
  participant C as コマンド（application 層）
  participant DB as PostgreSQL
  participant PL as Poller
  participant W as Worker
  participant P as Projection.Apply

  C->>DB: domain_events に INSERT
  C->>DB: 購読者ごとに event_subscriber_inbox に INSERT（同じ取引）
  C->>DB: commit
  PL->>DB: 短い間隔（PollInterval）で受け箱を読む
  PL->>DB: 増えた行のイベントを読み（LoadByIDs）、購読者が単位を出す
  PL->>W: 増えた行のある単位の、受け箱の行すべてを (購読者, 単位) ごとに積む
  loop 単位のイベントを id の順に
    W->>DB: 受け箱の行を消す
    alt 消せた
      W->>P: イベントを 1 つ当てる（同じ取引）
      P->>DB: read model の今の行を書き換える
      W->>DB: commit
    else 消せる行が無い（ほかの台・前の回が当て終えた）
      Note over W: 当てずに次へ
    end
  end

  alt 当てる前に止まった・失敗した
    Note over DB: 受け箱の行が残る
    PL->>DB: 起動時と長い間隔（FullPollInterval）で読む
    PL->>W: 残っている行すべて（前に読んだときと比べない）
  end
```

- 単位の中は id の順に 1 件ずつ当て、失敗したら（panic を含む）その単位の後のイベントは当てない。Poller は増えた行だけでなく単位の行をすべて積むので、次に積まれたときは失敗したイベントからやり直す（前のイベントを飛ばして後のイベントを当てないため）
- 処理中に同じ単位がまた積まれたら、終わった後にもう 1 回渡す
- 受け箱には処理していない行しか無いので、Poller が読む量は遅れの件数に比例する（イベントの総数によらない）。読んだ行の単位とイベントはメモリに持ち、毎回今回読んだ行で置き換える（増えた行のイベントだけを読む）
- 新しいイベントが処理されるまで、最大で短い間隔の分だけ遅れる（core の環境変数 `EVENT_POLL_INTERVAL_MS`）。どの台で保存したイベントも同じ
- 新しいイベントを domain_events の id や時刻の読み位置で追わないのは、id・時刻が commit の順に並ばず読み飛ばすため（受け箱は、行が残っている限り拾える）
- 投影は、集約の全イベントを読み直して作り直す形をやめ、今の行にイベントを 1 つずつ当てる（DCB のイベントは 1 つの集約の持ち物ではなく、読み直す範囲を決められないため。internal/eventstore/README.md の「採らなかった案」）

### 単位の中の順

単位の中は id の順に当てる。id の順と確定の順がずれるのは、id を取ってから確定するまでの間に、別の取引が後の id で先に確定したときだけ。2 つの取引が同じタグを書くなら、後の方はタグの版の一意の制約で前の方の確定を待つ（または衝突で失敗する）ので、ずれない。

そのため、単位の鍵は、その単位のイベントを書く取引どうしが同じタグを書く値にする（例: オペレーターの ID。登録の取引は `OperatorLifecycleTag` と `OperatorEmailTag` を、紐づけの取引は `OperatorEmailTag` と `OperatorAccountTag` を書くので、`OperatorEmailTag` の版で順に並ぶ）。同じタグを書かない 2 つの取引が、同じ単位のイベントを同時に書くと、後の id のイベントを先に当てうる。

## ログ

投影もポリシーも、イベントを処理するたびに INFO のログ `eventdriven: event processed` を 1 イベント 1 行で出す（Hub の `logProcessed` の 1 か所）。

| 項目 | 内容 |
|---|---|
| `subscriber_kind`・`subscriber_name` | 購読者の種類（projection・policy）と名前 |
| `event_id`・`event_type` | イベント。保存のログ（`eventstore: event saved`）と同じ名前の項目 |
| `unit` | 購読者が payload から出した単位の鍵 |
| `result` | success・failure。失敗の理由は ERROR・WARN のログに任せ、ここには重ねない |
| `duration_ms` | そのイベントの処理にかかった時間 |
| `lag_ms` | イベントの発生時刻から処理が終わるまで |

- 投影で、受け箱の行がもう無く当てなかったイベントには出さない
- `trace_id`・`span_id`: イベントを保存したときのトレース（`domain_events.traceparent`。`StoredEvent.SpanContext`）をログの ctx に載せる（Loki で元の `trace_id` 1 つで引けるように）。トレースが無いイベント（初期データ等）には付かない
- 追い方: 保存のログと処理のログを `event_id` でつなぐ。テストが待ちきれなかっただけかは、`lag_ms` で判断する
- 停止のために ctx が取り消されたときは出さない
- 処理のスパン（元のトレースがあるイベントだけ。`Options.TracerProvider`、nil ならグローバル。種類は consumer。属性はログと同じ名前）: 投影は `projection <名前>`、ポリシーは `policy <名前>` を、イベントごとに保存したときのトレースの子として始める（どちらもイベントを 1 つずつ処理するので、親を 1 つに決められる）。ポリシーの Handle の ctx（と失敗の記録）はこのスパンの中なので、ポリシーが保存するイベントの traceparent はこのスパンを指す。投影のスパンは確定の後で終える。失敗（panic を含む）はスパンの誤りに残す

## 表

```mermaid
erDiagram
  event_subscribers ||--o{ event_subscriptions : ""
  domain_event_types ||--o{ event_subscriptions : ""
  event_subscribers ||--o{ event_subscriber_inbox : ""
  domain_events ||--o{ event_subscriber_inbox : ""
  event_subscribers ||--o{ event_subscriber_failures : ""

  event_subscribers {
    smallint id PK
    text kind "projection・policy"
    text name
  }
  event_subscriptions {
    smallint subscriber_id PK
    smallint event_type_id PK
  }
  event_subscriber_inbox {
    smallint subscriber_id PK
    bigint event_id PK
  }
  event_subscriber_failures {
    smallint subscriber_id PK
    text unit PK
    int failure_count "続けて失敗した回数"
    timestamptz last_failed_at "最後に失敗した時刻"
  }
```

| 表 | 表すこと | 書く人 |
|---|---|---|
| event_subscribers | 購読者の id と名前 | 起動時の `Hub.Sync` |
| event_subscriptions | 購読者が受け取るイベントの種別 | 起動時の `Hub.Sync` |
| event_subscriber_inbox | 購読者 × イベントの、まだ処理していないもの。処理するまでのあいだだけ行がある | イベントストアの保存が入れ、ワーカーが消す |
| event_subscriber_failures | ポリシー × 単位ごとの、続けて失敗した回数と最後に失敗した時刻。失敗しているあいだだけ行がある（回数が上限に達した行がデッドレター） | ワーカー（外すのは人） |

- DDL は migrations/0002_eventdriven.sql。人が調べるためのビュー（`event_subscriptions_view`・`event_subscriber_inbox_view`・`event_subscriber_failures_view`）もここ
- チェックポイント（どこまで処理したか）の表は持たない。処理したことは、受け箱の行が無いことで表す
- read model の表（`cards` など）は、ほかの表と外部キーでつながない

## 部品

| 部品 | ファイル | 責務 |
|---|---|---|
| 宣言 | subscriber.go | 購読者（id・種類・名前）、単位の鍵 `Unit`、購読（`On[E]`。イベントの型から種別名を引き、単位を出す関数と組にする）、`Projection`・`Policy` |
| Hub | hub.go | 投影・ポリシーの登録と確かめ。Poller が積んだ (購読者, 単位) を、決まった本数のワーカーで処理する。ログ・スパン。起動・停止 |
| Sync | sync.go | 起動時に、登録した投影・ポリシーに DB の購読者・購読を合わせる |
| Poller | poller.go | 受け箱を読み、イベントを読んで単位を出し、Hub に積む。短い間隔（`Options.PollInterval`）では増えた行のある単位だけ、起動時と長い間隔（`Options.FullPollInterval`）ではすべて |
| scheduler | scheduler.go | 処理を待つ (購読者, 単位) の列。単位ごとにイベントをまとめ（同じイベントは 1 つに）、id の順に渡す。同じ単位を 2 本のワーカーが同時に処理しない。Poller が 1 回に読んだ分は、1 回でまとめて積む（1 件ずつ積むと、ワーカーが単位の後のイベントだけを先に取り、前のイベントより先に当てうるため。core#219 の結合テストで、登録のイベントより先にメールアドレスの登録のイベントを当てて失敗した） |
| 投影の 1 件 | projection.go | 受け箱の行を消すのと同じ取引でイベントを当てる |
| ポリシーの 1 件 | policy.go | イベントを渡し、成功したら受け箱の行を消す。失敗の記録・間隔・上限 |
| 単位のロック | lock.go | 複数台の core で、1 つの (購読者, 単位) を 1 台だけが処理するためのアドバイザリーロック（取れなければ飛ばす。Hub ごとに 1 本の接続に持つ） |
| LoadByIDs | internal/eventstore/loader.go | 受け箱の行が指すイベントを、id の順に読む |

## 複数台で動かす

core を複数台で動かすと、どの台の Poller も同じ受け箱を読んで積む。処理の単位（購読者 × 単位の鍵）ごとに、PostgreSQL のアドバイザリーロックで 1 台だけが処理し、別の単位は別の台で並べて処理する。

- 単位を処理する前に `pg_try_advisory_lock` で取る。取れたら処理し、終わったら（成功でも、失敗して止まっても）`pg_advisory_unlock` で外す
- 取れなければ、ほかの台が処理中なので飛ばす（失敗に数えない）。行は受け箱に残り、ロックを持つ台が処理するか、Poller が拾い直す
- ロックは Hub ごとに 1 本の専用の接続に持つ。台が落ちる・接続が切れると PostgreSQL がロックを外すので、ほかの台が続きから処理する。外せなかったときは、その接続を捨ててロックをまとめて外す
- ロックが外れた間（接続が切れた直後など）は、2 台が同じ単位を処理しうる。そのときも投影は受け箱の行を消せた取引だけが当てるので、1 つのイベントは 1 回だけ当たる。ポリシーはコマンドの一意な key・状態で、結果を 1 回に保つ（ポリシーのコマンドは、同時に 2 回呼ばれても DB の結果が 1 回になるように作る）
- ロックの番号は、購読者の id を上位、単位の鍵のハッシュを下位 48 ビットに置く（起動時の種別の同期のロックと重ならない）。違う単位が同じ番号になっても、片方が飛ばされて後で拾われるだけで、結果は変わらない

受け箱に取った台と期限の列を持たせる案は、落ちた台のための期限の延長と、デッドロックを避ける決まりが要るため採らなかった。

## 投影を足す手順

1. read model の表を作るマイグレーションを足す（表の作りだけ。購読者・購読の行は入れない）
2. `eventdriven.Projection` を作る。`Subscriber` に id（自動で振らない）と名前、`Subscriptions` に購読するイベントを `eventdriven.On` で並べ（イベントの型と、そのイベントから単位の鍵を出す関数。単位の決め方は「単位の中の順」）、`Apply` に read model の今の行へイベントを 1 つ当てる関数（イベントの位置も受け取る）を書く
3. 組み立てで `Hub.RegisterProjection` に渡す

`Apply` の ctx には取引が載る。受け箱の行を消すのと同じ取引で確定するので、1 つのイベントは 1 回だけ当たる。

`Apply` はイベントと一緒に、その位置（`domain_events.id`）を受け取る。画面が変える操作に渡す revision は、画面が見た時点（read model の行に最後に当てたイベントの位置）で、コマンドは自分が読む境界のうち対象のイベントの位置が、それより後かを比べる（eventstore の README の「版と衝突」）。read model の revision は、行に当てたどのイベント（名前の名簿のイベントも）でもこの位置にする（core#223）。位置だけを渡し、タグの版つきの保存済みのイベントの型を渡さないのは、投影が使うのは位置だけで、read model の層に eventstore の型を持ち込まないため。

起動時に `Hub.Sync` が、登録した投影・ポリシーを正として DB を合わせる。

- `event_subscribers` に無い購読者は足す。同じ id で名前が違う・登録していない購読者の行がある、はエラーにして起動を止める（行は消さない）
- `event_subscriptions` は `Subscriptions` に合わせて足し・消す。投影が足した購読には、すでにあるその種別のイベントを受け箱に入れる（後から足した read model・購読にも過去の分が入る）。消した購読の受け箱の行も消す
- Hub には、そのサービスの購読者だけを登録する（studio 用・game 用の DB それぞれに、そのサービスの購読者だけができる）

## ポリシーを足す手順

1. `eventdriven.Policy` を作る（`Subscriber`・`Subscriptions` は投影と同じ。`Handle` にイベントを受けてコマンドを動かす関数）
2. 組み立てで `Hub.RegisterPolicy` に渡す

`Handle` の ctx には DB が載るが、取引は無い。コマンドが自分で `rdb.Transact` する。

- ふだんは 1 つのイベントを 1 回だけ渡す。ワーカーは単位のロックを持った後、渡されたイベントのうち受け箱の行がまだあるものだけを渡す（Poller が積むのは読んだ時点の行で、処理中の行・ほかの台が済ませた行も混ざるため。投影は行を消せた取引だけが当てて防ぐが、`Handle` は取引に入れられないので、ロックの中で読み直して防ぐ。core#219 で、1 台でも済んだイベントを渡し直し、単位の中の順も崩れていたのをテストで見つけて直した）
- それでも 2 回目は起こりうる（`Handle` が成功してから行を消すまでに落ちた・ロックが外れた間に 2 台が処理した）。2 回目が来ても害が無いことはコマンドの側で守る

購読を足しても、受け箱に過去のイベントは入れない（今から先のイベントだけを処理する。過去の分を流すと、済んだ方針をもう一度動かすため）。

## ポリシーの流れ

```mermaid
sequenceDiagram
  participant W as Worker
  participant DB as PostgreSQL
  participant PL as Policy.Handle

  W->>DB: 単位の失敗の記録を読む
  alt 回数が上限以上（デッドレター）、または最後の失敗から間隔が過ぎていない
    Note over W: 何もしない（受け箱の行は残り、Poller が後で拾う）
  else
    loop 単位のイベントを id の順に
      W->>PL: イベント 1 つ
      PL->>DB: コマンド（自分の取引）
      alt 成功
        W->>DB: 受け箱の行を消す
      else 失敗（panic を含む）
        W->>DB: 失敗の回数を 1 増やし、最後に失敗した時刻を今にする
        Note over W: ここで止める（後のイベントは処理しない）
      end
    end
    W->>DB: 全部成功したら、失敗の記録を消す
  end
```

- 失敗の記録は `Options.RetryInterval` が過ぎるまでやり直さず、回数が `Options.MaxFailures` に達したらデッドレターにして止める。上限に達する前の失敗は WARN、達したときに 1 度だけ ERROR のログを出す（待てば直る失敗がありうるため）
- 投影の失敗は記録を持たない。ERROR のログを出し、受け箱の行が残るので、次にその単位が積まれたとき（新しいイベントか長い間隔）にやり直す
- 購読をやめたポリシーの失敗の記録は、すべて消す（記録は単位ごとで種別を持たず、やめた種別の分だけを選べない。残すと、やめた種別で上限に達した単位が、残った種別のイベントでもデッドレターのまま止まるため）

デッドレターは、原因を直してから、失敗の記録の行を消すと外れる。

```sql
-- 対象を確かめる
SELECT * FROM event_subscriber_failures_view;

-- 外す。次に Poller が読んだとき（長い間隔）に、受け箱に残ったイベントから進む
DELETE FROM event_subscriber_failures WHERE subscriber_id = $1 AND unit = $2;
```

## 作り直す手順

投影の手順（ポリシーには作り直しが無い）。投影は今の行にイベントを当てるので、read model の行を消してから、購読する種別のイベントを受け箱に入れ直す。

```sql
BEGIN;
DELETE FROM <read model の表>;
INSERT INTO event_subscriber_inbox (subscriber_id, event_id)
SELECT $1, e.id
FROM domain_events e
JOIN event_subscriptions s ON s.subscriber_id = $1 AND s.event_type_id = e.event_type_id
WHERE NOT EXISTS (SELECT 1 FROM event_subscriber_inbox i WHERE i.subscriber_id = $1 AND i.event_id = e.id);
COMMIT;
```

`$1` は作り直す投影の購読者の id（`event_subscribers` で確かめる）。次に Poller が読んだときに作り直される。新しい形の投影を並べて動かして切り替える（Blue-Green）仕組みは無い（使う場面が出てから考える）。
