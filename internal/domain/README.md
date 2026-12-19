# domain のパッケージと集約の関係

> コードは DCB での作り直しのため core#220 で消した（消す前のリリース v0.21.0 のタグで読める）。この README は作り直しの仕様として残し、作り直すときに書き直す。


core/internal/domain の全パッケージ（集約と語彙）の関係（core#189。2026-11-17 オーナー）。新しい集約・語彙の名前や置き場所を議論するときの土台にする。パッケージを足す・依存を変えたら、この図と表も直す（依存は `go list -f '{{.ImportPath}} {{join .Imports " "}}' ./internal/domain/...` で確かめられる）。

## 決まり

- domain の直下はフラットに保つ（階層にしない。階層にすると収拾がつかず、別の集約の下で名前が重なると import の別名が要るため）
- 依存は常に合成側（利用側）から基礎側（提供側）への一方向（非巡回 / DAG）に保ち、循環させない
- 対等なコンテキスト同士（同じ依存レベルのパッケージ同士）は互いに直接参照しない。仲介は合成側ではなく基礎側に置き、複数が使う語彙だけを基礎側（`element` 等）へ切り出す。カードとボードは `match` から見て並ぶもので、互いを読まない
- 線は 2 種類ある。**語彙を使う**（値オブジェクト・決まり・効果の定義等を使う）と、**ID で指すだけ**（ほかの集約を同じ境界の内部 ID で指す。作った人の `operator.ID`、持ち主の `player.ID` 等）。ID で指すだけの線も import になるので依存レベルを決めるが、意味の結び付きは弱い
- 集約・語彙・ドメインサービス: 集約はイベントを持ち、どちらかのサービス（studio・game）のコマンドが変える。語彙は集約を持たず、値と決まりだけ。ドメインサービスは状態とイベントを持たず、ほかの集約の状態を読んで判断するだけ（ロジックは `service.go`。2026-11-17 オーナー。core#190）

## パッケージ

表の「依存レベル」は依存の深さ（0 が他のパッケージに依存しない基礎側、数字が大きいほど複数の要素を組み合わせる合成側）を表す。

