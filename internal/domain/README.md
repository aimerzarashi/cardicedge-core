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
| 0 | `card` | 語彙 | ― | カードとは何か（識別と状態 `Ref`・`Status`、共通の性能 `Cost`・`Rarity`、カードの分類（種類と、その下のアイテムの分類）、デッキの枚数の値） |
| 0 | `element` | 語彙 | ― | カードとボードが共に使う属性（クリーチャーの属性 `Creature` と土地の属性 `Land`。別の概念なので型も別。集合の決まりは持たない） |
| 0 | `matchaction` | 語彙 | ― | 対戦で選べる行動の種類（`Action` と `Actions()`）。思考パターンの重みの種類であり、`match` の選択肢の種類でもあるため、両方より基礎側（レベル 0）に置く |
| 0 | `operator` | 集約 | studio | オペレーター |
| 0 | `player` | 集約 | game | プレイヤー（持てる数の値 `MaxDecks`・`MaxAvatars` も持つ） |
| 1 | `npcmindset` | 集約 | studio | NPC の思考パターン（マスタ）。行動の種類ごとの重み・採点基準ごとの重み、採点基準の種類 `Criterion`（思考パターンが何を重く見るかの語彙なので、`match` より下のここに置く） |
| 1 | `effect` | 語彙 | ― | 効果の定義（効果の種類・値・制約、スペルの効果）。誰が持つかによらない |
| 1 | `board` | 集約 | studio | ボード（レイアウト・既定のルール） |
| 1 | `gamerule` | 集約 | studio（game は写しを読む） | ゲーム全体のルール |
| 1 | `avatar` | 集約 | game | プレイヤーのアバター |
| 2 | `creature`・`item`・`spell` | 集約 | studio | カードの種類ごとの集約と、その種類だけの性能・持てる効果の表 |
| 2 | `presetdeck` | 集約 | studio | プリセットデッキ |
| 2 | `studiorule` | 集約 | studio | studio でマスタを作るときの決まり |
| 3 | `grantdeck` | 集約 | studio | 配布デッキ |
| 3 | `npcdeck` | 集約 | studio | NPC のデッキ |
| 4 | `npcavatar` | 集約 | studio | NPC のアバター（使う NPC のデッキと思考パターンを持つ） |
| 5 | `starterset` | 集約 | studio | スターターセット（配るデッキ・解放するボードと NPC） |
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
  board --> element
  studiorule --> board
  gamerule --> card
  gamerule --> player
  presetdeck --> card
  presetdeck --> gamerule
  grantdeck --> card
  grantdeck --> gamerule
  grantdeck --> presetdeck
  npcdeck --> card
  npcdeck --> gamerule
  npcdeck --> presetdeck
  deck --> card
  collection --> card
  startergrant --> card
```

- `creature / item / spell` → `element` は `creature` だけ（クリーチャー自身の属性と配置制限）。`item`・`spell` は `element` を読まない
- `match` は語彙の大半を読む（カードの性能・効果・ボードの形・全体のルールを、対戦を始めるときに写して使うため）
- `match` → `npcmindset` は、NPC の参加者に写す重みの型。写すのは対戦を始めるとき（記録したイベントだけで同じ対戦を再生できるようにするため）で、データの集約（`npcmindset`）がやり方（`npcdecision`）を読む逆向きにはしない
- `grantdeck`・`npcdeck` → `presetdeck` は、写した元の記録（`Source`。ID と revision と名前の型）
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
  starterset -.-> grantdeck
  starterset -.-> npcavatar
  npcavatar -.-> npcdeck
  npcavatar -.-> npcmindset
  avatar -.-> player
  studio_masters["board / creature / item / spell / presetdeck / grantdeck / npcdeck / npcmindset / npcavatar / starterset"] -.->|作った人| operator
```

- 作った人（`registered_by` 等）として、studio のマスタのほとんどが `operator.ID` を指す（図では 1 本にまとめた）
- `deck` → `startergrant`・`collection` → `startergrant` は、配布の流れが作り終えたことを知る目印（最初の中身をどこから得たか）。このため `match` → `deck` → `startergrant` → `npcavatar` → `npcdeck` → `presetdeck` と、ID の線を通って依存の鎖が深くなっている
- `collection` → `match` は、戦利品の出どころ（`MatchRewardSource`）
- `room` → `match` は、部屋で始めた対戦。対戦は部屋を指さない（循環するため。対戦から部屋は read model で引く）