| 依存レベル | パッケージ | 種類 | サービス | 役目 |
|---|---|---|---|---|
| 0 | `element` | 語彙 | ― | カードと効果が共に使うクリーチャーの属性 1 つの型 `Creature`（カードは効果を読むので、カードに置くと循環する。集合の決まりは持たない）。土地の属性は、マスの属性（`board.LandElement`。無・複を含む 6 つ）と配置制限（`card.PlacementRestriction`。4 つ）で意味も値も違うので、ここに置かない |
| 0 | `matchaction` | 語彙 | ― | 対戦で選べる行動の種類（`Action` と `Actions()`）。思考パターンの重みの種類であり、`match` の選択肢の種類でもあるため、両方より基礎側（レベル 0）に置く |
| 0 | `operator` | 集約 | studio | オペレーター |
| 0 | `player` | 集約 | game | プレイヤー（持てる数の値 `MaxDecks`・`MaxAvatars` も持つ） |
| 0 | `master` | 語彙 | ― | マスタ（studio が公開して game に渡すもの）に共通の使用可否 `Availability` と、マスタどうしが参照するときの契約（参照先が使用可・公開済みか）`PublishReference`。置くのはこの 2 種類だけで、イベント・状態・DCB の流れ・技術的な部品は置かない（2026-12-19 オーナー。core#231） |
| 1 | `card` | 語彙 | ― | カードとは何か（識別と状態 `Ref`・`Status`、共通の性能 `Cost`・`Rarity`、カードの分類（種類と、その下のアイテムの分類）、デッキの枚数の値） |
| 1 | `npcmindset` | 集約 | studio | NPC の思考パターン（マスタ）。行動の種類ごとの重み・採点基準ごとの重み、採点基準の種類 `Criterion`（思考パターンが何を重く見るかの語彙なので、`match` より下のここに置く） |
| 1 | `effect` | 語彙 | ― | 効果の定義（効果の種類・値・制約、スペルの効果）。誰が持つかによらない |
| 1 | `avatar` | 集約 | game | プレイヤーのアバター |
| 2 | `board` | 集約 | studio | ボード（レイアウト・既定のルール） |
| 2 | `gamerule` | 集約 | studio（game は写しを読む） | ゲーム全体のルール |
| 2 | `creature`・`item`・`spell` | 集約 | studio | カードの種類ごとの集約と、その種類だけの性能・持てる効果の表 |
| 3 | `presetdeck` | 集約 | studio | プリセットデッキ |
| 3 | `studiorule` | 集約 | studio | studio でマスタを作るときの決まり |
| 3 | `npcdeck` | 集約 | studio | NPC のデッキ |
| 4 | `npcavatar` | 集約 | studio | NPC のアバター（使う NPC のデッキと思考パターンを持つ） |
| 5 | `starterset` | 集約 | studio | スターターセット（解放するプリセットデッキ・解放するボードと NPC） |
| 5 | `startergrant` | 集約 | game | スターターの配布の流れ（プロセスマネージャー） |
| 5 | `unlock` | 集約 | game | プレイヤーの解放（ボード・NPC） |
| 6 | `deck` | 集約 | game | プレイヤーのデッキ |
| 7 | `match` | 集約 | game | 対戦。効果の当て方（戦闘・通行料・侵略と移動）、選べる行動の種類の一覧（`ActionChoices`）、NPC の参加者に写した思考パターン（`NPCMindset`） |
| 8 | `room` | 集約 | game | 部屋 |
| 8 | `collection` | 集約 | game | プレイヤーの所持品（カード） |
| 8 | `npcdecision` | ドメインサービス | game | NPC の判断（`Choose`。採点基準 `Criterion` で候補に点を付けて選ぶ。core#190）。重みは NPC の参加者に写した思考パターンから読む |

## 語彙を使う線

```mermaid
graph TD
  npcdecision --> match
  npcdecision --> npcmindset
  match --> matchaction
  match --> npcmindset
  npcmindset --> matchaction
  npcmindset --> operator
  match --> creature["creature / item / spell"]
  match --> board
  match --> gamerule
  match --> card
  match --> effect
  match --> element
  room --> board
  room --> gamerule
  creature --> card
  creature --> effect
  creature --> element
  effect --> element
  board --> card
  studiorule --> board
  gamerule --> card
  gamerule --> player
  presetdeck --> card
  presetdeck --> gamerule
  npcdeck --> card
  studio_masters["card / board / presetdeck / npcdeck / npcmindset / npcavatar / starterset"] --> master
  npcdeck --> gamerule
  deck --> card
  collection --> card
  startergrant --> card
```

- `creature / item / spell` → `element` は `creature` だけ（クリーチャー自身の属性）。`item`・`spell` は `element` を読まない
- `gamerule`・`studiorule` は使用可否を持たないので `master` を読まない。持たせるときは `master` という名前が合うかを見直す
- `match` は語彙の大半を読む（カードの性能・効果・ボードの形・全体のルールを、対戦を始めるときに写して使うため）
- `match` → `npcmindset` は、NPC の参加者に写す重みの型。写すのは対戦を始めるとき（記録したイベントだけで同じ対戦を再生できるようにするため）で、データの集約（`npcmindset`）がやり方（`npcdecision`）を読む逆向きにはしない
- `gamerule` → `card`・`player` は、ルールの値の型（デッキの枚数・持てる数）が持ち主の側にあるため（`deck` に置かないのは、`deck` が依存する基礎側のパッケージが `gamerule` を読み循環するため）

## ID で指すだけの線