## 気をつけること

- `effect` は `board` を読まない（施設が効果を持つときに足す `board` → `effect` の線と循環するため）。効果の定義が指すボードの語彙は `element` のレベルに降ろす。属性ではない語彙（マスの種類等）を指すようになったら、その語彙の置き場所と範囲を相談する
- 集合の決まりは持ち主の側に置く: クリーチャー自身の属性（無以外は 1〜4 つを組み合わせて持て、無は無だけ）・配置制限（火・地・水・風の 0〜4 個）・アイテム制限（分類の 0〜3 個）は `creature`、制約の属性（1 つ以上。無とほかを一緒に選べる）は `effect`
- `card` は「カードとは何か」を説明するときに種類によらず出てくる語彙で、「ほかから参照されるか」で置き場所を決めない
- 施設を作るときは `board` → `effect` の線を足す

## パッケージの中のファイル

DCB で作り直したパッケージは、コマンドごとに 1 ファイルに分ける（2026-12-16 オーナー。core#229。オーナーの案 .reference/discussion/2/file_structure_guide.md）。ファイルの一覧が、そのパッケージのコマンドの目次になるようにするため。

| ファイル | 置くもの |
|---|---|
| `dcb_<コマンド>.go` | 1 つのコマンドの 境界 → Command → State → Evolve → Decide を上から順に（1 対 1 対 1。core#228）。そのコマンドだけが使う部品も、使う宣言の後ろに置く。ファイルの名前にリソースの頭は付けない（パッケージが 1 つのリソースで、パッケージ名と重なるため） |
| `event.go` | イベントのすべて（リソースのイベントも、名前の名簿のイベントも 1 つにまとめる） |
| `boundary.go`・`state.go`・`evolve.go`・`decide.go` | 2 つ以上のコマンド、またはほかのパッケージが使う部品だけ（境界の部品・状態の型・Evolve の部品・Decide の計算）。無ければ作らない |
| `vo.go`・`tag.go`・`error.go`・`module.go` | 値オブジェクト・タグ・エラー・種別の宣言（今までどおり） |
| `dcb_<コマンド>_test.go` | そのコマンドのテスト。共通の部品のテストは `evolve_test.go`・`decide_test.go`・`vo_test.go` 等の対のファイル、イベントの payload の往復は `event_test.go`、道具は `helper_test.go` |

Go の名前にもパッケージのリソースの頭を付けない（`grantdeck.PublishBoundary`・`grantdeck.RegisteredEvent`・`grantdeck.SpecTag`・`grantdeck.DecidePublish`。使う側はパッケージ名と合わせて読むので、頭を付けると `grantdeck.GrantDeck...` と重なるため。名前の名簿も `grantdeck.NameRegisteredEvent`・`NameTag`）。DB とログに出る文字列の名前（イベントの種別名 `"GrantDeckRegisteredEvent"`・タグの種類名 `"GrantDeckSpecTag"`）は、全体で一意にするため頭を付けたまま宣言する（2026-12-16 オーナー。core#229。2026-12-07 の「Go の名前にもリソースの名前を含める」から変えた。1 つのパッケージに複数のリソースが入る前提だったが、ファイルをコマンドごとにまとめてリソースで分けなくなったため）。

どのコマンドにも共通の書き方（各ファイルに書き写さない）:

- State はコマンドごとに 1 つで、判断に要る値だけを持つ。版・位置は持たない（保存の条件と画面と比べる位置は、境界が読んだイベントから作る）。対象の ID はコマンドが持ち、State は持たない。対象が無いことは State で表さず、Evolve が「見つからない」エラーを返す
- コマンドごとの Evolve は、境界で読んだイベントから共通の小さな部品（`evolve.go`）で今の値を組み立て、判断に要る値だけを State に写す
- 変わらない操作（同じ値に変える・公開中にもう一度公開する等）は、イベントを作らない（版を進めず、画面の revision を古くしないため）