```mermaid
graph TD
  room -.-> match
  room -.-> avatar
  room -.-> deck
  room -.-> npcavatar
  room -.-> npcdeck
  room -.-> npcmindset
  room -.-> player
  collection -.-> match
  collection -.-> startergrant
  collection -.-> player
  match -.-> avatar
  match -.-> deck
  match -.-> npcavatar
  match -.-> npcdeck
  match -.-> player
  deck -.-> startergrant
  deck -.-> player
  unlock -.-> board
  unlock -.-> npcavatar
  unlock -.-> player
  startergrant -.-> board
  startergrant -.-> npcavatar
  startergrant -.-> player
  starterset -.-> board
  starterset -.-> presetdeck
  starterset -.-> npcavatar
  npcavatar -.-> npcdeck
  npcavatar -.-> npcmindset
  avatar -.-> player
  studio_masters["board / creature / item / spell / presetdeck / npcdeck / npcmindset / npcavatar / starterset"] -.->|作った人| operator
```

- 作った人（`registered_by` 等）として、studio のマスタのほとんどが `operator.ID` を指す（図では 1 本にまとめた）
- `deck` → `startergrant`・`collection` → `startergrant` は、配布の流れが作り終えたことを知る目印（最初の中身をどこから得たか）。このため `match` → `deck` → `startergrant` → `npcavatar` → `npcdeck` と、ID の線を通って依存の鎖が深くなっている
- `collection` → `match` は、戦利品の出どころ（`MatchRewardSource`）
- `room` → `match` は、部屋で始めた対戦。対戦は部屋を指さない（循環するため。対戦から部屋は read model で引く）

## 気をつけること

- `effect` は `board` を読まない（施設が効果を持つときに足す `board` → `effect` の線と循環するため）。効果の定義が指すボードの語彙は `element` のレベルに降ろす。属性ではない語彙（マスの種類等）を指すようになったら、その語彙の置き場所と範囲を相談する
- 集合の決まりは持ち主の側に置く: クリーチャー自身の属性（無以外は 1〜4 つを組み合わせて持て、無は無だけ）・配置制限（火・地・水・風の 0〜4 個）・アイテム制限（分類の 0〜3 個）は `creature`、効果が対象にする属性 `TargetCreatureElements`（1 つ以上。無とほかを一緒に選べる）は `effect`
- `card` は「カードとは何か」を説明するときに種類によらず出てくる語彙で、「ほかから参照されるか」で置き場所を決めない
- 名前の型 `Name`（長さの上限・エラー・検証も）は、パッケージごとに持つ。取り違えをコンパイルで防ぎ、上限をリソースごとに変えられるようにするため。検証だけを総称型の関数にまとめる案は、どのパッケージからでも好きな上限でほかのパッケージの `Name` を作れ、factory_enforcer でも見つけられないので採らなかった。比べ方 `NormalizeName` はマスタとルールの両方が使うので、`master` ではなく domain の直下に置く（2026-12-19 オーナー。core#231）
- 施設を作るときは `board` → `effect` の線を足す

## パッケージの中のファイル

DCB で作り直したパッケージは、コマンドごとに 1 ファイルに分ける（2026-12-16 オーナー。core#229。オーナーの案 .reference/discussion/2/file_structure_guide.md）。ファイルの一覧が、そのパッケージのコマンドの目次になるようにするため。

| ファイル | 置くもの |
|---|---|
| `dcb_<コマンド>.go` | 1 つのコマンドの Command（とタグのメソッド）→ State → Evolve → Decide を上から順に（下の「DCB の制御」）。そのコマンドだけが使う部品も、使う宣言の後ろに置く。ファイルの名前にリソースの頭は付けない（パッケージが 1 つのリソースで、パッケージ名と重なるため） |
| `event.go` | イベントのすべて（リソースのイベントも、名前の名簿のイベントも 1 つにまとめる）。イベントの種別名は冒頭の `var ( )` に並べる（`tag.go` のタグの種類と同じく、どのイベントがあるかの一覧にするため。2026-12-18 オーナー） |
| `state.go`・`evolve.go`・`decide.go` | 2 つ以上のコマンド、またはほかのパッケージが使う部品だけ（状態の型（ライフサイクルの型の和等）・Evolve の部品・Decide の計算）。無ければ作らない |
| `vo.go`・`tag.go`・`error.go`・`module.go` | 値オブジェクト・タグ・エラー・種別の宣言（今までどおり） |
| `dcb_<コマンド>_test.go` | そのコマンドのテスト。共通の部品のテストは `evolve_test.go`・`decide_test.go`・`vo_test.go` 等の対のファイル、イベントの payload の往復は `event_test.go`、道具は `helper_test.go` |

Go の名前にもパッケージのリソースの頭を付けない（`presetdeck.PublishCommand`・`presetdeck.RegisteredEvent`・`presetdeck.SpecTag`。使う側はパッケージ名と合わせて読むので、頭を付けると `presetdeck.PresetDeck...` と重なるため。名前の名簿も `presetdeck.NameChangedEvent`・`NameTag`）。DB とログに出る文字列の名前（イベントの種別名 `"PresetDeckRegisteredEvent"`・タグの種類名 `"PresetDeckSpecTag"`）は、全体で一意にするため頭を付けたまま宣言する（2026-12-16 オーナー。core#229。2026-12-07 の「Go の名前にもリソースの名前を含める」から変えた。1 つのパッケージに複数のリソースが入る前提だったが、ファイルをコマンドごとにまとめてリソースで分けなくなったため）。

どのコマンドにも共通の書き方（各ファイルに書き写さない）:

- State はコマンドごとに 1 つで、判断に要る値だけを持つ。版・位置は持たない（保存の条件と画面と比べる位置は、流れが読んだイベントから作る）。対象の ID はコマンドが持ち、State は持たない。対象が有るか・終わったかは、State のライフサイクル（状態ごとの型の和）で表し、Decide が断る
- コマンドごとの Evolve は、読んだイベントから共通の小さな部品（`evolve.go`）で今の値を組み立て、判断に要る値だけを State に写す。Evolve は保存済みのイベントを信じて事実を当てるだけで、並びの決まり（削除の後・二重の登録）は確かめない。エラーにするのは知らない種類のイベントだけ（防ぐのは Decide）
- 変わらない操作（同じ値に変える等）は、イベントを作らない（版を進めず、画面の revision を古くしないため）。公開だけは、中身が同じでも毎回 Snapshot のイベントを作る（発行そのものが操作の目的のため。core#231）

## DCB の制御

2026-12-18 オーナー（core#229）。DCB のパッケージはすべてこの形（境界 `domain.Boundary` と Decide の関数を分ける core#228 の形は、2 段目で移し終えて消した）。

矢印は「もとにするもの」への向き（A → B は、A が B から作られる・B をもとに動く）、番号は流れの順。load・save は domain の外（イベントストア）で、流れ（`ExecuteSince`・`ExecuteOnce`）がつなぐ。

```mermaid
flowchart TB
    subgraph domain["domain"]
        direction TB

        subgraph row0[" "]
            direction LR
            revision_tags["revision<br/>tags"]
            reference_tags["reference<br/>tags"]
        end

        subgraph row1[" "]
            direction LR
            command["command"]
            evolve["evolve"]
            loaded_events["loaded<br/>events"]
        end

        subgraph row2[" "]
            direction LR
            state["state"]
            write_tags["write<br/>tags"]
        end

        subgraph row3[" "]
            direction LR
            decide["decide"]
            new_events["new<br/>events"]
        end

        revision_tags -->|①| command
        reference_tags -->|①| command
        evolve -->|④| command
        evolve -->|④| loaded_events
        state -->|⑤| evolve
        decide -->|⑥| state
        decide -->|⑥| command
        new_events -->|⑦| decide
        write_tags -->|⑧| new_events
    end

    load["load"]
    save["save"]

    load -->|②| revision_tags
    load -->|②| reference_tags
    loaded_events -->|③| load

    save -->|⑨| revision_tags
    save -->|⑨| reference_tags
    save -->|⑨| write_tags
    save -->|⑨| new_events

    classDef process fill:#ffeb00,stroke:#222,stroke-width:2px,color:#222
    classDef commandNode fill:#ff9e85,stroke:#222,stroke-width:2px,color:#222
    classDef normal fill:#fff,stroke:#222,stroke-width:2px,color:#222

    class revision_tags,reference_tags,evolve,decide process
    class command commandNode
    class loaded_events,state,write_tags,new_events,load,save normal

    style domain fill:transparent,stroke:#555,stroke-width:2px,stroke-dasharray:8 5,color:inherit
    style row0 fill:transparent,stroke:transparent
    style row1 fill:transparent,stroke:transparent
    style row2 fill:transparent,stroke:transparent
    style row3 fill:transparent,stroke:transparent
```

| 置き場所 | 持つもの |
|---|---|
| command（`domain.Command[S]`） | `RevisionTags()`: 読んで、画面の revision と比べる、自分の entity のタグ（ライフサイクル・使用可否・性能・名前の持ち主）。`ReferenceTags()`: 読むが revision とは比べないタグ（ほかの entity のイベントも載るもの。新しい名前・入れるカードの使用可否・公開するときの自分の公開のタグ）。同じタグを両方に並べない。`Evolve(events)`・`Decide(state, now)` |
| イベント | `WriteTags()`: 保存するときに付けるタグ。書くタグは command に言わせず、イベントが決める |
| 流れ（`ExecuteSince`・`ExecuteOnce`） | 2 つのタグを合わせて 1 回で読み、Evolve・Decide を呼び、Decide が誤りを返せばそれを返す。返さなければ、revision のタグが付いたイベントの中で一番進んだ id が画面の revision より後なら断り、保存の条件を作って保存する（Decide の誤りを先に返すのは、削除済み等の今の状態から決まる事実を「先に変えられた」で隠さないため。削除はライフサイクルのタグを書くので、比べを先にすると削除済みが画面に届かない） |
| 保存の条件 | 読むタグの版（イベントが無ければ 0。書かなければ、進んでいないことを確かめる）と、読んだイベントに付いていたほかのタグの版（書くときだけ使う）。書けるのは、このどちらかにあるタグだけ（書くタグは読んだタグの中だけ） |

決まり:

- どのコマンドも、自分のライフサイクルのタグを revision のタグとして読む（有るか・終わったかを Decide が見るため。同時の削除で衝突させるため）
- 読む前に値が分からない書くタグ（名前の変更で手放す前の名前・削除で手放す今の名前）は並べず、読んだイベントに付いていたタグの版で書く。使ってよいのは、そのタグに後から来るイベントにも必ず読むタグが付くとき（前の名前は、名前の確保で持ち主しか書けず、持ち主のイベントには名前の持ち主のタグが付く）。満たさないタグに書いても記録は壊れず、古い版なら保存が断られて revision conflict になる
- 比べる位置を「読むタグすべて」にしないのは、ほかの entity のイベントが画面の revision を超え、正しい操作が断られ続けるため（デッキに後から公開したカードを入れる・後から空いた名前に変える）。自分の entity のタグを値で自動で見分けないのは、ID の値だけではほかの entity のタグと重なりうるため
- 登録のイベントは性能を中身に持ち、ライフサイクル・使用可否・性能のタグを付ける。削除のイベントはライフサイクルと名前のタグだけを持ち、性能のタグは付けない。削除は性能のタグを revision のタグとして読んで比べる（画面が見た後に中身が変わっていれば断る）
- ライフサイクルは状態ごとの型の和（未登録・登録済み・削除済み）。「見つからない」と「削除済み」は別のエラー
