# core

> **DCB での作り直しの途中**（マイルストーン「core に Dynamic Consistency Boundary（DCB）を導入する」。方針は internal/eventstore/README.md）。core#220（Step 0）で、作り直すもの（internal の domain・eventstore・constraint・identifier・domaindef・eventdriven、service の application 層・infrastructure 層・resolver の実装、sqlboiler のモデル、マイグレーション、tools の seedmaster・matchbench・synctypes、tests/integration と、それに使う testhelper）を消した。残っているのは、GraphQL のスキーマ（`*.graphqls`。操作は gqlgen の雛形で、呼ぶと panic する）と、土台（internal/platform・cmd/app・internal/wiring の HTTP の入口・tools の createdb・linter）だけ。`make seed-master`・`make publish-master` も消したので、開発の studio・game の画面はこの版の core では動かない。
>
> この README と CLAUDE.md の下の説明は消す前の形のまま、作り直しの仕様として残し、Step ごとに直す。消したコードとテストは、消す前のリリース v0.21.0 のタグで読む（例: `git ls-tree -r --name-only v0.21.0 internal/domain`・`git show v0.21.0:internal/domain/deck/decide.go`。マイルストーンを main にマージすると main からは消えるため）。

カルドセプト風ブラウザゲームのバックエンド（Go API）。

## 必要なもの

- Docker Engine + Docker Compose v2 以降
- make

想定環境は Linux / WSL2（ホストの uid 1000）。開発用コンテナは uid 1000 のユーザーで動き、生成物をホストユーザー所有にする。

Go・PostgreSQL はコンテナ内で動くため、ホストへのインストールは不要。

## セットアップ

```bash
make up      # PostgreSQL を起動し、migrations を適用してから app（air でホットリロード）を起動
make migrate # 未適用の migrations だけを Atlas で適用（DB を作り直さない）
make migrate-hash # migrations を足したら atlas.sum を作り直す
make gen-orm # migrations を足したら sqlboiler のモデル（internal/platform/orm/sqlboiler/models）を作り直す
make gen-api # GraphQL のスキーマを変えたら gqlgen のコードを作り直す
make seed-master    # 開発で触る見本のマスタ（カード・配布デッキ・ボード・NPC のアバター・NPC のデッキ・スターターセット）を studio のコマンドで登録（配布デッキは名前で登録して枚数を入れ、公開する。ボードはレイアウトを入れて公開する。スターターセットは見本の配布デッキ 2 つとボード「チュートリアル」「近道のある輪」「格子の盤」と NPC のアバター「ゴリガン」を指定して公開する。NPC のデッキは配布デッキと同じ中身で登録して公開する。NPC のアバターは登録して公開中のデッキを割り当て、公開する。作成済みなら飛ばす。Step 8 で、プリセットデッキの解放に作り直す。core#232）
make publish-master # （カード・ボード・NPC のアバターは game の domain_entities にも行を作り、game の内部 ID を振る。何度流しても同じ）studio の cards（公開中・使用不可だけ）・grant_decks（全行を状態つきで）・boards・npc_avatars（cards と同じく公開中・使用不可だけ）・npc_decks（写した npc_avatars に割り当てられたものだけ。状態つき）・starter_sets（全行を状態つきで）・game_rules を core_game に写す（game が配るマスタを読めるようにする）
make fmt     # gofmt でフォーマットを修正
make lint    # gofmt・go vet・staticcheck・カスタムリンター（tools/linter）・migrations の検査
make test    # テンプレートの DB（core_template）を用意してから、コンテナ内で go test ./... -race -p 3 を実行
make down    # 停止して DB のデータも破棄
make clean   # down に加えて、トレースとログ（otel-lgtm のデータ）と core-db のログも破棄
```

| URL | 内容 |
|---|---|
| http://localhost:3333/version | バージョン情報 |
| http://localhost:3333/health | ヘルスチェック |
| http://localhost:3333/studio/graphql | studio 用の GraphQL（POST。studio の JWT が必須） |
| http://localhost:3333/game/graphql | game 用の GraphQL（POST。game の JWT が必須） |

PostgreSQL は `localhost:5432`（user: core_user / password: core_password / db: studio 用は core_studio、game 用は core_game）で接続できる。

開発で game のマスタ（新しいプレイヤーに配るスターターセットと、それが指す配布デッキ・ボード）を用意するときは、`make up` の後に `make seed-master`、続けて `make publish-master` を流す。seed-master は studio の DB に見本を登録し、投影が read model を書くまで待つ。publish-master はその read model（cards は公開中・使用不可のカードだけ。grant_decks と starter_sets は全行で、game は公開中のスターターセットが指す公開中の配布デッキだけを配る。boards は cards と同じ選び方で、game は公開中だけを見せる。game_rules）を core_game に写す（1 つのトランザクション。何度流しても同じ結果になる）。ここは v0.21.0 の実装の説明で、Step 8 で、プリセットデッキの解放に作り直す（core#232）。

core の DB を作り直したら（`make down`・`make clean` の後。core の `make down` は core の DB を消す）、game を開く前に `make seed-master`・`make publish-master` を流す。先に game を開くと、登録したプレイヤーのスターターの配布（ポリシー starter_grant）が、マスタが無いため 10 回失敗して止まる（dead letter）。止まったら、マスタを写してから `core_game` の `event_subscriber_failures` の行を消すと、続きから進む（2026-11-07 に開発の環境で起きた）。`make up` で自動で流さないのは、見本を入れたくない場面（空の DB で確かめる等）でも入ってしまうため。

見本のマスタ（tools/seedmaster/sample_master.json）を変えても、すでに登録したものには効かない（`make seed-master` は同じ名前のものを飛ばすため）。見本のボードやスターターセットを変えたら、core の DB を作り直して（`make down`）から `make seed-master`・`make publish-master` を流す。プレイヤーは game に次にログインしたときに登録し直され、新しいスターターセットで配布を受け取る（core#204）。

ポートが他と衝突する場合は `CORE_PORT=13333 CORE_DB_PORT=15432 make up` のように変更できる。

## トレースとログの受け手（grafana/otel-lgtm）

`make up` で、トレース（Tempo）・ログ（Loki）の受け手と Grafana が入った 1 コンテナ（`otel-lgtm`。版は compose.yaml で固定）も起動する。データ（トレースとログ）は名前つきのボリューム（`diecardomain-otel-lgtm-data`）に置き、PC の再起動・コンテナの作り直し・`make down` では消えない（前の日の調べたいトレースとログを残すため。core#82）。残すのは 3 日まで（core#122）。消すときは `make clean`。core は core#75 で送るようにした（指標は core#111）。studio・game は、トレースを studio#50・game#25、ログを studio#69・game#47 で送るようにした。指標（Prometheus）は、core の Go の実行時の値（メモリ・goroutine 等。60 秒ごと）と、受け手が数えたもの（Tempo がスパンから作る `traces_spanmetrics_*`、Collector 自身の `otelcol_*`）。

| 用途 | 場所（既定のポート） | 変える環境変数 |
|---|---|---|
| Grafana の画面 | http://localhost:3002（127.0.0.1 にだけ公開。ログインなしで管理者として入れる） | `OTEL_GRAFANA_PORT` |
| OTLP gRPC | `host.docker.internal:4317` | `OTEL_GRPC_PORT` |
| OTLP HTTP | `host.docker.internal:4318`（ホストからは `localhost:4318`） | `OTEL_HTTP_PORT` |

- 届け方: 受け手は共有ネットワークに入れない（game から studio に内部から届く経路を作らないため。core#45）。OTLP の口をホストに公開し、送る側のコンテナは `extra_hosts: ["host.docker.internal:host-gateway"]` を付けて `host.docker.internal` で送る。開発の環境でもテスト用の環境（studio・game の compose.test.yaml）でも同じ形で届く
- OTLP の口を `127.0.0.1` にだけ公開する案は採らなかった。コンテナから見たホストは docker のブリッジのゲートウェイで、ループバックだけで待つ口には届かないため
- 保持の期間は 3 日（core#122）。開発中にすぐ気づいてすぐ直すための受け手で、長く残す必要が無いため（2026-11-07 オーナー）。otel-lgtm の既定のままだと、Tempo は 14 日、Prometheus は 15 日残し、Loki は消さない。溜めておくほどディスクを使い（2026-11-06 に C ドライブの空きが 0 になった）、壊れたもの（core#121 の書きかけのブロック）も残り続ける
  - Tempo: local/otel-lgtm/tempo-config.yaml の `overrides.defaults.compaction.block_retention`（この版では保持の期間はテナントの決まりにある）。消すのは 1 時間おき
  - Loki: compose.yaml の `LOKI_EXTRA_ARGS`（`-compactor.retention-enabled=true -store.retention=72h -compactor.delete-request-store=filesystem`。3 つとも要る）。消すのは圧縮（10 分おき）の後、さらに 2 時間待ってから
  - Prometheus: compose.yaml の `PROMETHEUS_EXTRA_ARGS` の `--storage.tsdb.retention.time=3d`。非推奨と表示されるが、推奨の設定ファイルに書く形は元のファイルを写すことになるため、今の版で効く引数で渡す。otel-lgtm の版を上げたら、効いているか（`curl -s localhost:9090/api/v1/status/flags` を otel-lgtm の中で）を確かめる
  - 効いているかの確かめ方（otel-lgtm の中で）: Tempo は `curl -s localhost:3200/metrics | grep 'tempo_limits_defaults{limit_name="block_retention"}'`（259200 秒）、Loki は `curl -s localhost:3100/config | grep retention`
  - /data/grafana（約 600MB）はほとんどが Grafana のプラグインで、溜まり続けるデータではないので触らない
- Tempo の設定は、otel-lgtm の元のファイルの写し（local/otel-lgtm/tempo-config.yaml）に、スパンから作る指標の次元 `deployment.environment.name`（core#120）と HTTP のステータスの番号（core#124）を足したものに置き換えている。Tempo は設定のファイルを重ねられず、テナントごとの上書き（`-config.per-user-override-config`）は書かなかった受け付けの上限まで 0 にしてトレースを受け付けなくなったため。otel-lgtm の版を上げたら、新しい版の `/otel-lgtm/tempo-config.yaml` を `docker exec` で取り出して写し直し、「core#120 で足した」「core#122 で足した」「core#124 で足した」の 4 か所だけを足す。渡す前に `tempo -config.file=<ファイル> -config.verify=true` で確かめる（終了コードが 0 なら正しい）

## 入口のダッシュボード（異常・正常。core#111）

http://localhost:3002 のダッシュボード「入口 · 異常」「入口 · 正常」。サービス（core・core-db・studio・game）をまたいで並べる入口で、詳しく調べるのはサービスごとのダッシュボード（「詳細 · core」「詳細 · studio・game」「詳細 · core-db」）。どれも右上の「ダッシュボード」から行き来できる。分け方は core#111 の「ダッシュボードの構成」。行は 4 つのゴールデンシグナル（Latency・Traffic・Errors・Saturation）に沿い、入口 · 異常は届いていない・Errors・Latency・Saturation、入口 · 正常は届いている・Traffic・Latency・Saturation の順（受け手が壊れているとほかの欄が 0 に見えるので、届いているかを先に見る。行の中の欄は、利用者に近い側から DB へのリクエストの流れの順。core#125）（core#106〜#111・#119）。

ダッシュボードの名前は「区分 · 対象」にそろえる（区分は入口・詳細、対象は入口なら異常・正常、詳細ならサービス名。例「詳細 · core」）。一覧で入口と詳細が分かれて並ぶようにするため。中身は名前に並べず description に書く（欄を足すたびに名前を変えないため）。uid は `entry-<対象>`・`detail-<対象>`、ファイル名は uid と同じ、タグは `diecardomain` と区分の `entry`・`detail`（と中身の `core` 等）。

- 異常: 0 なら正常のもの。何かおかしいときに最初に開く
- 正常: いつもの量と時間。動いているか（ハートビート）もここで見る

| 入口 | 欄 | 元のデータ | 見ること |
|---|---|---|---|
| 異常 | 断った・受け取りに失敗・送れなかった | Collector の `otelcol_receiver_refused_*`・`otelcol_receiver_failed_*`・`otelcol_exporter_send_failed_*`（時間の範囲の中の増え方） | 0 でなければ、ログ・スパンを取りこぼしている。形の壊れた送信（読めない OTLP）は 400 で断るが、この数には入らない（読めた記録だけを数えるため） |
| 異常 | 送り待ち（容量に対する割合） | `otelcol_exporter_queue_size` ÷ `otelcol_exporter_queue_capacity` の最大 | 送る途中で少し溜まるのは普通。50% で黄色、80% で赤。容量を超えた分は捨てられる |
| 異常 | core-db のログの読み込み | `otelcol_fileconsumer_open_files`（開いているファイルの数） | 「読めていない」なら、core-db のログ（遅い SQL・実行計画）が届いていない。数は曜日ごとのファイル（1〜7）を数えるだけで、0 かどうかだけに意味があるので、数ではなく「読めている」「読めていない」で出す |
| 異常 | Tempo・Loki が動いているか | Tempo・Loki の指標を読めたか（`up`。Collector が 15 秒ごとに読む。core#121） | この欄は 0 が異常。0 なら止まっているか応答していない |
| 異常 | Tempo の索引・一覧の失敗 | `tempodb_blocklist_tenant_index_errors_total`・`tempodb_blocklist_poll_errors_total`（公式の監視のひな形の TempoTenantIndexFailures・TempoPollsFailing） | 0 でなければ、古いトレースを引けなくなっているおそれがある。Tempo が一覧を読み直すのは数分おきなので、壊れてから出るまで 10 分ほどかかる。直し方は下 |
| 異常 | 捨てたスパン・ログ | `tempo_discarded_spans_total`・`loki_discarded_samples_total` | 受け付けの上限などで捨てた数。0 でなければ取りこぼしている |
| 異常 | Tempo の失敗・Loki の HTTP 5xx | Tempo の `tempodb_compaction_errors_total`・`tempo_metrics_generator_registry_collections_failed_total`、Loki の HTTP 5xx の応答（起動直後の ready の 503 は除く）・`loki_panic_total` | 圧縮・指標の作成・ログの受け付けの失敗 |
| 異常 | ページの HTTP 5xx・core の呼び出しの HTTP 5xx・応答なし（Errors）・遅いページ（Latency） | studio・game のスパンから Tempo が作る指標（ページは SERVER のスパンのうち経路の付いた名前、core の呼び出しは /graphql への fetch の CLIENT のスパン。HTTP の番号は `http_response_status_code`） | 0 でなければ、画面の側で失敗している。どのページ・どの番号かは詳細 · studio・game（core#109・core#124）。ページの描画の中で失敗してエラーの画面（error.tsx）を出したときは 200 で返るので、ページの 5xx には入らない（2026-11-08 に core-db・studio-db・game-db を止めて確かめた。どれもページは 200 だった） |
| 異常 | ページの描画のエラー（HTTP 200）（Errors） | studio・game の描画のスパン（`render route (app) <ページ>`）のエラーの印 | 描画が失敗して、エラーの画面を 200 で出した。core に届かない・ログインの確かめ（/token）が失敗した等。どのページかは詳細 · studio・game（core#124） |
| 異常 | つながりの失敗（Errors）・遅いつながり（Latency） | 下の正常のつながりの指標と同じ | 0 でなければ、どこかのつながりで失敗している。どれかは入口 · 正常の表で見る（core#110） |
| 異常 | core の HTTP 5xx（Errors） | core の SERVER のスパンの `http_response_status_code` | DB に届かない等で、GraphQL の処理の前に失敗した。GraphQL の中の失敗は HTTP 200 のまま応答の errors で知らせるので、GraphQL の errors に入る。どれかは詳細 · core（core#124） |
| 異常 | 画面の再コンパイル（1 分の最大）（Errors） | 開発の game・studio の Next.js のログ（Loki）の「Compiled in」の行を 1 分ごとに数えた最大（core#133） | ふだんは保存のたびに数行。20 を超えて赤なら、ビルドのキャッシュの破損による読み直しの繰り返しを疑う（2026-11-10 の再発では 1 分に 106 行）。直し方は game・studio の `make dev-cache-reset`（README の注意）。画面を開いている間だけ増えるので、開いていない間の破損は出ない |
| 異常 | 遅い SQL（Latency） | 開発の core-db の 100ms 以上のアプリの SQL のログの数（core_studio・core_game） | 0 でなければ遅い SQL がある。どの SQL かは詳細 · core-db（core#106） |
| 異常 | WSL の CPU・メモリ・スワップ（Saturation） | otel-lgtm の中の Collector の hostmetrics（WSL の /proc・/sys を読み取り専用で受ける。local/otel-lgtm/otelcol-saturation.yaml）の `system_cpu_time_seconds_total`・`system_memory_utilization_ratio`・`system_paging_usage_bytes` | 時間の範囲の中の最大。CPU は 90% で黄色・97% で赤（studio・game の make test の間は 80% ほど。2026-11-08 に測った）、メモリ（使用中。ページキャッシュを除く）は 80%・90%、スワップは 25%・50%。WSL 全体なので、変数「環境」によらず開発・テスト・ほかのアプリの分も入る。どのプロセスかは入口 · 正常の「Saturation」の行（core#119） |
| 異常 | core-db の接続・core の goroutine・core のメモリ（Saturation） | Collector の PostgreSQL の受け手の `postgresql_backends`・`postgresql_connection_max`、core が送る Go の実行時の値（`go_goroutine_count`・`go_memory_used_bytes`） | 時間の範囲の中の最大。接続は上限に対する割合で 50%・80%、goroutine は 500・2000、メモリは 256MB・512MB（2026-11-08 までの 3 日の最大は goroutine 73・メモリ約 36MB）（core#119） |
| 正常 | ハートビート | core は指標の `target_info`、studio・game は Tempo が数えたスパン（healthcheck のリクエスト）、core-db は読んでいるログのファイル。直近 3 分に届いていれば「届いている」 | 「途切れた」なら、そのサービスが止まっているか、受け手に届いていない。止めてから 3 分ほどで切り替わり、それより短い停止は出ない。動かしていないサービスは途切れたと出る（異常の入口に置かないのはこのため） |
| 正常 | ログの届いた数・スパンの届いた数 | Loki の件数・`traces_spanmetrics_calls_total` | 操作したのに伸びなければ届いていない。core は操作が無いとログ・スパンを出さず、core-db は遅い SQL・エラーのときだけログを出すので、0 でも止まっているとは限らない（止まっているかはハートビートで見る） |
| 正常 | ページの回数と時間（Traffic） | 上と同じ studio・game のページの指標 | よく開かれるページと、その時間を HTTP の番号ごとに。行からそのページのトレースを Tempo で探せる（core#109） |
| 正常 | HTTP の番号ごとの応答（Traffic） | studio・game・core の SERVER のスパンの `http_response_status_code` | 4xx（ログインが切れた 401、無いページの 404 等）も番号ごとに見る。異常の入口は 5xx だけ（4xx は使い方で普通に起きるため）（core#124） |
| 正常 | つながりごとの呼び出し（Traffic） | Tempo がスパンから作るつながりの指標（`traces_service_graph_request_total`・`..._failed_total`。client・server のラベル）の、時間の範囲の中の増え方 | どこからどこへ、何回呼び、何回失敗したか（core#110）。呼ばれる側の名前から、そのトレースを Tempo で探せる。user は計装していない呼び出し元（ブラウザ・テストの前準備）。つながりの図は、欄のリンクから Tempo の Service Graph で見る |
| 正常 | つながりごとの時間（Latency） | `traces_service_graph_request_server_seconds_bucket`（呼ばれる側の時間）・`..._client_seconds_bucket`（呼ぶ側から見た時間。間の envoy を含む）の 95 パーセンタイル | 遅いつながり。0.5 秒で黄色、1 秒で赤（GraphQL の操作と同じ）。時間の区切り（バケット）が粗いので、近い値がそろって出る（目安） |
| 正常 | WSL の CPU と負荷・メモリとスワップ・プロセスごとの CPU とメモリ・core-db の接続・core のメモリと goroutine（Saturation） | 上の異常の Saturation と同じ。プロセスは hostmetrics の `process_cpu_time_seconds_total`・`process_memory_usage_bytes`（30 秒ごと。名前は `process_name`） | 推移。重いときに、どのプロセスが使っているかを見る（同じ名前のプロセスはまとめる。next-server は studio・game の開発のサーバー、postgres は DB の接続ごと、chrome・headless_shell はテストのブラウザ）。負荷は論理 CPU の数で割った値で、1 を超えると実行の待ちが出ている（core#119） |

- ハートビートを、操作のログ・スパンではなく決まった間隔で必ず届く信号にしているのは、操作が無いときと止まったときを見分けるため。core は `/health` をスパンにしない（数秒おきでノイズになる）ので、指標を 60 秒ごとに送ってハートビートにしている（OTEL_METRIC_EXPORT_INTERVAL で変えられる）
- 開発の環境とテスト用の環境（`make test`）は、同じ受け手に同じサービス名で送る。見分けるのは印 `deployment.environment.name`（開発は development、テストは test。各プロジェクトの compose.yaml・compose.test.yaml の `OTEL_RESOURCE_ATTRIBUTES`。core#120）で、Loki・Prometheus では `deployment_environment_name` のラベルになる。ダッシュボードは上の変数「環境」（既定は development）で絞る。ハートビートは変数によらず開発の分だけを見る（テストを流しても、止まっている開発のサービスが「届いている」にならない）。受け手（Collector）の欄は、環境を見分けない（受け手は 1 つのため）。印を付ける前（2026-11-07 より前）のデータには印が無いので、どちらの環境を選んでも出ない

- Tempo・Loki の指標は、otel-lgtm の中の Collector に重ねた設定（local/otel-lgtm/otelcol-backends.yaml）で読み、上の欄で使うものだけを Prometheus に入れる（Tempo は指標をとても多く出すため）。公式のひな形の索引の古さ（TempoTenantIndexTooOld）は使わない。この構成では索引を作る役と読む役が同じで、索引の作り直しに失敗し続けても 0 のままだった
- Saturation の値は、otel-lgtm の中の Collector に重ねた設定（local/otel-lgtm/otelcol-saturation.yaml）で読む。コンテナごとの値（Collector の docker_stats・cAdvisor・Alloy）は採らなかった: コンテナを名前で分けるには Docker の口（docker.sock）を渡すことになり、読み取り専用でも Docker を操作できる権限になるため（core#83 と同じ理由）。代わりに WSL の /proc・/sys だけを読み取り専用で渡し、プロセスの名前ごとに見る（/ ごと渡すと、中の docker.sock につなげてしまう）。プロセスの値は PID ごとの系列になるので、CPU・メモリ（RSS）だけを 30 秒ごとに読む。開発の環境とテスト用の環境のプロセスは見分けられない
- Tempo・Loki のログは、otel-lgtm の既定のまま捨てている（上の欄で気づけるため）。調べるときだけ、compose.yaml の otel-lgtm の環境変数に `ENABLE_LOGS_TEMPO: "true"`（Loki は `ENABLE_LOGS_LOKI`）を足して作り直し、`docker logs core-otel-lgtm-1` で読む

#### Tempo の索引・一覧の失敗が出たとき（壊れたブロックの直し方）

2026-11-05 に、PC・WSL が急に止まったときに書きかけのまま残ったと思われる、すべてのファイルが 0 バイトのブロックで、索引を作り直せなくなった（core#121）。

1. 0 バイトのファイルしかないブロックを探す: `docker exec core-otel-lgtm-1 sh -c 'cd /data/tempo/blocks/single-tenant; for b in */; do [ -f "$b/meta.json" ] && [ ! -s "$b/meta.json" ] && echo "$b"; done'`
2. 見つかったブロックの中が、すべて 0 バイトであることを確かめてから、そのディレクトリだけを消す（`rm -rf /data/tempo/blocks/single-tenant/<ブロック>`）。ボリュームは消さない
3. 数分で索引が作り直される（`/data/tempo/blocks/single-tenant/index.json.gz` の時刻が新しくなる）。失敗の数が増えなくなり、古いトレースを trace id で引けることを確かめる

### AI の調べ方（Grafana の API。core#107）

AI は画面ではなく Grafana の API で、入口の数から trace id・ログまでたどる（ログインなし。`G=http://127.0.0.1:3002`）。ダッシュボードの数は、受け手が壊れていない（入口 · 異常の「届いていない」が 0）ことを前提に読む。欄はダッシュボードの上から（`dashboard.panels[]` の順）読めば、届いていない → Errors → Latency → Saturation の順になり、行の中はリクエストの流れの順（ページ → つながり → core → DB）になる。

1. 入口の欄の問い合わせを読む: `curl -s $G/api/dashboards/uid/entry-anomaly`（`dashboard.panels[].targets[]` の `datasource.uid` と `expr`。`$__range` は調べる範囲（例 `1h`）に、`$env` は `development`（テストを調べるなら `test`）に置き換える）
2. 同じ問い合わせを流す（数は時間の範囲の中の増え方で数える。テストのように短い間だけ出る系列は、終わって数分たつと消えるので、その時点の値を引く問い合わせでは見落とす。2026-11-07 に、終わったテストの studio → core のつながりを「記録されていない」と読み違えた）: Loki は `curl -s -G $G/api/datasources/proxy/uid/loki/loki/api/v1/query --data-urlencode 'query=<expr>'`、Prometheus は `.../uid/prometheus/api/v1/query`。数が 0 でなければ、詳細 · core（`detail-core`）の同じ行の欄で「どれが」（操作・投影・ポリシー）を引く
3. 実例の trace id を取る:
   - GraphQL の操作（遅い・errors）: exemplar（指標に付いた trace id の見本）を引く。`curl -s -G $G/api/datasources/proxy/uid/prometheus/api/v1/query_exemplars --data-urlencode 'query=traces_spanmetrics_latency_bucket{service="core", span_name="graphql mutation <操作>"}' --data-urlencode start=<UNIX 秒> --data-urlencode end=<UNIX 秒>` の `exemplars[].labels.traceID`（`value` が時間の秒。大きいものが遅い実例）。exemplar は全部のスパンには付かないので、無ければ Tempo を名前で探す（`.../uid/tempo/api/search --data-urlencode 'q={resource.service.name="core" && name="graphql mutation <操作>"}'`）
   - 投影・ポリシー・ERROR・WARN: ログの `trace_id`（`query_range` で `{service_name="core"} | subscriber_name="<名前>"` 等を引く）
4. トレースとログを読む: `curl -s $G/api/datasources/proxy/uid/tempo/api/traces/<trace id>`、同じ trace id のログは `{service_name=~"core|studio|game"} | trace_id="<trace id>"`

## 詳細 · core-db（重い SQL・遅い SQL と実行計画。core#83・core#106）

開発の core-db は PostgreSQL 自身に SQL の集計とログを取らせ、Grafana（上の otel-lgtm）で見る。開発の環境だけで、compose.test.yaml・リリース確認の環境には入れない。core は SQL の後ろに、そのときのスパンの traceparent をコメントで足す（`/*traceparent='00-…'*/`。OpenTelemetry の sqlcommenter と同じ形。internal/platform/rdb の tracecomment.go）。遅い SQL・実行計画のログに SQL の本文ごと残るので、遅い SQL から、それを出したリクエストのトレースへ移れる。

| 部品 | 役目 |
|---|---|
| core-db（compose.yaml の `command`・local/core-db/extensions.sql） | pg_stat_statements（SQL の形ごとの回数・時間の集計。core_studio・core_game それぞれ）、100ms 以上の SQL のログ（log_min_duration_statement）、その実行計画（auto_explain。JSON）を有効にする。ログは JSON の行で名前つきのボリューム（`diecardomain-core-db-log`）に書く |
| core（internal/platform/rdb の `GetExecutor`） | 返す口が、ctx のスパンの traceparent を SQL のコメントに足す。context を受け取らない口（`Exec` 等）と、スパンの無い SQL には足さない |
| otel-lgtm の中の Collector（足す設定は local/otel-lgtm/otelcol-core-db.yaml。compose.yaml の OTELCOL_EXTRA_ARGS で渡す） | ボリュームを読み取り専用で受け、JSON の行を読んで otel-lgtm の Loki に送る（`service_name="core-db"`。時間は `duration_ms`、種類は `kind`（`statement`・`execute <名前>`・`plan` 等。core の SQL は拡張問い合わせのため `execute <unnamed>` になり、`statement` は psql 等の単純な問い合わせだけ）、SQL は `sql`、実行計画は `plan`、SQL の形の番号は `query_id`）。SQL のコメントの traceparent をログの `trace_id`・`span_id` にする。`query_id` は元の行から数字のまま読む（JSON を読むと 64 ビットの整数の下の桁が丸まり、pg_stat_statements の queryid と合わなくなるため）。読んだ位置は otel-lgtm の /data に残し、作り直しても重ねて送らない |
| otel-lgtm（local/grafana） | provisioning のディレクトリにファイルで足したデータソース（`core-db core_studio`・`core-db core_game`）とダッシュボード「詳細 · core-db」 |

見方: http://localhost:3002 のダッシュボード「詳細 · core-db」。入口 · 異常の「遅い SQL」（core_studio・core_game の数）から移ってくる。行は 4 つのゴールデンシグナルの Errors・Latency・Traffic・Saturation。変数「DB（ログ）」で core_studio・core_game・テスト（テストごとの DB `test_*` とテンプレート）を絞り、「DB（重い SQL）」で pg_stat_statements を読む DB を選ぶ。

| 行 | 欄 | 見ること |
|---|---|---|
| Errors | ERROR のログ | core-db の ERROR・FATAL・PANIC のログ（SQL のエラー・接続の失敗など） |
| Latency | 遅い SQL（SQL の形ごと） | 100ms 以上かかった SQL を、SQL の形（`query_id`）ごとにまとめた回数・最大・95 パーセンタイル。回数が多ければいつも遅い、1 回だけなら一時的。SQL は core が足したコメントを外したもの。テストの DB はテストごとに名前が違うので「テスト」にまとめる。SQL の形の番号から、その SQL の 1 件ずつの遅い SQL・実行計画を Loki で見られる |
| Latency | 遅い SQL（1 件ずつ） | 新しい順。`trace_id` から、その SQL を出したリクエストのトレースを Tempo で開ける（core が足す前の SQL と、core 以外（Grafana・道具）の SQL は「―」） |
| Latency | 実行計画 | auto_explain の計画（JSON。`Query Text` に SQL）。1 行目は時間・DB・`query_id`・`trace_id` |
| Traffic | 重い SQL（pg_stat_statements） | 起動してからの累計の回数・合計・平均・最大・行数（合計の多い順）。リセットは `SELECT pg_stat_statements_reset()`。SQL の形の番号は遅い SQL のログの `query_id` と同じで、そこから実行計画を Loki で見られる（番号は文字で読む。Grafana は 64 ビットの整数を丸めるため） |

- どの欄も、テストの DB の作成・削除（`CREATE DATABASE`・`DROP DATABASE`）と、Grafana・マイグレーションがシステムの表を読む SQL（pg_stat_statements・information_schema・pg_catalog）は外す（アプリの SQL を見るため）
- 閾値は compose.yaml の core-db の `log_min_duration_statement`・`auto_explain.log_min_duration`（100ms）。調べるときに下げる（反映は core-db の作り直し）
- 起動の設定は、次の `make up` で core-db のコンテナが作り直されて効く（docker compose は名前の無いボリュームを引き継ぐので、データは消えない）。拡張を作る初期化の SQL（local/core-db/extensions.sql）は新しい DB でしか流れないので、すでにある DB には `docker exec core-core-db-1 psql -U core_user -d core_studio -f /docker-entrypoint-initdb.d/extensions.sql` で手で流す（`make down` で DB を作り直したときは自動で流れる。そのときは `make seed-master`・`make publish-master` で見本のマスタを入れ直す）。ログのボリュームは `make down` では残り、`make clean` で消える
- PostgreSQL のログは標準エラーに出なくなるので、`docker logs core-core-db-1` には出ない（Grafana か、ボリュームのファイルで見る）

## 詳細 · core（core#84・core#107）

http://localhost:3002 のダッシュボード「詳細 · core」。core を詳しく調べる。入口 · 異常の Errors・Latency の欄から移ってくる。行は 4 つのゴールデンシグナルの Errors・Latency・Traffic・Saturation。テストや操作の後に遅いもの・失敗したものを探す使い方なので、時系列のグラフではなく、時間の範囲の中の値の表（遅い順・多い順）にしている。表の行の名前を押すと、GraphQL の操作は Tempo のその操作のトレースの検索、投影・ポリシーは Loki のその処理のログに移る。ダッシュボードは local/grafana/dashboards に JSON を置けば、otel-lgtm が読み込む（provisioning。local/grafana/provisioning/dashboards/diecardomain.yaml）。名前・uid・タグの付け方は「入口のダッシュボード」の節。

| 行 | 欄 | 元のデータ | 見ること |
|---|---|---|---|
| Errors | HTTP 5xx | core の SERVER のスパンの `http_response_status_code` | 5xx を返した入口（`POST /studio/graphql` 等）と番号。DB に届かない等で、GraphQL の処理の前に失敗したもの（core#124） |
| Errors | GraphQL の errors | 操作のスパンのエラーの印（`status_code="STATUS_CODE_ERROR"`。Prometheus の `traces_spanmetrics_calls_total`） | 応答の errors に入った操作。GraphQL は HTTP 200 のまま errors で知らせるので、HTTP の番号とは別に数える。想定内のもの（名前の重複等）は結果の型で返すので入らない |
| Errors | 投影・ポリシーの失敗 | core の処理のログ（Loki）の `result="failure"` の数 | 失敗した投影・ポリシー。理由は、その処理のログか、同じ時刻の ERROR・WARN のログで見る |
| Errors | ERROR・WARN のログ | core のログ（Loki）の `detected_level` | 新しい順のログ。開くと trace_id からトレースに移れる |
| Latency | GraphQL の操作の時間 | トレースから Tempo が作る指標（`traces_spanmetrics_latency_bucket`）の 95 パーセンタイルと、最大の目安（時間の区切りの上限で、正確な最大ではない） | 遅い操作。0.5 秒で黄色、1 秒で赤 |
| Latency | 投影・ポリシーの遅れと処理の時間 | 処理のログの `lag_ms`（発生から処理が終わるまで）の 95 パーセンタイル・最大と、`duration_ms`（処理そのもの）の 95 パーセンタイル | 遅れの大きい投影・ポリシー。テストが read model を待ちきれない原因になりうる。遅れが大きく処理の時間が小さければ、処理の前に待っている。遅れは 1 秒で黄色、5 秒で赤 |
| Traffic | GraphQL の操作の呼び出しの数・投影・ポリシーの処理の数 | `traces_spanmetrics_calls_total`・処理のログの数 | 多い操作・処理 |

- 閾値（遅れの 1 秒・5 秒、GraphQL の 0.5 秒・1 秒）は、2026-11-07 に測った値から決めた（遅れの 95 パーセンタイルは 75ms、テストが重なったときの最大が 2.5 秒。GraphQL は全体の 95 パーセンタイルが 38ms、一番遅い操作で 0.33 秒）
- 入口 · 異常の「Errors」の行（ERROR・WARN のログはサービスごと、投影・ポリシーの失敗、GraphQL の errors、core の HTTP 5xx）と「Latency」の行（投影・ポリシーの最大の遅れ、遅い GraphQL の操作の上位 5）も、同じデータから数える。WARN はすぐ直すものとは限らないので黄色
- テスト用の環境の分は、変数「環境」で test を選ぶと見える（例: studio のテスト用の環境の core が game-envoy の JWKS を取りに行けない ERROR。game を起動しないので想定どおり）

## 詳細 · studio・game（core#109）

http://localhost:3002 のダッシュボード「詳細 · studio・game」。studio・game の画面を詳しく調べる（上の変数「画面」で切り替える）。入口 · 異常のページの HTTP 5xx・遅いページの欄から移ってくる。行は 4 つのゴールデンシグナルの Errors・Latency・Traffic（Saturation は、入口 · 正常の「Saturation」の行のプロセスの名前 next-server で見る。core#119）。表の行の名前から、そのページ・呼び出しのトレースを Tempo で探せる（エラーの表からは、5xx・失敗したトレースだけ）。

| 行 | 欄 | 元のデータ | 見ること |
|---|---|---|---|
| Errors | ページの HTTP 5xx | ページ（SERVER のスパンのうち、経路の付いた名前 `RSC GET /cards` 等）の HTTP の番号（`traces_spanmetrics_calls_total` の `http_response_status_code`） | 5xx を返したページと番号（Server Action の失敗等）。理由は同じ時刻の ERROR・WARN のログか、トレース。描画の中で失敗してエラーの画面を出したときは 200 で返るので入らず、次の欄に出る |
| Errors | ページの描画のエラー（HTTP 200） | 描画のスパン（`render route (app) <ページ>`）のエラーの印 | 描画が失敗してエラーの画面を出したページ。理由は、同じトレースの core の呼び出し・ログインの確かめ（/token）のスパンか、ERROR・WARN のログ（core#124） |
| Errors | core の呼び出しの HTTP 5xx・応答なし | /graphql への fetch（CLIENT のスパン）のエラーの印のうち、HTTP 5xx か番号の無いもの | core が 5xx を返した（HTTP の欄に番号）・core に届かない（「応答なし」）呼び出し。core の側の 5xx は詳細 · core |
| Errors | ERROR・WARN のログ | 選んだ画面のログ（Loki） | 新しい順。開くと trace_id からトレースに移れる |
| Latency | ページの時間 | ページの時間の 95 パーセンタイルと回数 | 遅いページ。0.5 秒で黄色、1 秒で赤。開発の環境（next dev）は、初めて開いたページを組み立てる時間も入るので遅く出やすい |
| Latency | core の呼び出しの時間 | /graphql への fetch の時間の 95 パーセンタイル（間の envoy を含む） | ページが遅いとき、ここも遅ければ core の側（詳細 · core の GraphQL の操作の時間）を見る |
| Traffic | ページの回数 | ページ・HTTP の番号ごとの回数 | よく開かれるページと、4xx 等の番号。`GET /api/auth/[...all]` には healthcheck（/api/auth/ok）も入る |

- HTTP の番号は、Tempo の設定（local/otel-lgtm/tempo-config.yaml）でスパンの属性から作るラベル `http_response_status_code`。studio・game（@vercel/otel）は古い名前の `http.status_code`、core（otelhttp）は今の名前の `http.response.status_code` で付けるので、`dimension_mappings` で 1 つにまとめる（core#124）。Tempo でトレースを探すときは、属性の名前がサービスで違う（`span.http.status_code>=500`・`span.http.response.status_code>=500`）
- 経路の無い名前の SERVER のスパン（`GET`・`RSC GET`）は数えない。同じリクエストの外側のスパンで、数えると重なるため
- core の呼び出しを /graphql に絞るのは、開発のサーバー（next dev）が npm の版を確かめに行く fetch（CLIENT のスパン）も出すため
- 認証（better-auth）の時間の欄は置かない。遅ければページの時間とトレースに出るため（2026-11-07 オーナーと見直し）

## core のトレースとログ（OpenTelemetry。core#75）

core は、HTTP の呼び出し・GraphQL の操作とリゾルバー・投影とポリシーの処理のスパンと、ログを、上の受け手へ送る。初期化は cmd/app の `run`（`internal/platform/telemetry` の `Setup`）、終了は `serve` のあとに送り切る（`shutdownTimeout` の中の `telemetryFlushTimeout`）。

| 環境変数 | 意味 |
|---|---|
| `OTEL_EXPORTER_OTLP_ENDPOINT` | 送り先（開発・テストの compose は `http://host.docker.internal:4318`）。**無ければ送り出しを作らず、標準出力のログだけ**（何も送らず、何も待たない。結合テストは設定しないのでこの形で動く） |
| `OTEL_EXPORTER_OTLP_PROTOCOL` | `http/protobuf` を設定する。送り出しは HTTP だけで、この値で gRPC には切り替わらない |
| `OTEL_SERVICE_NAME` | サービス名（core は `core`）。`OTEL_RESOURCE_ATTRIBUTES`・信号ごとの送り先（`OTEL_EXPORTER_OTLP_TRACES_ENDPOINT` 等）も SDK が読む |

- これらは platform/config の「環境変数はすべて必須」の例外（任意。config に読み込まず SDK が読む）。受け手が止まっていても core は普通に動き、届かない内部の誤りは WARN で 1 分に 1 回までしか出さない（ERROR にしない。結合テストは ERROR のログで全体を失敗にするため）
- 引き継ぎは W3C の TraceContext（`traceparent`）だけ。受けた `traceparent` の子としてスパンを作る。`/health` はスパンにしない
- スパン: HTTP（`internal/platform/telemetry` の `HTTP`。`wiring.Start` が返す入口の外側）、GraphQL の操作とリゾルバー（`internal/platform/gqltrace`。studio・game の handler が `srv.Use` する。単純なフィールドは作らない）、投影とポリシーの処理（`internal/eventdriven`。下の「追い方」。core#85）
- ログ: 標準出力の JSON に、スパンの中で出したログ（`slog.InfoContext(ctx, ...)` 等）へ `trace_id`・`span_id` を足し、同じログを OpenTelemetry のログとして Loki にも送る。`ctx` を渡さない `slog.Info` にはトレースの情報が付かない
- 追い方: Grafana の Explore で Loki から `{service_name="core"} |= "event saved"` のように探し、ログの `trace_id` で Tempo のトレースを開く。投影・ポリシーの処理のログ（`eventdriven: event processed`）は、イベントを受け取った別の流れだが、保存したときのトレースを `domain_events.traceparent`（W3C の traceparent。保存のときに ctx から書く。トレースが無ければ NULL。payload には入れない）に残しており、その `trace_id`（と保存のスパンの `span_id`）が付く。同じ `trace_id` で Loki から保存のログと処理のログが並ぶ。処理のログの `trace_id` は、投影のスパンのトレースではなく、保存したときのトレースのまま（投影のトレースの `trace_id` にすると、Loki で元の `trace_id` 1 つで引けなくなるため）。投影を作り直すと、昔のイベントの `trace_id` の処理のログが出る。トレースが無いイベント（初期データ等）の処理のログは `trace_id` を持たず、`event_id` で保存のログとつなぐ
- 処理のスパン（元のトレースがあるイベントの処理だけ。seed-master・起動時の作成など、トレースが無いイベントはスパンにしない）:
  - ポリシー: `policy <購読者の名前>`。イベントごとに、保存したときのトレースの子（元のトレースを開くと、保存のスパンの下に並ぶ）。属性は `subscriber_kind`・`subscriber_name`・`entity_type`・`entity_id`・`event_id`・`aggregate_version`・`event_type`（処理のログと同じ名前）。失敗はスパンの誤りとして残る
  - 投影: `projection <購読者の名前>`。いつも新しいトレース（件数で形を変えない）で、新しく反映したイベントの元のトレースすべてへリンクを張る。属性は `subscriber_kind`・`subscriber_name`・`entity_type`・`entity_id`・`aggregate_version`（作り直した後の版）・`event_ids`（新しく反映したイベントの `event_id` の一覧）
  - 探し方（Grafana の Explore で Tempo）: 元のトレース → 投影は TraceQL の `{ link:traceID = "<trace id>" }`。投影 → 元は、投影のスパンの詳細に出るリンクをたどる。名前・属性でも探せる（`{ name = "projection boards" }`、`{ span.event_id = 95 }`、`{ span.entity_id = 12 && span.subscriber_kind = "policy" }`。属性の名前は処理のログと同じなので、ログの値をそのまま使える）。送った直後の検索では、数十秒は出ないことがある

## 盤面ごとの負荷を測る（tools/matchbench。core#207）

開発の core_game に写したマスタ（`make seed-master`・`make publish-master` 済み）から、本番の対戦と同じ写し方（`MatchStartHandler.StartCommand`）で全員 NPC の対戦を作り、DB に保存せずに最後まで回して、盤面ごとの負荷を数える。画面の描画は game の README の「盤面ごとの負荷を測る」。

```sh
docker compose exec core go run ./tools/matchbench -games 20 -workers 4
# 盤面を絞る・重い手を書き出す・CPU のプロファイル
docker compose exec core go run ./tools/matchbench -boards 格子の盤 -slow 3s -cpuprofile /tmp/grid.prof
docker compose exec core sh -c 'go build -o /tmp/matchbench ./tools/matchbench && go tool pprof -top -cum /tmp/matchbench /tmp/grid.prof'
```

- 出すもの: 1 戦の時間・1 戦のイベントの数・NPC の 1 手の時間（平均・95%・最大。分かれ道の手・振る前の手・ほかに分けて）・画面のルート選択の query（止まれるマス `Match.pathStops`・止まるマスごとの最初の `matchPathCourse`）の時間
- 席は `-avatar`（既定 ゴリガン。割り当てたデッキを席の順に交互に使う）と `-mindsets`（既定 バランス・侵略型・育成型・バランス）。盤面は `-boards`（既定 チュートリアル・近道のある輪・見本の周回ボード・格子の盤）
- 測るたびに機械の負荷で値が揺れる。比べるときは同じ回数・同じ同時の数で、ほかの重い処理を止めて流す
- 2026-11-25 の値（各 20 戦・4 席。core#207）:

| 盤面 | 1 戦 | イベント/戦 | NPC の 1 手 平均 / 95% / 最大 | 止まれるマス 最大 | 狭めたルート 最大 |
|---|---|---|---|---|---|
| チュートリアル | 1.7 秒 | 871 | 5ms / 30ms / 0.2 秒 | 3ms | 3ms |
| 近道のある輪 | 4.0 秒 | 999 | 10ms / 52ms / 0.5 秒 | 7ms | 6ms |
| 見本の周回ボード | 9.1 秒 | 809 | 26ms / 134ms / 1.2 秒 | 20ms | 49ms |
| 格子の盤 | 53 秒 | 1279 | 76ms / 392ms / 8.6 秒 | 109ms | 147ms |

## 他プロジェクトとの統合

`make up` すると共有ネットワーク `diecardomain-game`（game 用）と `diecardomain-studio`（studio 用）の両方に参加する（無ければ作成する）。
game / studio はそれぞれのネットワーク経由で `http://core:3333` に接続する。ネットワークを分けるのは、game が乗っ取られても studio に内部から届く経路そのものを無くすため（core#45）。core-db は参加しない。

## studio 用の GraphQL（/studio/graphql）

スキーマは `internal/service/studio/presentation/graphql/*.graphqls`（studio はこのファイルを参照する）。

- **認証**: すべての呼び出しに、studio（better-auth の jwt プラグイン）の JWT を `Authorization: Bearer <JWT>` で付ける。無い・不正なら 401（`extensions.code: UNAUTHENTICATED`。理由は返さない）。ネットワークの位置（内部からの呼び出しか）は信じない（game からも core に直接届くため）
- **検証**: 署名（EdDSA に固定。none・HMAC への差し替えを受け付けない）・`iss`・`aud`・期限。JWKS は studio-envoy を通して取る
- **JWKS の取り直し**: 1 時間ごとと、知らない kid の JWT が来たとき（1 秒に 1 回まで。同時に来た JWT は順に待って、それぞれ取り直す。keyfunc の既定の 5 分に 1 回では、新しい鍵の JWT が同時に来ると 1 つ以外が 401 になるため。core#51）。起動時に studio が動いていなくても core は起動する（最初の JWT が来たときに取り直す）
- **studio の secret が漏れたとき**: studio の手順で jwks を作り直したら、core を再起動して古い鍵をすぐに捨てる（再起動しなくても 1 時間以内の取り直しで消える）
- POST だけを受け付ける（ミューテーションを GET で実行させる CSRF を防ぐため）
- **オペレーターの特定と紐づけ**: JWT の (iss, sub) に紐づいたオペレーターを、認可で使えるように context に載せる。まだ紐づいていなければ、JWT の確認済みのメールアドレス（`email`・`email_verified`。studio が JWT に入れる）で、登録済み・未紐づけのオペレーターを探して紐づける（初めてのログイン）。紐づけた後は (iss, sub) だけで識別し、メールアドレスは使わない。確認していないメールアドレスでは紐づけない（他人のメールアドレスでサインアップしても、オペレーターになれないように）
- JWT が正しければ、オペレーターに紐づかなくても入口では拒否しない。オペレーターかどうか・権限は、操作ごとに認可で判定し、各操作の結果の型（`ForbiddenError`）で返す

| 環境変数 | 内容 |
|---|---|
| `STUDIO_DB_DSN` / `GAME_DB_DSN` | studio 用・game 用の DB の接続先（開発・テストは同じ core-db の core_studio・core_game。別のサーバーにしてもよい） |
| `STUDIO_JWKS_URL` | studio の JWKS（開発・テストは `http://studio-envoy:10000/api/auth/jwks`） |
| `STUDIO_JWT_ISSUER` / `STUDIO_JWT_AUDIENCE` | studio の `JWT_ISSUER` / `JWT_AUDIENCE` と一致させる（`diecardomain-studio` / `diecardomain-core`） |
| `GAME_JWKS_URL` | game の JWKS（開発・テストは `http://game-envoy:10000/api/auth/jwks`） |
| `GAME_JWT_ISSUER` / `GAME_JWT_AUDIENCE` | game の `JWT_ISSUER` / `JWT_AUDIENCE` と一致させる（`diecardomain-game` / `diecardomain-core`） |
| `STUDIO_INITIAL_OPERATOR_EMAIL` | 初期オペレーターのメールアドレス（開発・テストは `operator@example.com`）。オペレーターが 1 人もいないときだけ、起動時に登録する。本人がこのアドレスで studio にサインアップし、確認してログインすると紐づく。2 回目以降の起動では、変えても何もしない |
| `EVENT_POLL_INTERVAL_MS` | イベントの購読者（投影・ポリシー）が、新しいイベントをやることの表から拾う間隔（ミリ秒の正の整数。core#198）。保存したイベントが処理されるまで、最大でこの分だけ遅れる。本番・開発は `500`、E2E（compose.test.yaml）は `50` |

どれも必須で、未設定なら起動しない（既定値で動くと、別の発行元の JWT を受け付ける等の設定の誤りに気づけないため）。開発用のコンテナには、テストが使う `TEST_DB_DSN`（core_test）も渡している（core は使わない。テストが開発の core の DB に触らないよう分ける）。

| 操作 | 内容 |
|---|---|
| `registerCreature` | Creature を名前で登録し、登録後の状態（公開用の ID・名前）を返す。結果は `RegisterCreatureSuccess` / `ValidationErrors`（名前が空・50 文字を超える）/ `CardNameAlreadyInUseError` / `ForbiddenError` |
| `registerItem` | Item を名前で登録し、登録後の状態（公開用の ID・名前）を返す。結果は `RegisterItemSuccess` / `ValidationErrors`（名前が空・50 文字を超える）/ `CardNameAlreadyInUseError` / `ForbiddenError` |
| `registerSpell` | Spell を名前で登録し、登録後の状態（公開用の ID・名前）を返す。結果は `RegisterSpellSuccess` / `ValidationErrors`（名前が空・50 文字を超える）/ `CardNameAlreadyInUseError` / `ForbiddenError` |
| `publishCard` | カード（Creature・Item・Spell のどれか。公開用の ID で指す）を公開中にする。準備中・使用不可から移れ、公開中にもう一度しても変わらない（revision も進まない）。結果は `PublishCardSuccess`（id・新しい revision）/ `CardNotFoundError` / `RevisionConflictError` / `InvalidCardStatusTransitionError` / `ForbiddenError` |
| `retireCard` | カードを使用不可にする。公開中から移れ、使用不可にもう一度しても変わらない。準備中からはできない。結果は `RetireCardSuccess` / `CardNotFoundError` / `RevisionConflictError` / `InvalidCardStatusTransitionError` / `ForbiddenError` |
| `card`（クエリ） | カードの詳細（公開用の ID で指す。名前・状態・コスト・希少度・revision 等。`Creature` は属性・攻撃力・体力も。種類は `__typename`）。結果は `Creature` / `Item` / `Spell` / `CardNotFoundError`（カードでない ID も）/ `ForbiddenError` |
| `renameCard` | カードの名前を変える（どの状態のカードでも。公開中・使用不可のカードは、次の `make publish-master` で game の表示名も変わる。core#223）。同じ名前なら変わらない。名前の変更は性能・状態の変更と衝突せず、互いの revision を古くしない。結果は `RenameCardSuccess`（id・新しい revision）/ `ValidationErrors`（名前が空・50 文字を超える）/ `CardNameAlreadyInUseError` / `CardNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `changeCardCost` | カードのコスト（0 以上）を変える。どの状態のカードでも変えられる（ライフサイクルの状態はほかの情報と依存させない。2026-12-11 オーナー。core#223）。同じ値なら変わらない（revision も進まない）。結果は `ChangeCardCostSuccess`（id・新しい revision）/ `ValidationErrors`（`FieldTooSmall`）/ `CardNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `changeCardRarity` | カードの希少度（`NORMAL`・`STRANGE`・`RARE`・`EXTRA`）を変える。結果は `ChangeCardRaritySuccess` / `CardNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `changeCreatureElements` | クリーチャーの属性（`FIRE`・`EARTH`・`WATER`・`WIND`・`NEUTRAL`。`NEUTRAL` は単独、それ以外は 1〜4 つで重複なし）を変える。同じ集合なら変わらない。結果は `ChangeCreatureElementsSuccess` / `ValidationErrors`（`FieldRequired`・`FieldInvalidFormat`。項目は `elements`）/ `CardNotFoundError`（クリーチャーでない ID も）/ `RevisionConflictError` / `ForbiddenError` |
| `changeCreatureStats` | クリーチャーの攻撃力（0 以上）と体力（1 以上）を一緒に変える。どちらも同じ値なら変わらない。結果は `ChangeCreatureStatsSuccess` / `ValidationErrors`（`FieldTooSmall`。項目は `attack`・`hitPoints`）/ `CardNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `presetDecks`（クエリ） | プリセットデッキの一覧（名前の順。`filter.nameContains`・`filter.statuses` で絞り込み、`first`・`after` でページ分け）。結果は `PresetDeckConnection` / `ValidationErrors` / `ForbiddenError` |
| `presetDeck`（クエリ） | プリセットデッキの詳細（公開用の ID で指す。名前・状態・カードと枚数・合計・revision 等）。結果は `PresetDeck` / `PresetDeckNotFoundError` / `ForbiddenError` |
| `registerPresetDeck` | プリセットデッキを名前だけで登録する（空のカードで、準備中）。結果は `RegisterPresetDeckSuccess`（id・revision）/ `ValidationErrors` / `PresetDeckNameAlreadyInUseError` / `ForbiddenError` |
| `renamePresetDeck` | プリセットデッキの名前を変える（どの状態でも。core#223）。結果は `RenamePresetDeckSuccess`（id・新しい revision）/ `ValidationErrors` / `PresetDeckNotFoundError` / `PresetDeckNameAlreadyInUseError` / `RevisionConflictError` / `ForbiddenError` |
| `setPresetDeckCardCounts` | プリセットデッキのカードの枚数を変える（どの状態でも、どの状態のカードでも入れられる。公開の条件は使うとき・選ぶときに確かめる。core#223。一覧のどれか 1 つでも誤りがあれば何も変えない）。結果は `SetPresetDeckCardCountsSuccess` / `ValidationErrors` / `PresetDeckNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `deletePresetDeck` | 準備中のプリセットデッキを削除する（名前はほかのプリセットデッキが使えるようになる）。結果は `DeletePresetDeckSuccess`（id）/ `PresetDeckNotFoundError` / `PresetDeckNotDraftError` / `RevisionConflictError` / `ForbiddenError` |
| `publishPresetDeck` | プリセットデッキを公開中にする（準備中・使用不可から。すでに公開中なら変わらない。公開中の数に上限は無い。どれを解放するかはスターターセットが決める）。公開の条件（合計・入っているカードが使えるか）は公開のときに確かめず、使うとき・選ぶとき（スターターセット・NPC のアバター・対戦の開始等。後の Step）に確かめる（core#223）。結果は `PublishPresetDeckSuccess` / `PresetDeckNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `retirePresetDeck` | プリセットデッキを使用不可にする（公開中から。すでに使用不可なら変わらない。新しいプレイヤーには解放しない）。結果は `RetirePresetDeckSuccess` / `PresetDeckNotFoundError` / `InvalidPresetDeckStatusTransitionError` / `RevisionConflictError` / `ForbiddenError` |
| `starterSets`（クエリ） | スターターセットの一覧（名前の順。`filter.nameContains`・`filter.statuses` で絞り込み、`first`・`after` でページ分け）。結果は `StarterSetConnection` / `ValidationErrors` / `ForbiddenError` |
| `starterSet`（クエリ） | スターターセットの詳細（公開用の ID で指す。名前・状態・解放するプリセットデッキ `unlockPresetDecks` と解放するボード `unlockBoards`・解放する NPC のアバター `unlockNpcAvatars`（いずれも名前・状態つき。割り当てた順）・revision 等）。結果は `StarterSet` / `StarterSetNotFoundError` / `ForbiddenError` |
| `registerStarterSet` | スターターセットを名前だけで登録する（解放するプリセットデッキも解放するボードも空の準備中。名前は 20 文字まで）。結果は `RegisterStarterSetSuccess`（id・revision）/ `ValidationErrors` / `StarterSetNameAlreadyInUseError` / `ForbiddenError` |
| `renameStarterSet` | スターターセットの名前を変える（どの状態でも。core#227）。結果は `RenameStarterSetSuccess` / `ValidationErrors` / `StarterSetNotFoundError` / `StarterSetNameAlreadyInUseError` / `RevisionConflictError` / `ForbiddenError` |
| `setStarterSetUnlockPresetDecks` | スターターセットの解放するプリセットデッキを、渡したプリセットデッキの公開 ID の一覧（`unlockPresetDeckIds`。順がそのまま解放する順）に置き換える（どの状態でも。0 件でもよい。core#227）。外すのも同じ操作で、同じ集まりなら revision も進まない。新しく入れるのは公開中のものだけで、デッキの中身は確かめない。今あるデッキは使用不可になっていてもそのまま残せる。誤りは `ValidationErrors`（項目 `unlockPresetDeckIds.<番号>`: 重複 `FieldDuplicated`・存在しない `FieldNotFound`・新しく入れる公開中でないもの `FieldUnavailable`）。結果は `SetStarterSetUnlockPresetDecksSuccess` / `ValidationErrors` / `StarterSetNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `setStarterSetUnlockBoards` | スターターセットの解放するボードを、渡したボードの公開 ID の一覧（`unlockBoardIds`。順が解放する順）に置き換える。ほかは `setStarterSetUnlockPresetDecks` と同じ（項目 `unlockBoardIds.<番号>`）。解放するプリセットデッキの割り当てとは衝突せず、互いの revision を古くしない。結果は `SetStarterSetUnlockBoardsSuccess` / `ValidationErrors` / `StarterSetNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `setStarterSetUnlockNpcAvatars` | スターターセットの解放する NPC のアバターを、渡した NPC のアバターの公開 ID の一覧（`unlockNpcAvatarIds`。順が解放する順）に置き換える。ほかは `setStarterSetUnlockBoards` と同じ（項目 `unlockNpcAvatarIds.<番号>`。新しく入れるのは公開中の NPC のアバターだけ）。結果は `SetStarterSetUnlockNpcAvatarsSuccess` / `ValidationErrors` / `StarterSetNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `deleteStarterSet` | 準備中のスターターセットを削除する（名前はほかのスターターセットが使えるようになる）。結果は `DeleteStarterSetSuccess`（id）/ `StarterSetNotFoundError` / `StarterSetNotDraftError` / `RevisionConflictError` / `ForbiddenError` |
| `publishStarterSet` | スターターセットを公開中にする（準備中・使用不可から。すでに公開中なら変わらない）。中身の条件は無い（解放するプリセットデッキが 0 件でも公開できる。配れるかは game が配布を始めるときに確かめる。core#227）。公開中は同時に 1 つだけで、2 つ目は `StarterSetLimitReachedError`（`max` を持つ）。結果は `PublishStarterSetSuccess` / `StarterSetNotFoundError` / `StarterSetLimitReachedError` / `RevisionConflictError` / `ForbiddenError` |
| `retireStarterSet` | スターターセットを使用不可にする（公開中から。すでに使用不可なら変わらない。公開中の枠が空くので、別のセットを公開できる）。結果は `RetireStarterSetSuccess` / `StarterSetNotFoundError` / `InvalidStarterSetStatusTransitionError` / `RevisionConflictError` / `ForbiddenError` |
| `gameRules`（クエリ） | ゲーム全体のルールの一覧（名前の正規化 → 公開 ID の順。`first`・`after` でページ分け）。結果は `GameRuleConnection` / `ValidationErrors`（`first`・`after` の誤り）/ `ForbiddenError` |
| `gameRule`（クエリ） | ゲーム全体のルールの詳細（公開用の ID で指す。名前・revision・プレイヤーの spec `playerSpec`（`maxDecks`・`maxAvatars`）・対戦の spec `matchSpec`（デッキの合計 `totalCardCount`・同じカードの枚数 `maxCardDuplicates`・参加人数の範囲・手札など 16 項目））。結果は `GameRule` / `GameRuleNotFoundError` / `ForbiddenError` |
| `registerGameRule` | ゲーム全体のルールを名前（前後の空白を除いて 1〜20 文字。ルールどうしで一意）だけで登録する（spec は既定の値で始まり、登録のイベントが明示して持つ。2026-12-12 オーナー。core#223）。結果は `RegisterGameRuleSuccess`（id・revision）/ `ValidationErrors`（名前は `FieldRequired`・`FieldTooLong`）/ `GameRuleNameAlreadyInUseError` / `ForbiddenError` |
| `changeGameRulePlayerSpec` | ルールのプレイヤーの spec（`maxDecks`・`maxAvatars`。どれも 1 以上）を、変えた後の全体で置き換える。同じ値なら変わらない（revision も進まない）。対戦の spec の変更とは衝突せず、互いの revision を古くしない。結果は `ChangeGameRulePlayerSpecSuccess`（id・新しい revision）/ `ValidationErrors`（`FieldTooSmall`）/ `GameRuleNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `changeGameRuleMatchSpec` | ルールの対戦の spec（16 項目）を、変えた後の全体で置き換える。値はどれも 1 以上で、一覧（`rewardCardsByRank` 等）は 1 つ以上。誤りは `ValidationErrors`（値は `FieldTooSmall`（一覧の要素は `chainMultipliers.N`）、空の一覧は `FieldRequired`。これらが無いときだけ、`maxPlayers` が `minPlayers` より小さい `FieldLessThan`、`startingHandCards` が `maxHandCards`・`totalCardCount` より大きい `FieldGreaterThan`（`than` に相手の項目））。ほかは `changeGameRulePlayerSpec` と同じ。結果は `ChangeGameRuleMatchSpecSuccess` / `ValidationErrors` / `GameRuleNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `studioRules`（クエリ） | studio でマスタを作るときの決まりの一覧（`gameRules` と同じ並びとページ分け）。結果は `StudioRuleConnection` / `ValidationErrors` / `ForbiddenError` |
| `studioRule`（クエリ） | studio でマスタを作るときの決まりの詳細（名前・revision・ボードの spec `boardSpec`（幅・高さの下限 `minSize`・上限 `maxSize`。画面が入力の時点で範囲の外を止めるために読む））。結果は `StudioRule` / `StudioRuleNotFoundError` / `ForbiddenError` |
| `registerStudioRule` | studio でマスタを作るときの決まりを名前（`registerGameRule` と同じ決まり。`game_rules` とは別の名簿）だけで登録する。結果は `RegisterStudioRuleSuccess`（id・revision）/ `ValidationErrors` / `StudioRuleNameAlreadyInUseError` / `ForbiddenError` |
| `changeStudioRuleBoardSpec` | ボードの spec（`minSize`・`maxSize`）を変えた後の全体で置き換える。誤りは `ValidationErrors`（1 以上の `FieldTooSmall`、それが無いときだけ `maxSize` が `minSize` より小さい `FieldLessThan`）。結果は `ChangeStudioRuleBoardSpecSuccess`（id・新しい revision）/ `ValidationErrors` / `StudioRuleNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `boards`（クエリ） | ボードの一覧（名前の順。`filter.nameContains`・`filter.statuses` で絞り込み、`first`・`after` でページ分け。各要素がマスとつながり・対も持つ）。結果は `BoardsConnection` / `ValidationErrors` / `ForbiddenError` |
| `board`（クエリ） | ボードの詳細（公開用の ID で指す。名前・状態・形・幅と高さ・既定のルール `defaultRules`・マスの数 `tileCounts`（土地の合計・拠点・チェックポイント・属性ごとの土地の数・転送円・橋・聖堂・ほこら・占い館・カード屋の数。投影のときに数える）・公開の条件を満たさない理由 `publishProblems`（`BaseCountProblem`・`NoCheckpointProblem`・`UnreachableTilesProblem`・`UnpairedTilesProblem` を `__typename` で見分け、座標を持つ理由は `positions` を持つ。空なら満たす。投影のときに計算するので、保存のたびに読んで分かる。公開の操作は確かめないので、状態によらずレイアウトから計算した結果を返す。core#226）・マス・つながり・対 `pairs`（転送円どうし・橋どうし。a → b の順）・revision 等）。結果は `Board` / `BoardNotFoundError` / `ForbiddenError` |
| `checkBoardLayout`（クエリ） | ボードのレイアウト（幅・高さ・マス・つながり・対の全体。`changeBoardLayout` の入力から id・revision を除いたもの）を、保存せずに判定する。ボードを指さず、何も保存せず、イベントも作らない（revision も使わない）。入力の誤りは `changeBoardLayout` と同じ決まり・同じ項目のパスの `ValidationErrors`（`newLayout` を共有し、決まりを 2 か所に書かない）。誤りが無ければ、`Board.publishProblems` と同じ判定（`CheckReadiness`）の公開の条件を満たさない理由 `publishProblems`（同じ型・順。空なら満たす）。権限は保存と同じ（紐づいたオペレーターだけ）。結果は `CheckBoardLayoutSuccess` / `ValidationErrors` / `ForbiddenError`。画面が保存の前に、公開の条件を満たすかを見せるために使う |
| `registerBoard` | ボードを名前だけで登録する（四角形で、大きさは 8×8 を `studio_rules` の範囲に収めた値。マスもつながりも無い準備中。既定のルールは登録の直後の値: 目標の魔力 8000・開始時の魔力 600・周回のボーナス 300・チェックポイントのボーナス 100・ラウンドの上限 30・サイコロの目 1〜6・土地の基本の値 100・周回のボーナス（領地 1 つあたり）20）。結果は `RegisterBoardSuccess`（id・revision）/ `ValidationErrors` / `BoardNameAlreadyInUseError` / `ForbiddenError` |
| `renameBoard` | ボードの名前を変える（どの状態でも。core#226）。結果は `RenameBoardSuccess` / `ValidationErrors` / `BoardNotFoundError` / `BoardNameAlreadyInUseError` / `RevisionConflictError` / `ForbiddenError` |
| `changeBoardLayout` | ボードのレイアウト（幅・高さ・マス・つながり・対の全体）を変える（どの状態でも。core#226）。前との差分は core が計算し、変わらなければ revision も進まない。幅・高さの範囲は `studio_rules`（`studioRule.board`）の値で、範囲の外は `FieldOutOfRange`（`min`・`max` も `studio_rules` の値）。マス（`tiles`）の各要素は `BoardTileInput`（`@oneOf`。`land { x y element }`・`base`・`checkpoint`・`warp`（転送円）・`bridge`（橋）・`sanctuary`（聖堂）・`shrine`（ほこら）・`prophecyShop`（占い館）・`cardShop`（カード屋）（土地以外は `{ x y }` だけ）のうちちょうど 1 つを書く。書いた項目が種類になり、土地の属性が無い・土地以外に属性がある組み合わせは入力の形として作れない。「ちょうど 1 つ」は変数で送られた値だと GraphQL の層が確かめないため、core が確かめて `tiles.N` の `FieldInvalidFormat` にする）。入力の誤りは `ValidationErrors`（項目 `width`・`height`・`tiles.N.land.x`・`tiles.N.land.y`（`land` は書いた種類の名前で、`base`・`warp`・`prophecyShop` 等もある）・`tiles.N`・`connections.N.a`・`connections.N.b`・`connections.N`・`pairs.N.a`・`pairs.N.b`・`pairs.N`。理由は `FieldOutOfRange`・`FieldDuplicated`・`FieldNotFound`・`FieldNotAdjacent`、対は端が転送円でも橋でもない `FieldNotPairable`・転送円と橋を組む `FieldPairKindMismatch`・自分自身と組む `FieldPairedWithSelf`・すでに別の対に入っているマスは `FieldDuplicated`（`pairs.N.a`・`pairs.N.b`）・同じ対は `FieldDuplicated`（`pairs.N`））。`pairs` は必須（対が無くても空のリストを送る）。対は転送円どうし・橋どうしで、離れていてよく、相手のいない転送円・橋も保存できる。結果は `ChangeBoardLayoutSuccess` / `ValidationErrors` / `BoardNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `changeBoardDefaultRules` | ボードの既定のルール（目標の魔力 `targetMagic`・開始時の魔力 `startingMagic`・周回のボーナス `lapBonus`・チェックポイントのボーナス `checkpointBonus`・ラウンドの上限 `roundLimit`・サイコロの目の最小 `diceMin`・最大 `diceMax`・土地の基本の値 `baseLandValue`・周回のボーナス（領地 1 つあたり）`lapBonusPerTerritory` の 9 つの全体）を変える（どの状態でも。core#226）。レイアウトとは別の操作。同じ値なら revision も進まない。決まりは `board.NewDefaultRules` の 1 か所（目標の魔力・ラウンドの上限・サイコロの目の最小は 1 以上、開始時の魔力・ボーナス 2 つは 0 以上の整数、目標の魔力は開始時の魔力より大きく、サイコロの目の最大は最小より大きい（最大と最小が同じだと毎回同じ数だけ進み、サイコロを振る意味が無くなるため。core#71・core#100）。上限は持たない）で、違反は入力の項目のパスの `ValidationErrors`（下限を割ったものは `FieldTooSmall{min}`、目標の魔力が開始時の魔力以下は `targetMagic` の `FieldNotGreaterThan{than: "startingMagic"}`、最大が最小以下は `diceMax` の `FieldNotGreaterThan{than: "diceMin"}`）。結果は `ChangeBoardDefaultRulesSuccess` / `ValidationErrors` / `BoardNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `deleteBoard` | 準備中のボードを削除する（名前はほかのボードが使えるようになる）。結果は `DeleteBoardSuccess`（id）/ `BoardNotFoundError` / `BoardNotDraftError` / `RevisionConflictError` / `ForbiddenError` |
| `publishBoard` | ボードを公開中にする（準備中・使用不可から。すでに公開中なら変わらない）。公開の条件（拠点・チェックポイント・行けないマス・相手のいない転送円と橋）は公開のときに確かめず、使うとき・選ぶとき（スターターセット・部屋・対戦の開始等。後の Step）に確かめる（`BoardNotPublishableError` は core#226 で外した。満たさない理由は `Board.publishProblems` で読める）。結果は `PublishBoardSuccess` / `BoardNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `retireBoard` | ボードを使用不可にする（公開中から。すでに使用不可なら変わらない）。結果は `RetireBoardSuccess` / `BoardNotFoundError` / `InvalidBoardStatusTransitionError` / `RevisionConflictError` / `ForbiddenError` |
| `npcAvatars`（クエリ） | NPC のアバターの一覧（名前の順。`filter.nameContains`・`filter.statuses` で絞り込み、`first`・`after` でページ分け）。結果は `NpcAvatarConnection` / `ValidationErrors` / `ForbiddenError` |
| `npcAvatar`（クエリ） | NPC のアバターの詳細（公開用の ID で指す。名前・状態・使う NPC のデッキ（`decks`。割り当てた順。並べ替えだけでは変わらない）・使う思考パターン（`mindsets`。同じ形）・revision・登録と更新の日時）。結果は `NpcAvatar` / `NpcAvatarNotFoundError` / `ForbiddenError` |
| `registerNpcAvatar` | NPC のアバターを名前だけで登録する（準備中。名前は 20 文字まで）。結果は `RegisterNpcAvatarSuccess`（id・revision）/ `ValidationErrors` / `NpcAvatarNameAlreadyInUseError` / `ForbiddenError` |
| `renameNpcAvatar` | NPC のアバターの名前を変える（どの状態でも。core#226）。結果は `RenameNpcAvatarSuccess` / `ValidationErrors` / `NpcAvatarNotFoundError` / `NpcAvatarNameAlreadyInUseError` / `RevisionConflictError` / `ForbiddenError` |
| `setNpcAvatarDecks` | NPC のアバターの使う NPC のデッキを、公開用の ID の一覧（`deckIds`）に置き換える（どの状態でも。0 件でもよい。新しく入れるデッキは公開中のものだけで、デッキの中身（合計等）は確かめない。今あるデッキは使用不可になっていてもそのまま残せる。同じデッキの集まりなら変わらない。core#226）。入力の誤りは `ValidationErrors`（項目名は `deckIds.<番号>`。2 つ目以降の同じデッキは `FieldDuplicated`、無い・NPC のデッキでないものは `FieldNotFound`、新しく入れる公開中でないものは `FieldUnavailable`）。結果は `SetNpcAvatarDecksSuccess` / `ValidationErrors` / `NpcAvatarNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `setNpcAvatarMindsets` | NPC のアバターの使う思考パターンを、公開用の ID の一覧（`mindsetIds`）に置き換える。決まりと誤りは `setNpcAvatarDecks` と同じ（項目名は `mindsetIds.<番号>`）。デッキの割り当てとは衝突せず、互いの revision を古くしない。結果は `SetNpcAvatarMindsetsSuccess` / `ValidationErrors` / `NpcAvatarNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `deleteNpcAvatar` | 準備中の NPC のアバターを削除する（名前はほかの NPC のアバターが使えるようになる）。結果は `DeleteNpcAvatarSuccess`（id）/ `NpcAvatarNotFoundError` / `NpcAvatarNotDraftError` / `RevisionConflictError` / `ForbiddenError` |
| `publishNpcAvatar` | NPC のアバターを公開中にする（準備中・使用不可から。すでに公開中なら変わらない）。条件は無い（使うデッキ・思考パターンが使えるかは、部屋の席で選ぶときに確かめる。core#226）。結果は `PublishNpcAvatarSuccess` / `NpcAvatarNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `retireNpcAvatar` | NPC のアバターを使用不可にする（公開中から。すでに使用不可なら変わらない）。結果は `RetireNpcAvatarSuccess` / `NpcAvatarNotFoundError` / `InvalidNpcAvatarStatusTransitionError` / `RevisionConflictError` / `ForbiddenError` |
| `npcDecks`（クエリ） | NPC のデッキの一覧（名前の順。`filter.nameContains`・`filter.statuses` で絞り込み、`first`・`after` でページ分け）。結果は `NpcDeckConnection` / `ValidationErrors` / `ForbiddenError` |
| `npcDeck`（クエリ） | NPC のデッキの詳細（公開用の ID で指す。名前・状態・カードと枚数・合計・revision 等）。結果は `NpcDeck` / `NpcDeckNotFoundError` / `ForbiddenError` |
| `registerNpcDeck` | NPC のデッキを名前だけで登録する（空のカードで、準備中）。結果は `RegisterNpcDeckSuccess`（id・revision）/ `ValidationErrors` / `NpcDeckNameAlreadyInUseError` / `ForbiddenError` |
| `renameNpcDeck` | NPC のデッキの名前を変える（どの状態でも。core#223）。結果は `RenameNpcDeckSuccess`（id・新しい revision）/ `ValidationErrors` / `NpcDeckNotFoundError` / `NpcDeckNameAlreadyInUseError` / `RevisionConflictError` / `ForbiddenError` |
| `setNpcDeckCardCounts` | NPC のデッキのカードの枚数を変える（どの状態でも、どの状態のカードでも入れられる。公開の条件は使うとき・選ぶときに確かめる。core#223。一覧のどれか 1 つでも誤りがあれば何も変えない）。結果は `SetNpcDeckCardCountsSuccess` / `ValidationErrors` / `NpcDeckNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `deleteNpcDeck` | 準備中の NPC のデッキを削除する（名前はほかの NPC のデッキが使えるようになる）。結果は `DeleteNpcDeckSuccess`（id）/ `NpcDeckNotFoundError` / `NpcDeckNotDraftError` / `RevisionConflictError` / `ForbiddenError` |
| `publishNpcDeck` | NPC のデッキを公開中にする（準備中・使用不可から。すでに公開中なら変わらない）。公開の条件（合計・入っているカードが使えるか）は公開のときに確かめず、使うとき・選ぶとき（スターターセット・NPC のアバター・対戦の開始等。後の Step）に確かめる（core#223）。公開中の数の上限は無い。結果は `PublishNpcDeckSuccess` / `NpcDeckNotFoundError` / `RevisionConflictError` / `ForbiddenError` |
| `retireNpcDeck` | NPC のデッキを使用不可にする（公開中から。すでに使用不可なら変わらない）。結果は `RetireNpcDeckSuccess` / `NpcDeckNotFoundError` / `InvalidNpcDeckStatusTransitionError` / `RevisionConflictError` / `ForbiddenError` |

カードは状態（`CardStatus`: 準備中 `DRAFT`・公開中 `PUBLISHED`・使用不可 `RETIRED`）を持ち、登録したときは準備中。状態は公開するかしないかだけを表す独立した項目で、名前・性能はどの状態でも変えられ、デッキにはどの状態のカードでも入れられ、デッキに入っているカードも使用不可にできる（2026-12-11 オーナー。core#223）。準備中は `make publish-master` で game に写さず、公開中は写す。使用不可はプレイヤーが持っているので game には写す。`cards` の一覧は `filter.statuses` で状態を絞り込め、`Card.status`・`Card.revision` を返す。studio の中だけの写し元だった前のプリセットデッキは core#223 で廃止し、core#232 で役割を変えて作った（配布デッキを置き換えた。game でプレイヤーに解放され、プレイヤーがデッキを作るときの写し元になる）。

スキーマは共通部分（`common.graphqls`）と機能ごとのファイル（Query・Mutation を `extend` する）に分ける。操作の結果は `<操作>Result = 成功の型 | エラー型` の union で返し（成功の型は、ミューテーションは `<操作>Success` で包み、クエリは問い合わせたもの。1 件なら対象の型、一覧なら 1 ページの `XxxConnection`）、ドメインエラーは GraphQL の `errors` ではなく型で表す（呼び出し側が分岐を型で漏れなく書けるため。設計メモ）。未認証は操作の結果ではないため union に含めず、HTTP 401 で返す。

- **ボード**: 1 ボード 1 集約 `board`（studio のサービス。core#48）。形は四角形の格子（`square` のみ）で、マスは座標（x が列、y が行。0 始まり）と種類（土地 `land`・拠点 `base`・チェックポイント `checkpoint`・転送円 `warp`・橋 `bridge`・聖堂 `sanctuary`・ほこら `shrine`・占い館 `prophecy_shop`・カード屋 `card_shop`。転送円から後ろの 6 つは属性を持たない特殊なマスで、動きは対戦を作るときに作る。施設の名前は仮）、土地だけは属性（火 `fire`・地 `earth`・水 `water`・風 `wind`・無 `neutral`・複 `multi` のどれか 1 つ。複は火・地・水・風の 4 色のマークが描かれた特殊な土地で、組み合わせは持たない。拠点・チェックポイントは持たない。効き方は対戦の決まりなので決めていない）、つながりは向きの無い、上下左右に隣り合うマスどうしだけ。対 `board.Pair` は転送円どうし・橋どうしを組む向きの無い座標の組（つながりと同じく並べ方の小さい方が a で、型は分ける）で、離れていてよい。対はマスに相手を持たせず Layout が集合で持つ（両端に同じ情報を書くと食い違いの検査が要るため）。大きさの範囲は `studio_rules` の `board.min_size`・`board.max_size`（既定は 1〜32。幅・高さに共通。範囲は書くとき（登録・レイアウトの変更）にだけ確かめ、保存済みのイベントを読み直すときは確かめないので、範囲を変えても既存のボードは読める。どのボードも、保存し直すときに新しい範囲で確かめる。コマンドは「デフォルト」の名前のルールのボードの spec を書く側で読み、保存の衝突の条件には入れない。core#226）で、登録の直後は 8×8（範囲の外なら範囲に収めた値。8 はドメインの定数）・マスもつながりも無い。対戦の既定のルール `board.DefaultRules`（目標の魔力 `target_magic`＝届いて拠点に戻ると勝ち・開始時の魔力 `starting_magic`・周回のボーナス `lap_bonus`＝拠点に戻ったとき・チェックポイントのボーナス `checkpoint_bonus`＝通ったとき・ラウンドの上限 `round_limit`＝達したらその時点で魔力の多い人が勝つ・サイコロの目の最小 `dice_min`・最大 `dice_max`。対戦を始めるときにここから変えられる前提の既定の値で、効き方は対戦の決まりなので決めていない。名前の「魔力」は、世界観で呼び方を変えても画面の文言だけで済むよう、core では `magic` と汎用的にした）は、登録のイベントが値を明示して持ち（既定の値 8000・600・300・100・30・1・6 はドメインの定数なので、変えても過去のボードは変わらない）、レイアウトとは別のイベント `BoardDefaultRulesChangedEvent`（変えた後の 9 つの値）で変える（同じ値ならイベントを作らない）。値の決まり（目標の魔力・ラウンドの上限・サイコロの目の最小は 1 以上、ほかは 0 以上の整数、目標の魔力は開始時の魔力より大きく、サイコロの目の最大は最小より大きい（最大と最小が同じだと毎回同じ数だけ進み、サイコロを振る意味が無くなるため。core#71・core#100）。上限は持たない）は書くときの `board.NewDefaultRules` が守り、保存済みのイベントを読み直すときは確かめない（大きさの範囲と同じ。ボードの名前の `board.min_size` のような `studio_rules` には入れていない）。studio_rules の `BoardRules`（大きさの範囲）と名前が重ならないよう、GraphQL の型は `BoardDefaultRules`。状態（準備中・公開中・使用不可）の移り方と、名前・レイアウト・既定のルールはどの状態でも変えられ、削除だけが準備中だけなのはプリセットデッキと同じ（core#226）。名前はすべてのボードの中で一意（名前のタグ `BoardNameTag`・`BoardNameOwnerTag` の名簿）。タグはレイアウト `BoardLayoutSpecTag`・既定のルール `BoardDefaultRulesSpecTag`・ライフサイクルの状態 `BoardLifecycleTag` に分け、レイアウトの変更と既定のルールの変更は互いに衝突せず、互いの revision を古くしない。レイアウトの決まり（マスは格子の中で 1 座標に 1 つ、土地には属性があり拠点・チェックポイントには無い、つながりの両端は置いてあるマスで隣どうし、同じつながりは 1 つ、対の両端は置いてある転送円どうしか橋どうしで自分自身とは組まず、同じマスは 1 つの対にだけ入り、同じ対は 1 つ）はどの状態でも保存の時点で守り、違反は `board.ValidateLayout` の 1 か所で数えて、application 層が入力の項目のパスに写す。公開の条件（拠点 1・チェックポイント 1 以上・全マスに拠点からつながりと対をたどって行ける・全転送円と橋に相手がいる。行き止まりは認める）は公開のときに確かめず（core#226 で `BoardNotPublishableError` を外した）、満たさない理由を投影が `publishProblems` に計算して見せ、使うとき・選ぶときに確かめる。レイアウトの変更は変えた後の全体を受け取り、`Decide` が前との差分を 1 つのイベントにする。read model は `boards`（購読者 1006）で、マスとつながりと対（`pairs`）と既定のルール（`default_rules`）は `metadata` に持つ。`make publish-master` は公開中・使用不可の行を core_game の `boards` に写し（準備中は写さない）、game が公開中だけを読む（`Query.boards`・`Query.board`）
- **studio_rules**: studio でマスタを作るときの決まり（今はボードの幅・高さの範囲だけ）は、ID を持つリソース `studio_rules`（studio のサービス。core#52。core#221 で全体に 1 つの集約から変えた。名前・登録・起動時の「デフォルト」の登録・spec の分け方は下の「ゲーム全体のルール」と同じ）が、ボードの spec `studiorule.BoardSpec`（internal/domain/studiorule。タグ `StudioRuleBoardSpecTag`。read model の `metadata` は `{"board_spec": {"min_size": 1, "max_size": 32}}`）で持つ。値は `board.SizeRange`（下限 `board.MinSize`・上限 `board.MaxSize`）で、確かめるのは下限・上限が 1 以上・上限が下限以上だけ（`board.NewSizeRange`）。幅・高さの生成関数 `board.NewWidth`・`board.NewHeight` がこの範囲を型で受け取るので、範囲の外の大きさは書くときに作れない。ボードのコマンドは「デフォルト」の名前のルールのボードの spec を書く側で読み（`StudioRuleHandler.GetDefault`）、保存の衝突の条件には入れない（core#226。ドメインの `Decide` は既定の値を直接読まず、コマンドが渡した範囲を使う）。read model は `studio_rules`（購読者 1002。ルールごとに 1 行）。game では使わないので `make publish-master` では写さない（マイグレーションは両方の DB に流すので、core_game にも空の表ができる）。名前の長さは game の画面にも響くため入れない
- **NPC のアバター**: 対戦の相手になるコンピューターのキャラクターは、1 アバター 1 つのリソース `npc_avatar`（studio のサービス。core#61。core#226 で DCB で作り直した）。今は名前・状態と、使う NPC のデッキの一覧（core#87）と使う思考パターンの一覧（core#188）を持つ（見た目・説明・強さは後で足す）。NPC のデッキ・思考パターンは別のリソースで、アバター側が内部 ID の一覧で持つ（相手の側は変えない。同じものを複数のアバターが使える）。割り当ては状態によらず変えられ、新しく割り当てられるのは公開中のものだけ（相手のライフサイクルのタグを読むタグで読んで確かめ、保存までに相手が使用不可になれば読み直す。core#228。デッキの中身は確かめない。今あるものが使用不可になっても外さない。core#226）。名前は 20 文字まで（`npcavatar.MaxNameLength`。プレイヤーのアバター `avatar.MaxNameLength` と今は同じ長さだが、型は分けて別々に変えられるようにした）で、すべての NPC のアバターの中で一意（名前のタグ `NPCAvatarNameTag`・`NPCAvatarNameOwnerTag` の名簿。比べ方は `domain.NormalizeName`。プレイヤーのアバターの名前とは別の名簿）。タグはデッキの割り当て `NPCAvatarDecksSpecTag`・思考パターンの割り当て `NPCAvatarMindsetsSpecTag`・ライフサイクルの状態 `NPCAvatarLifecycleTag` に分け、互いに衝突しない。状態（準備中・公開中・使用不可）の移り方はボードと同じ（`npcavatar.Status`。型は共有しない）。名前・割り当てはどの状態でも変えられ、削除は準備中だけ（`NpcAvatarNotDraftError`）。公開の条件は無い（使うデッキ・思考パターンが使えるかは部屋の席で選ぶときに確かめる。core#226）。公開中の数の上限は持たない。変える・消す操作は revision を受け取る。read model は `npc_avatars`（購読者 1008）で、`Query.npcAvatars`・`Query.npcAvatar` が読む（`NpcAvatar.decks`・`mindsets` は、公開 ID から NPC のデッキ・思考パターンの read model を引き、まだ投影されていないものは飛ばす）。game には `make publish-master` で、公開中・使用不可のアバターだけを写し、game は公開中だけを読む（core#63）
- **NPC のデッキ**: 対戦の相手になる NPC が使うデッキは、1 デッキ 1 集約 `npc_deck`（studio のサービス。core#62）。NPC のアバターから使われる（アバター側が持ち、デッキ側は変えない。core#87）。作り方はプリセットデッキと同じで、名前だけで空から作る。名前は NPC のデッキどうしで一意（一意な key `npc_deck.name`。状態によらない）で、長さと比べ方はデッキの名前と同じ。プリセットデッキと同じ名前でもよい。状態（準備中・公開中・使用不可）の型と移り方はプリセットデッキと同じ（`npcdeck.Status`。型は共有しない）。名前・枚数はどの状態でも変えられ、削除は準備中だけ。公開の条件（合計・入っているカードが使えるか）は公開のときに確かめず、使うとき・選ぶときに確かめる（core#223）。公開中の数の上限は持たない。変える・消す操作は revision を受け取る。read model は `npc_decks`（購読者 1012）で、`Query.npcDecks`・`Query.npcDeck` が読む。game には `make publish-master` で、写したアバターに割り当てられたデッキだけを写す（どのアバターにも使われないデッキは写さない。NPC のデッキは単独では使わず、アバターを通してだけ使うため。core#63）。game は公開中のデッキだけを、アバターを通して読む
- **NPC の思考パターン**（core#188）: NPC の考え方のマスタは、1 思考パターン 1 集約 `npc_mindset`（studio のサービス）。名前・状態（NPC のデッキと同じ移り方で、名前・重みはどの状態でも変えられ、削除は準備中だけ。core#226）と、行動の種類ごとの重み（19 種類すべて）・採点基準ごとの重み（自分の総魔力・相手の総魔力・領地の数）を持ち、重みは 0〜100 の整数（登録したときはすべて 1）。NPC のアバターに複数を割り当て（`setNpcAvatarMindsets`。デッキと同じ形）、部屋の NPC の席でアバターのデッキと一緒に 1 つ選ぶ（`changeRoomSeatChoice` の `mindsetId`。NPC の席は必須）。対戦を始めるときに、選んだ思考パターンの重みの値を NPC の参加者へ写し、NPC の判断（`npcdecision.Choose`）は写した重みだけを読む。見本のマスタに「バランス」「侵略型」「育成型」の 3 つがあり、見本の NPC のアバターすべてに割り当てる。詳細は CLAUDE.md
- **スターターセット**: 新しいプレイヤーに解放するものを指すマスタは、1 セット 1 つのリソース `starter_set`（studio のサービス。core#92。core#227 で DCB で作り直した。モジュールの種別は 1900 から）。解放するプリセットデッキ（プリセットデッキの内部 ID の一覧。`UnlockPresetDecks`）と解放するボード（ボードの内部 ID の一覧。`UnlockBoards`）と解放する NPC（NPC のアバターの内部 ID の一覧。`UnlockNPCAvatars`。core#93。解放の単位は NPC のアバターで、デッキはアバターに割り当てるため、アバターを解放すれば割り当てたデッキも使える）を持つ（中身の写しは、配布を始めるときに `startergrant` が取るので、セットを変えても配り終えたプレイヤーには影響しない。game の側の配布は Step 8 で、プリセットデッキの解放に作り直す。core#232）。項目はセットがプレイヤーに何をするかで名付ける（`Boards` だとセットがボードそのものを持つように読めるため）。登録は名前だけ（20 文字まで）で、割り当ては登録の後に `setStarterSetUnlockPresetDecks`・`setStarterSetUnlockBoards`・`setStarterSetUnlockNpcAvatars`（`setNpcAvatarDecks` と同じ形。渡した一覧の全体に置き換え、`Decide` が今との差を外したもの → 割り当てたものの順のイベントにする。順は割り当てた順）で指定する。新しく割り当てられるのは公開中のものだけ（相手のライフサイクルのタグを読むタグで読んで確かめる。core#228。今あるものが使用不可になっても外さない）。名前はスターターセットどうしで一意（名前のタグ `StarterSetNameTag`・`StarterSetNameOwnerTag` の名簿）。タグは 3 つの割り当て `StarterSetUnlockPresetDecksSpecTag`・`StarterSetUnlockBoardsSpecTag`・`StarterSetUnlockNPCAvatarsSpecTag` とライフサイクルの状態 `StarterSetLifecycleTag` に分け、互いに衝突しない。状態（準備中・公開中・使用不可）の移り方は NPC のアバターと同じで、名前・割り当てはどの状態でも変えられ、削除だけが準備中だけ（`StarterSetNotDraftError`）。公開に中身の条件は無い（解放するプリセットデッキが 0 件でもよい。配れるかは game が配布を始めるときに確かめる）。公開中は同時に 1 つだけ（上限 `starterset.MaxPublished` = 1 はドメインの定数。プレイヤーがセットを選べる形にするまで値を変える場面が無いため）で、すべてのセットの公開・使用不可に付ける全体で 1 つのタグ `StarterSetPublicationTag`（公開の枠）を読んで確かめる。公開・使用不可はこのタグも書くので、ほかのセットの公開・使用不可と衝突し、読み直して判断し直す（比べる revision はそのセットのライフサイクルの状態だけ）。入れ替えは今のセットを使用不可にしてから（古いセットを自動で使用不可にする案は、1 つの操作で 2 つのセットを変えるため採らなかった）。read model は `starter_sets`（購読者 1009）で、`Query.starterSets`・`Query.starterSet` が読む（`StarterSet.unlockPresetDecks`・`unlockBoards`・`unlockNpcAvatars` は、公開 ID からプリセットデッキ・ボード・NPC のアバターの read model を引き、まだ投影されていないものは飛ばす）。game には `make publish-master` で全行を状態つきで写し、game は公開中の 1 つだけを読む
- **層の分担**: presentation 層（GraphQL）は application 層の型だけを使い、ドメインの型（`operator.ID`・`card.Name`・集約の状態・ドメインのエラー）を知らない。application 層が窓口になり、素の値を受け取ってドメインの型に変え、application 層の結果の型とエラーを返す（ドメインを変えても presentation 層に及ばないように。参照の api は application 層が GraphQL の型を受け渡していたが、そうしない）
- **認可**: オペレーターを要する操作は、resolver の最初に紐づいたオペレーターかを確かめ（`requireOperator`。application 層の `authentication.HasOperator`）、違えば `ForbiddenError` を返す（core#10 でパーミッションの判定に広げる）。操作した人は、application 層のコマンドが context から取り出す
- **入力の誤り**: application 層が `input.Errors`（internal/service/studio/application/input。理由ごとの型 `input.Required`・`input.TooLong{Max}`・`input.OutOfRange{Min, Max}`・`input.TooSmall{Min}`（上限の無い値の下限）・`input.NotGreaterThan{Than}`（別の項目より大きくない）・`input.InvalidFormat` の一覧）を返し、resolver が `ValidationErrors`（`FieldError` のインターフェースと、理由ごとの型 `FieldRequired`・`FieldTooLong{max}`・`FieldOutOfRange{min, max}`・`FieldTooSmall{min}`・`FieldNotGreaterThan{than}`・`FieldInvalidFormat`）に写す。理由によって null になる項目は作らない。文言は返さず、studio が `__typename` と値から作る（上限などの値も core から受け取り、studio に書き写さない）
- **DB のエラーのログ**: 重複（一意性の表）や版の衝突（イベントストア）を、一意制約違反のエラーで受けない。PostgreSQL がふだんの重複のたびに ERROR のログを出し（重複は異常ではないのにログが埋まる）、トランザクションも中断されるため。一意性の表は参照の api と同じく `INSERT ... SELECT ... WHERE NOT EXISTS (ほかの ID が同じ値) ON CONFLICT (id) DO UPDATE ... RETURNING` で、登録にも変更にも使い、行が返らなければ重複とする（まれな同時の競合による一意制約違反も重複として返す）。イベントストアは `ON CONFLICT DO NOTHING RETURNING` で、行が返らなければ版の衝突とする
- **カード名**: Creature・Item・Spell で共有し、前後の空白を除いて NFKC で正規化した値で、3 種類をまたいで重複させない（一意な key の種別 `card.name`。表示は入力どおり）。上限は 50 文字（正規化する前の値で数える）
- **一意性の制約**: 制約ごとの専用の表ではなく、1 つの表 domain_unique_keys（key の種別の中で key が一意）で持つ。何を一意にするか（key の種別と key の作り方）はドメインが宣言し、インフラは確保の仕組みだけを持つ（制約を足すたびに表・SQL を足さないため。1 つの表で全集約のイベントを持つ domain_events と同じ考え方）。210 万件での計測では、専用の表と比べて引く・確保する速さの差は誤差の範囲で、容量は key の種別を数の ID にして抑えた（core#11）。中身は確認用の VIEW `domain_unique_key_view` で読める（列は unique_key_type_id・key・entity_id）
- **数の上限の制約**: 一意性・参照と並ぶ 3 つ目の制約の表 domain_quotas（上限の種別 × 持ち主ごとに使っている数）と domain_quota_types（core#39）。デッキは 1 人にゲーム全体のルール（`game_rules`）の `player.max_decks`（既定は 10 個）まで（種別 `deck.per_player`）、アバターは 1 人に `player.max_avatars`（既定は 5 体）まで（種別 `avatar.per_player`）。確保は作るコマンドと同じトランザクションの 1 つの文（`INSERT ... ON CONFLICT DO UPDATE SET used = used + 1 WHERE used < 上限 RETURNING`）で、上限なら行が返らず `ErrLimitReached` とする（エラーにせず、トランザクションも中断しない）。同時に取り合っても DB が同じ行を順番に更新するので上限を超えず、流し直しは要らない。上限の値は表にも CHECK にも持たず文に渡す（下限の 0 以上だけ CHECK）。使っている数はイベントから作り直せない、書く側の整合性のための記録。上限の値は game の `application/rules` が、写した `game_rules` から読んで返す（まだ写されていなければ、既定の値には戻さずエラー。調整は core#23）。デッキの名前は持ち主ごとに一意（`deck.name`）で、比べ方は `domain.NormalizeName`（カード名・配布デッキと同じ）。中身は確認用の VIEW `domain_quota_view` で読める

## game 用の GraphQL（/game/graphql）

スキーマは `internal/service/game/presentation/graphql/*.graphqls`（game は `app schema game` の出力を参照する）。操作は `registerPlayer`・`me`・`registerAvatar`・`boards`・`board`・`npcAvatar`（core の版は、GraphQL ではなく HTTP の `/version` で返す）。

- **registerPlayer**（ミューテーション）: JWT の (iss, sub) のプレイヤーを登録し、公開 ID（`player { id }`）を返す。何度呼んでも、プレイヤーは (iss, sub) ごとに 1 人だけで、登録済みなら何も作らず同じ形（同じ id）で返す。同時に呼ばれても 1 人だけ
- **me**（クエリ）: 自分のプレイヤーを返す。`starterGrant` は read model `players` から読み、行がまだ無い（投影の遅れ）・配布が始まっていないときも `IN_PROGRESS`（画面にとっては「まだ届いていない」と同じ）。`registerPlayer` の結果の `player` からも取れる。未登録なら `PlayerNotRegisteredError`。game は、これが返ったときに `registerPlayer` を呼び、`me` を呼び直す。`avatars` は自分のアバターを作った順に返す（read model `avatars` から読む。上限があるので、ページ分けしないリスト。作った直後は投影の遅れで、まだ出ないことがある）。`boards` は自分が解放したボードを解放した順に返す（read model `unlocks` から公開 ID の並びを読み、ボードの中身は写した `boards` から引く。公開中でないボードは出さない。スターターの配布で解放するため、配られた直後は投影の遅れで、まだ空のことがある。`Query.board` と同じボードの型）。`decks` は自分のデッキを作った順に返す（read model `decks` から読む。`id`・`name`・`totalCount`・`typeCounts { creature item spell }`（種類ごとの枚数の合計。入っていない種類は 0。画面で数えないよう core が数える）・`cards { count card { id name type } }`。`cards` は種類 → 名前の順で、名前・種類は写した `cards` から引く。写していないカードはエラー。スターターの配布で作られるため、配られた直後は投影の遅れで、まだ出ないことがある。ほかのプレイヤーのデッキは出ない）
- **registerAvatar**（ミューテーション）: ログイン中のプレイヤーのアバターを名前（`input.name`）で作り、作ったアバター（`avatar { id name }`）を返す。結果は `RegisterAvatarSuccess` / `ValidationErrors`（名前が空 `FieldRequired`・20 文字を超える `FieldTooLong{max}`）/ `AvatarNameAlreadyInUseError`（同じプレイヤーの別のアバターが同じ名前。比べ方は `domain.NormalizeName`。ほかのプレイヤーとは同じ名前でよい）/ `AvatarLimitReachedError`（1 人 5 体まで。`max` に上限の値を持つ）/ `PlayerNotRegisteredError`（未登録）。上限は `game_rules` の `player.max_avatars`（種別 `avatar.per_player`）で、写されていなければ作れない。名前の変更・削除はまだ無い
- **boards**（クエリ）: 公開中のボードの一覧（`first`・`after` でページ分け。並びは名前の正規化 → 公開 ID で studio と同じ）。各要素が `id`・`name`・`width`・`height`・`tiles { __typename x y ... on LandTile { element } }`（`BoardTile` の interface で、`LandTile`・`BaseTile`・`CheckpointTile` を `__typename` で見分ける。`element` は `LandTile` だけが持ち、`FIRE`・`EARTH`・`WATER`・`WIND`・`NEUTRAL`・`MULTI`。行 → 列の順）・`connections { a { x y } b { x y } }`（向きは無い。a → b の順）・`defaultRules { targetMagic startingMagic lapBonus checkpointBonus roundLimit diceMin diceMax }`（対戦を始めるときの既定の値）・`tileCounts { land base checkpoint fire earth water wind neutral multi }`（マスの数）を持つ。状態・revision・日時は持たない。結果は `BoardsConnection` / `ValidationErrors`（`first` が範囲外 `FieldOutOfRange{min, max}`・`after` が読めない `FieldInvalidFormat`）/ `PlayerNotRegisteredError`
- **board**（クエリ）: 公開中のボードの詳細（公開用の ID で指す）。結果は `Board` / `BoardNotFoundError`（無い・準備中・使用不可を区別せず同じ扱い）/ `PlayerNotRegisteredError`。ボードは `make publish-master` で写したもの（core_game の `boards`）を読む
- **gameRule**（クエリ）: ゲーム全体のルールのうち対戦の決まり（`match.minPlayers`・`match.maxPlayers`・`match.maxHandCards`）。`make publish-master` で写した `game_rules` を読み、写されていなければ既定の値に戻さず GraphQL の errors にする。結果は `GameRule` / `PlayerNotRegisteredError`
- **deck**（クエリ）: 自分のデッキの詳細（公開用の ID で指す。`me.decks` の 1 件と同じ項目）。結果は `Deck` / `DeckNotFoundError`（無い・ほかのプレイヤーのデッキを区別せず同じ扱い。存在を明かさない）/ `PlayerNotRegisteredError`
- **Player.npcAvatars**（`me` のフィールド。core#93）: 自分が解放した NPC のアバターを解放した順に返す（read model `unlocks` の公開 ID の並びを読み、写した `npc_avatars` から引く。公開中でないものは出さず、解放していないものは公開中でも出さない）。各要素が `id`・`name`・`decks { id name totalCount cards { count card { id name type } } }` を持つ。`decks` は割り当てた順で、公開中のデッキだけ（準備中・使用不可は出さない）。`cards` は種類（`CREATURE` → `ITEM` → `SPELL`）→ 名前の順。全アバターのデッキとカードは 1 回ずつ読む。スターターの配布で解放するため、配られた直後は投影の遅れで、まだ空のことがある。`make publish-master` で写したもの（core_game の `npc_avatars`・`npc_decks`・`cards`）を読む（core#63）。以前の、公開中の NPC のアバターをすべて返す一覧 `npcAvatars` は、画面で見える NPC と部屋で選べる NPC をそろえるため、これに置き換えた（game#34 で画面を合わせる）
- **カードの見せ方**: デッキ・NPC のデッキ・対戦の手札・引いた／捨てたカード・戦利品のカードは、interface `CardInfo`（`CreatureCardInfo`・`ItemCardInfo`・`SpellCardInfo`。種類は `__typename`。名前・コスト・希少度。`CreatureCardInfo` は `elements`・`attack`・`hitPoints` も）。対戦の中（手札・引いた・捨てた）は対戦を始めたときに写した性能、それ以外は写した cards の性能（core#112）
- **Player.collection**（`me` のフィールド。core#112）: 自分が持っているカードと枚数を返す（read model `collections`（購読者 1021）の `metadata.cards` を行に開き、写した `cards` と公開 ID でつなぐ）。`collection(filter: { types: [CardType!] }, first, after)` で、`types` は絞り込み（指定が無ければすべて。空のリストは `FieldRequired{filter.types}`。studio の `cards` と同じ）、`first`（1〜100、既定 50）・`after` でページ分けする。並びは core が決める（種類 `CREATURE` → `ITEM` → `SPELL` → 正規化した名前 → 公開 ID。デッキのカードと同じ）。結果は `CollectionCardConnection { edges { cursor node { card { ...CardInfo } count } } pageInfo }` / `ValidationErrors`（`first` が範囲外 `FieldOutOfRange`・`after` が読めない `FieldInvalidFormat`）。カードは `CardInfo`（写した cards の性能）で、どこから手に入れたか（スターター・戦利品）は出さない。結果のカードの種類は `__typename` で見分け、`enum CardType` は絞り込みの入力にだけ使う。写していないカード・性能（コスト・希少度）が無い行は読み出しの誤り（GraphQL の errors）。配布や戦利品の直後は投影の遅れで、まだ出ないことがある。同じカードは 1 行にまとめて枚数を足す
- **card**（クエリ。core#112）: カードの詳細（公開用の ID で指す。`CardInfo` と同じ項目）。写した `cards` を読むので、公開中と使用不可のカードを返す（使用不可はプレイヤーが持っていることがある。準備中は写されない）。結果は `CreatureCardInfo` / `ItemCardInfo` / `SpellCardInfo` / `CardNotFoundError`（写した cards に無い ID・カードでない ID を区別せず同じ扱い）/ `PlayerNotRegisteredError`。UUID の形でない ID は GraphQL の変数の誤りになる（`deck`・`board` と同じ）。性能が無い行は読み出しの誤り
- **npcAvatar**（クエリ）: 自分が解放した公開中の NPC のアバターの詳細（公開用の ID で指す。`Player.npcAvatars` の 1 件と同じ項目）。結果は `NpcAvatar` / `NpcAvatarNotFoundError`（無い・解放していない・準備中・使用不可を区別せず同じ扱い。存在を明かさない）/ `PlayerNotRegisteredError`。NPC のデッキだけを引く操作は無い（アバターを通してだけ出す）
- **認可**: 登録済みのプレイヤーが要る操作（`registerAvatar`・`boards`・`board`・`card`・`npcAvatar` 等）は、resolver の最初に登録済みかを確かめ（`requirePlayer`）、未登録なら `PlayerNotRegisteredError` を返す
- **入力の誤り**: studio 用と同じ形（application 層が `input.Errors`（internal/service/game/application/input）を返し、resolver が `ValidationErrors` に写す）。理由は game で要るもの（`Required`・`TooLong`・`OutOfRange`・`InvalidFormat`）から足す

- **認証**: studio 用と同じく、すべての呼び出しに game（better-auth の jwt プラグイン）の JWT を付ける。検証（署名・`iss`・`aud`・期限）、JWKS の取り直し、401 の返し方、POST だけを受け付けること（game 用だけ、Subscription の SSE も POST）も studio 用と同じ。JWKS は game-envoy を通して取る
- **発行元の区別**: `aud` は studio 用と同じ `diecardomain-core` で、`iss`（`diecardomain-game`）で発行元を区別する。studio の JWT は game の入口では通らない（逆も同じ）
- **DB**: game の入口の操作は、game 用の DB（core_game）だけを読み書きする（core#33）
- **ゲーム全体のルール**: デッキの合計の枚数・同じカードの枚数・持てる数の上限など、運営が決める全体の値は、ID を持つリソース `game_rules`（studio のサービス。core#43。core#221 で、ゲーム全体に 1 つの集約から変えた）が持つ。ルールは名前（1〜20 文字）を持ち、名前はルールどうしで一意（名前のタグの名簿で守る）。`registerGameRule` で名前だけで登録し、studio が起動時に、ルールを一度も登録していなければ既定の名前「デフォルト」（`domain.DefaultName`。起動時に登録するものはどれもこの名前）で登録する（初期オペレーターと同じ。複数台が同時に起動しても、同じ名前のタグを取り合うので 1 台だけが登録する）。値は、互いに衝突しない単位の spec に分ける: プレイヤーの spec `gamerule.PlayerSpec`（持てるデッキ・アバターの数。タグ `GameRulePlayerSpecTag`）と対戦の spec `gamerule.MatchSpec`（デッキの合計と同じカードの枚数・参加人数の範囲 `MinPlayers`〜`MaxPlayers`（既定は 2〜4）・手札の上限 `MaxHandCards`（既定は 6）等。人数は下限が上限以下、配る手札は手札の上限とデッキの枚数以下（`gamerule.NewMatchSpec`）。盤面や部屋によらず全体で同じ。core#65。タグ `GameRuleMatchSpecTag`）。登録のイベントが既定の値（`DefaultPlayerSpec()`・`DefaultMatchSpec()`）を明示して持ち、変更は spec ごとの操作（`changeGameRulePlayerSpec`・`changeGameRuleMatchSpec`）で、変えた後の全体を受け取る（2026-12-12 オーナー。core#223）。read model の `metadata` は `player_spec`・`match_spec`（スネークケース）。使う側（デッキ・ボード等）がどのルールをどう読むかは、使う側を作り直す Step で決める（今はプリセットデッキ・NPC のデッキのコマンドが「デフォルト」の対戦の spec を書く側で読む）。game は read model `game_rules` を `make publish-master` で写したものを読み、写されていなければ既定の値に黙って戻さずエラー（配布のポリシーでは、写されれば直る失敗）。カード名・デッキ名の長さは値の形の決まりとして `game_rules` に入れない
- **スターターの配布**（v0.21.0 の実装の説明。Step 8 で、プリセットデッキの解放に作り直す。core#232）: プレイヤーを登録すると、それをきっかけにポリシー（`starter_grant`）が、公開済みのマスタ（`make publish-master`）の公開中のスターターセットの中身を配る。配るのは、セットが指す配布デッキ（セットの順。公開中でないものは飛ばす。カードは写した公開 ID を game の内部 ID に引き直して写す）で作るデッキと、その所持カード（カードごとにデッキのうち多いほうの枚数）、セットが指すボードの解放。公開中のセットが無い（配るデッキが公開中のものが 1 つも無い場合を含む）あいだは、間隔を空けてやり直し、公開されたら配られる。配布の流れは `startergrant`（プロセスマネージャー）が、所持カード `collection`・解放 `unlock`・デッキ `deck`（1 デッキ 1 集約）を作らせ、3 種類の記録（`CollectionRecordedEvent`・`UnlockRecordedEvent`・`DeckRecordedEvent`）がそろったら終わる。`StartedEvent` がデッキ・解放するボードの写しを持つので、セットを変えても配り終えたプレイヤーには影響しない。配布の状態は `me` の `Player.starterGrant`（`IN_PROGRESS`・`COMPLETED`）で返す
- **解放**: プレイヤーが遊べる権利を持つ集約 `unlock`（game のサービス。core#92・core#93。プレイヤーに 1 つ。一意な key `unlock.player`）。State は解放したものを種類ごとに持ち（ボード `Boards`＝`board.ID`、NPC のアバター `NPCAvatars`＝`npcavatar.ID`。どちらも game の内部 ID で、解放した順）、Decide が「すでに解放しているものは飛ばす」のに使う。作る操作 `CreateCommand` → `CreatedEvent{Player}` と、解放する操作 `UnlockCommand{Boards, NPCAvatars}`（コマンドは種類をまとめ、イベントは種類ごとに分ける: `BoardsUnlockedEvent`・`NPCAvatarsUnlockedEvent`。新しく解放したものだけ。新しいものが無い種類のイベントは作らず、どれも無ければイベントなし）。解放の理由や配布の ID はイベントに持たない。カードは枚数のある物、ボード・NPC は遊べる権利（解放したかどうかだけ）と意味が違うため、`collection` には置かない。実績で解放する操作はまだ無い。配布の流れ（`startergrant`）は、デッキを作った後に `unlock` を作り、`unlock` の `CreatedEvent` を受けて（プレイヤーで自分の配布を引く）写したボードと NPC のアバターを 1 つのコマンドで解放する。解放の段は、写したものがすべて解放の集約にそろったとき（解放するものが無い種類は待たない。何も無ければ作った時点）に記録し、解放のイベントを受けたときにも同じ判定をする。配布が済んだ後の解放は無視する。read model は `unlocks`（購読者 1015。解放した順のボードと NPC のアバターの公開 ID を `metadata.boards`・`metadata.npc_avatars` に持つ）で、`Player.boards`・`Player.npcAvatars` が写した表から公開 ID で引いて返す
- **部屋**: 対戦の前に、席・対戦ルール・席ごとのアバターとデッキを決め、公開して、準備完了まで進める集約 `room`（game のサービス。core#66。1 部屋 1 集約。`match`（対戦。core#71）とは別）。状態は公開前 `DRAFT`（マスタの「準備中」と分けて、公開前と呼ぶ）→ 準備中 `PREPARING`（公開と同時に、プレイヤーの席が定員になって進む）、閉じた `CLOSED`。対戦中 `PLAYING`（core#71）・次を決める `DECIDING_NEXT`・休止中 `PAUSED`（core#70。対戦の後に誰かが終えた。一覧に残り、作った人が再開すると準備中に戻る。閉じるのは `closeRoom` だけ）がある。募集中 `RECRUITING`（参加の操作）は、使う操作を作るときに足す。形式（個人戦／チーム戦）とチームは持たない。席の並びは `SeatKinds`（`PLAYER`／`NPC` の並び。数は `game_rules.match` の人数の範囲、プレイヤーの席は 1 つ）で、作った人が座る。条件は 席の並び・席ごとのアバターとデッキ（プレイヤーの席は座っている人のアバターとデッキ、NPC の席は解放した公開中の NPC のアバターと割り当てた公開中のデッキ）・対戦ルール（`room.MatchRules`＝ボードと、`board.DefaultRules` と同じ名前と決まり（`board.NewDefaultRules`）の 9 つの値）で、どれも「まだ決まっていない／決まった」で持つ。公開前は何でも決められ、公開前に決めたものは準備中に変えられず、公開前に決めなかったものを準備中に決める（担当は、プレイヤーの席はその席のプレイヤー、NPC の席と対戦ルールは作った人）。準備完了は参加者が自分で申告し（自分の担当の分が決まっているときだけ。以後、自分の担当の分を選び直せない。ほかの人の選び直しでは外れない。取り消しは作らない）、全員がそろってから対戦を作る仕組みは core#71。コマンドとイベント: `Create`／`CreatedEvent{Player}`（2901）・`ChangeSeats`／`SeatsChangedEvent`（2902。変えたら席の選択はすべて外れる）・`ChangeMatchRules`／`MatchRulesChangedEvent`（2903）・`ChangeSeatChoice`／`SeatChoiceChangedEvent`（2904）・`Publish`／`PublishedEvent`（2905）＋定員なら続けて `PreparationStartedEvent`（2906）・`DeclareReady`／`ReadyDeclaredEvent`（2907）・`Close`／`ClosedEvent`（2908）・`Rename`／`RenamedEvent{Name}`（2909。作った人だけ、閉じる前まで。公開の後にも変えられる）。`Create` は名前を受け取る（`CreatedEvent{Player, Name}`。必須で前後の空白を除いて 1〜20 文字 `room.NewName`・`room.MaxNameLength`。ほかの部屋と同じ名前でもよく一意な key は持たない）。同じ値の変更・閉じた部屋を閉じ直す操作はイベントを作らず成功する。State は Decide が読む値（持ち主・名前（変えても同じかを見る）・状態・席と選択・公開前に決めたものの印・対戦ルール・準備完了の人）だけ。ほかの集約（アバター・デッキ・NPC のアバター・NPC のデッキ・ボード）は game の内部 ID で指し（NPC のデッキは `make publish-master` が game の `domain_entities` に行を作る）、read model は公開 ID だけを持つ
  - **値を確かめる時**: 席のアバターとデッキ・対戦ルールを選んだ時（`changeRoomSeatChoice`・`changeRoomMatchRules`）の 1 回だけ、画面の選択肢を出す query（`Player.avatars`・`decks`・`npcAvatars`・`boards`）と同じハンドラーを通して調べる（`query.RoomSelectable`。選択肢に出るものと受け付ける値がずれない）。準備完了の時には確かめ直さない（選んだ後に使用不可になっても、対戦は始めた時点の写しで進むため。使用不可は「これから新しく選ぶ・配る・引く対象から外す」意味で、選んである部屋・持っているもの・対戦の中には効かない。2026-11-06 オーナー）。専用の「選べるものの read model」は、一覧と条件がずれてきたとき（デッキの編集で 40 枚でないデッキがありうる等）に作る。入力の誤りは段階ごとに返す（席の数が範囲の外 `FieldOutOfRange` → プレイヤーの席が上限（1）より多い `FieldTooMany`（0 は全員 NPC の部屋。core#179）、9 つの値 `FieldTooSmall`・`FieldNotGreaterThan` とボード `FieldNotFound`、席の番号 `FieldOutOfRange` → アバターとデッキ `FieldNotFound`（NPC の席は、アバターが選べるときだけデッキを確かめる））
  - **read model**: `rooms`（購読者 1016。鍵 `room_id`、絞り込みと並べ替えに `owner_player_id`・`status`・`registered_at`、表示は `metadata`＝名前・席・対戦ルール・準備完了の人を公開 ID で）。アバター・デッキ・ボードの名前は書き写さず、読むときに `avatars`・`decks`・`npc_avatars`・`npc_decks`・`boards` から引く。入れるのは今は作った人だけなので、自分の部屋は持ち主で絞る
  - **操作**（登録済みのプレイヤーだけ。変える操作は `revision` を受け取り、結果は `id` と新しい `revision` だけ）: `createRoom`（名前を受け取る。誤りは `ValidationErrors`＝`FieldRequired`・`FieldTooLong`。アバターとデッキを 1 つ以上持っていなければ `RoomRequirementsNotMetError { missing }`＝足りないもの `AVATAR`・`DECK` の一覧。画面は `Player.roomRequirements` で先に出し分ける。core#104）・`renameRoom`・`changeRoomSeats`・`changeRoomMatchRules`・`changeRoomSeatChoice`・`publishRoom`・`declareRoomReady`・`declareRoomNext`（対戦の後に続けるか終えるかを選ぶ。次を決める間だけ、1 人 1 回。すでにしていれば `RoomAlreadyDeclaredNextError`。終えると休止中）・`resumeRoom`（休止中の部屋を準備中に戻す。作った人だけ）・`closeRoom`。エラーは `RoomNotFoundError`（無い・入っていない部屋）・`RevisionConflictError`・`RoomStatusNotAllowedError`・`RoomSeatsNotDecidedError`・`RoomConditionLockedError`・`RoomNotResponsibleError`・`RoomAlreadyReadyError`・`RoomConditionsNotDecidedError`。問い合わせは `myRooms(first, after)`（自分が入っている部屋を新しい順に。閉じた部屋は出さない）と `room(id)`（名前・状態・revision・参加者と準備完了・席ごとの種類と座っている人と選んだアバター・デッキ（名前つき）・対戦ルール（ボードの名前と 9 つの値）。入っていない人には `RoomNotFoundError`。閉じた部屋も読める）。`room(id)` だけが、見ている人にできる操作 `Room.capabilities { changeSeats changeMatchRules publish declareReady declareNext resume close rename }` と席ごとの `RoomSeat.choiceChangeable` を返す（一覧 `myRooms` では null）。画面は担当・公開前に決めたものの固定・準備完了の条件を自分で判断せず、この値で出し分けるだけにする。値は Decide が通る `check` と同じ関数（`room.CapabilitiesOf`）で判断し、read model ではなくイベントストアから読み直した集約の状態に当てる（`query.RoomCapabilitiesLoader`。公開前に決めた印が read model に無く、読み替えると決まりが 2 か所になるため）
- **対戦**（core#71）: 集約 `match`（game のサービス。種別 3000。1 対戦 1 集約）。部屋の最後の準備完了で、部屋が `MatchStartedEvent{Match}` を出して対戦中 `PLAYING` になり、それを受けたポリシー `match_start`（購読者 1017。部屋のイベントを購読）が、別のトランザクションで対戦を作る（1 つのトランザクションで変える集約を 1 つにするため）。対戦の ID だけは `declareRoomReady` が同じトランザクションで先に取って部屋のイベントに入れる（`Room.StartsMatchOnReady` が true のときだけ。部屋から対戦をすぐ引け、ポリシーが二度動いても同じ対戦になる）。対戦は部屋の ID を持たない（部屋のイベントが対戦の ID を持つので循環する）。ポリシーは部屋の状態（席の選択・対戦ルール）から、`StartCommand` を作る: 参加者は席の順で、デッキのカードは read model から game の内部 ID に引き直して写し（プレイヤーのデッキは `decks`、NPC のデッキは `npc_decks`。デッキの集約はカードを持たないため。公開中かは見ない。`repository.MatchSourceReader`）、ボードの形は `boards` から写し、ルールは部屋の対戦ルール 9 つの値と全体のルールの手札の決まり。乱数の元（`match.Random`）は対戦ごとに `crypto/rand` の種から作る（`math/rand/v2` の ChaCha8）。`Decide` は順番（参加者の並びを無作為に混ぜる。順番を決める場面は画面に出さないので、サイコロの振り合いにはしない。core#100）・山札の並び・手札を決めて `CreatedEvent`・`TurnOrderDecidedEvent`・`DrawPilesShuffledEvent`・`HandsDealtEvent` にし、混ぜた並びはイベントに残す。もう始まっていれば何もしない。対戦中の部屋は条件を変えられず、閉じられない（`RoomStatusNotAllowedError`）。read model は作らず、`Query.match(id)` と `Room.match` はイベントストアから読んだ集約の状態から返す（`query.MatchHandler`。組み立ての決まりを 1 か所にするため）。参加したプレイヤーだけが読め、ほかの人は `MatchNotFoundError`。`Match` は版・ラウンド・始めた時点のルールと盤面の写し・参加者（席の順。種類・アバター・位置・魔力・手札・山札の枚数（並びと中身は見せない）・捨て札（使った・捨てた・倒された・手放したカード。誰でも見られる）・順番）・順番を決めたサイコロ・今の番の参加者を返す。`Room.match` は詳細（`room`）だけが返し（一覧は null）、ポリシーが対戦を作るまでの間は null。対戦が始まると、番の人は段階（`phase`。引く（山札が空なら捨て札を混ぜて山札にしてから） → 振る → 分かれ道なら選ぶ → ターンを終える（手札が上限を超えていれば、上限まで捨ててから。core#148））に合う操作（`drawMatchCard`・`discardMatchCard`・`rollMatchDice`・`chooseMatchPath`・`endMatchTurn`。`MatchHandler`）を 1 つずつ行い、NPC の番はポリシー `match_npc_turn`（購読者 1018。対戦のイベントを購読）が進める。受けたイベントが最新でなければ（1 つの操作で出た前のイベント）何もせず、今の番が NPC なら、思考パターン（`npcdecision.Choose`。2026-11-17 オーナー。core#179・core#187・core#190・core#191）。配置・侵略・攻める・守る・手放す・領地コマンド・終わりの段階は採点で選ぶ: `Match.ActionChoices` の種類と対象の組みを候補に全部並べ、候補ごとに今の状態の写しにコマンドを当てた後の状態（戦闘になる候補は戦闘が決まるまで。自分は一番よいアイテム、相手は自分に一番悪いアイテム・援護を出すとし、戦闘の乱数は 8 回当てて平均）で採点基準（`npcmindset.Criterion`。自分の総魔力・相手の総魔力の平均・自分の領地の数 × 土地の基本の値）の値（額のまま。0〜1 にそろえない）に基準ごとの重み（`npcmindset.CriterionWeights`）を掛けて足し（相手の総魔力は引く）、全員に同じ重みで、クリーチャーの消耗（自分の領地のクリーチャーが判断を始めたときより弱った割合 × その領地の価値。今は HP の減りだけ）と空けた土地（判断を始めたときにレベル 2 以上だった自分の領地が空いたら、その価値）と守備評価（自分の領地のうち、今の HP ＋ 地形効果が相手の手札で一番強い攻め（クリーチャーの AT ＋ その相手の手札で一番強い武器）以下のものの価値。手札の防具・援護は数えない。core#194）を引き、点の一番高い候補（同じ点なら均等）を選ぶ。分かれ道の行き先は、行き先ごとに止まった後の一番よい候補の点まで進めて比べる（目が出た後なので隠れた情報を見ない。先読みは止まったマスの行動まで）。振る前の段階は、振るとスペルを、出る目をすべて同じ重さで数えた、止まった後の一番よい候補の点の平均で比べる（サイコロを先に見ないため。複数振るときは目の合計ごとにまとめる。先読みの中の戦闘の見積もりは 2 回。スペルの候補は魔力を得る・ダメージ・自分にかけるサイコロのスペルで、カードを引く・相手にかけるサイコロのスペルは使わない。魔力を得る・ダメージは目の出方を変えないので先読みせず使う前後の点の差を足し、倒せないダメージは手札で一番強い攻めで取れるようになった相手の領地の価値を足す。core#143）。引く・捨てるの段階は、後の状態を当てると山札の順を先に見ることになるので採点せず、行動の種類を重み（`npcmindset.ActionWeights`。種類ごとの 0 以上の整数で、0 は選ばない。選べる種類がすべて 0 なら均等）に比例して選び、次にその種類の対象を均等に選ぶ。重みは、対戦を始めるときに NPC の参加者へ写した思考パターンの値（`match.NPCMindset`。マスタは `npc_mindset`。core#188）。採点基準の重みがすべて 0 なら、消耗・空けた土地・守備評価も数えず、採点の段階も候補から均等に選び、振る前も種類の重みで選ぶ（完全ランダム）が選んだ操作を 1 つだけ行う。その操作で出たイベントがまたポリシーを動かすので、NPC の番が続いても最後まで進む。保存の版の衝突はほかが先に進めたものとして成功にする。対戦の進みは `Subscription.matchProgress(id)`（core#69。SSE＝graphql-sse。同じ入口 `/game/graphql` に、Accept を `text/event-stream` にして POST し、認証は今と同じ Authorization ヘッダーの JWT）で、対戦の公開 ID・最新の revision・その版のイベントの起きた時刻だけを送る。つないだ直後に今の版を送り、その後は一定の間隔（本番 1 秒。`game.Config.MatchProgressInterval`）ごとに DB から読み直し、変わらなくても送る（版が進んだことも、この読み直しで知る。何も流れない時間で切る中継にも切られない。イベントの通知を受けて読み直す形は、DB の LISTEN/NOTIFY をやめたので無くした。core#198）。購読者ごとに最新の版だけを送り、遅れても間の版はまとまる。全員（プレイヤー）が戦利品を受け取り終えた版（`AllRewardsReceivedEvent`）を送ってから閉じる（対戦が終わっただけでは閉じない。受け取らないまま離れた人がいると閉じない）。無い・参加していない対戦は `MatchNotFoundError` を 1 回送って閉じる（結果は `MatchProgress` / `MatchNotFoundError` / `PlayerNotRegisteredError`）。その台につないでいる購読者に `query.MatchProgressBroker` が配る。止めるときは `http.Server` の `RegisterOnShutdown` で購読を先に閉じる（つなぎっぱなしの接続でシャットダウンの時間を使い切らないため）。画面は手元の版と比べ、進んでいれば `Query.matchEvents(id, after)`（`after` より後のイベントを古い順にすべて。ページ分けしない。結果は `MatchEventList` / `MatchNotFoundError` / `PlayerNotRegisteredError`）で差分を読む。イベントは interface `MatchEvent { revision occurredAt }` を実装する種類ごとの型（`MatchCardDrawnEvent` 等。ターンのイベントは `participant`＝`Match.participants` の何番目か）で、山札の並び（`MatchDrawPilesShuffledEvent`）は項目を持たない。イベントストアからその対戦のイベントを読んで写す。**対戦の後の戦利品**（core#103）: 終わっても段階は `ENDED` のまま、プレイヤーごとに受け取ったか（`ParticipantState.Reward`）を持つ。終わった後にプレイヤーが `chooseMatchRewardPack(id, revision, pack)`（`ChooseRewardPackCommand`。番は無く、全員が同時に選べる。NPC は選べず配られない。1 人 1 回で、受け取り済みは `MatchRewardAlreadyReceivedError`、選べないパックは `FieldNotFound`、終わっていなければ `MatchPhaseNotAllowedError`）で選ぶと、Decide が、そのプレイヤーの順位の枚数（`Rules.RewardCardsByRank`。順位より値が少なければ最後の値。決まりは `Rules.rewardCards` の 1 か所）を、application が読んで渡した候補（そのときの公開中のカード。始めるときに一覧は写さない）から乱数の元で重ならずに引き（候補が足りなければある分だけ。今のパックは既定の 1 つ `default` だけで、等しい出やすさ）、`RewardDrawnEvent{参加者, パック, カード}` に残す。最後のプレイヤーが受け取ると続けて `AllRewardsReceivedEvent`。選べるパックの一覧と順位ごとの枚数は、対戦を始めるときに `CreatedEvent` の `Rules`（`RewardPacks`・`RewardCardsByRank`）に写す（全体のルールの `reward_cards_by_rank`。写されたのが古く空なら、始めるポリシーは写し直せば直る失敗として止まる）。`Match` は参加者ごとに `rewardReceived`・`rewardCards`、自分が今選べるパックの `rewardPacks`（キーと名前。終わった後でまだ受け取っていないときだけ）を返し、差分の query には `MatchRewardDrawnEvent`（カードは `rewardCards`。`cards` は `MatchHandsDealtEvent` の Int と型が食い違い、問い合わせが検証で断られるため）と `MatchAllRewardsReceivedEvent` が加わる。引いたカードは、ポリシー `match_reward`（購読者 1019。対戦のイベントを購読）が `RewardDrawnEvent` を受けて、そのプレイヤーの所持品に `CardsAcquiredEvent{カード, 出どころ}` で足す（出どころはどの対戦の戦利品か。所持品が受け取った対戦を覚えるので、二度動いても 1 回）。所持品の read model は無い。 **対戦の後**（core#70）: 対戦の後（core#70）: 全員が戦利品を受け取り終えた（対戦の `AllRewardsReceivedEvent`）ところで、ポリシー `room_match_finish`（購読者 1020。対戦のイベントを購読。`RoomMatchFinishHandler`）が部屋の `FinishMatchCommand{Match}` を動かし、`MatchFinishedEvent{Match}`（2911）で次を決める `DECIDING_NEXT` に進む（対戦中で、その部屋の今の対戦のときだけ。ほかは何もせず、ポリシーが二度動いても 1 回）。対戦の集約は部屋を持たない（循環するため）ので、対戦の ID から部屋は read model `rooms` で引き（`RoomReader.FindByMatch`）、投影の遅れで見つからなければ `ErrRoomOfMatchNotFound` で失敗してポリシーのやり直しに任せる。次を決める間に、部屋に入っている人が 1 人 1 回（変え直しは作らない）`DeclareNext`／`NextDeclaredEvent{Player, Continue}`（2912。`declareRoomNext(input: { id, revision, continue })`）で続けるか終えるかを意思表示する。誰かが終えるなら続けて `ClosedEvent` で閉じ、全員が続けるなら続けて `PreparationRestartedEvent`（2913）で準備中に戻る（準備完了と公開前に決めた印 `ChoiceLocked`・`MatchRulesLocked` が外れ、ボード・対戦ルール・席の選びを今の担当の決まりで変え直せる。席の並び（人数）は公開前だけのまま。プレイヤーが 1 人ならその意思表示ですぐ決まる）。できるかは `Capabilities.DeclareNext`（Decide と同じ `checkDeclareNext`）。投票（条件を変えるか・何を変えるか）と割れたときの決め方は、人が参加できるようになってから。部屋は read model `rooms` の `matches`（この部屋で始めた対戦の一覧。始めた順）を `Room.matches { id number }` で返し、対戦は `Match.roomId`・`Match.number`（部屋の投影が遅れて引けない間は null）で、どの部屋の何戦目かを返す。対戦の ID から部屋を引くのは `metadata -> 'matches'` の GIN 索引（`idx_rooms_matches`）と包含で引く。
- **スペル**（core#149）: サイコロを振る段階（`ROLLING`）で、振る前に `useMatchSpell(input: { id, revision, handIndex })` で手札のスペルを 1 ターンに 1 枚まで使える（コストの分の魔力を払い、スペルは捨て札に入り、効果を当てる。使った後もサイコロを振る）。使える手札（効果のあるスペルで、コストが今の魔力以下）は core が `Match.spellChoices` で返す。範囲の外の手札は `FieldOutOfRange`、範囲の中で使えないものは `FieldNotFound`（項目 `handIndex`）。効果はカードを引く・魔力を得る（（周回数 + 1）× 値）・サイコロを複数振る（振るとき n 個を同時に振り、合計の分だけ進む。`MatchDiceRolledEvent.dice` に 1 個ずつの目）・サイコロの目を固定する（振るとき決まった目になる）（この 2 つは対象のプレイヤーを `target` で選び（`Match.spellChoices` の `targets` から）、決まったターン数だけ効き続ける。1 人に 1 つまでで、新しく使うと上書き。かかった人が自分のターンを終えるたびに 1 減る。`MatchParticipant.lastingSpellEffect`、振るときに効いた効果は `MatchDiceRolledEvent.spellEffect`）・クリーチャーへのダメージ（自分のクリーチャーにも使える。対象の領地の位置を `targetPosition` で選ぶ。`targetPositions` から。0 になれば破壊）。効果の無いスペルは公開できない（`publishCard` の `SpellEffectRequiredError`）（studio の `changeSpellEffect` で準備中のスペルに入れる。カードは `Spell.effect`・`SpellCardInfo.effect` の union `SpellEffect` で読む）。イベントは `MatchSpellUsedEvent` と、続く効果のイベント（引いたカード等）。NPC も NPC の判断（`npcdecision`）が選べば使う（core#179）
- **配置と領地**（core#113）: 空いている土地（6 属性どれでも。拠点・チェックポイント・特殊なマスは除く）に止まると、段階が `PLACING` になる。番の人は `placeMatchCreature(input: { id, revision, handIndex })` で手札のクリーチャーを配置する（コストの分の魔力を払い、その土地が領地になり、そのままターンを終える）か、`endMatchTurn` で配置せずにターンを終える（「配置しない」の専用の操作は無い）。配置できる手札（クリーチャーで、コストが今の魔力以下）は core が `Match.placeChoices`（手札の番号）で返し、画面は判断しない。配置できるものが無くても `PLACING` に入る（選べるのはターンを終えるだけ）。範囲の外の手札は `FieldOutOfRange`、範囲の中で配置できないものは `FieldNotFound`（項目 `handIndex`）。盤面の領地は `Match.territories`（位置・持ち主の参加者の番号・配置したクリーチャー `MatchPlacedCreature { id card hitPoints }`。card は配置したときの写しの性能）。配置したクリーチャーは対戦の中で 1 体ずつ作る実体（`match.PlacedCreature`。対戦の中の通し番号の ID・元のカード・持ち主・配置したときの性能の写し・今の HP）で、戦闘の傷やスペルの効果をこの実体に足していく。イベントは `MatchCreaturePlacedEvent`（`CreaturePlacedEvent`。種別 3015）。ほかの人の領地・自分の領地に止まっても、今は何も起きない（通行料は core#128、侵略は core#114、交換は core#115）
- **通行料と総魔力**（core#128）: 土地の価値は、基本の値（`baseLandValue`）× レベルの倍率 × 連鎖の倍率（同じ持ち主の同じ属性の土地の数。無も連鎖し、複は 1）。他人の領地に止まると価値の 60% を自動で払う（通過は払わない）。足りなくても全額を払って魔力が負になり、段階 `RELINQUISHING` で自分の領地を `relinquishMatchTerritory` で手放して（価値の 80% を受け取り、土地のレベルは 1 に戻る。core#193）0 以上にする。領地が無く負のままなら魔力が枯渇し、開始時の魔力で拠点からやり直す（`MatchMagicDepletedEvent`）。勝ちと順位は総魔力（`Match.participants.totalMagic`。手持ちの魔力 ＋ 領地の価値の合計）で決める。倍率と割合は `game_rules` の `match` で、部屋では変えられない
- **選べる行動**（core#186）: 操作を待っている人が今選べる行動の種類を、core が `Match.actionChoices`（`[MatchAction!]!`。domain は `Match.ActionChoices()`）で返す。種類は mutation と 1 対 1（攻める・守るのアイテムを出す・出さないも分ける）で、ターンを終える・通行料を払う・アイテムを出さないのような「しない」の選択も入る。選ぶものが 1 つしかない段階（引く・振る 等）も入るので、画面と NPC は段階を見ずにこの一覧から選び、対象は種類ごとの選択肢（`placeChoices` 等）から選ぶ（どの段階でどの操作を選べるかの決まりを、`Decide` の外に持たせないため。2026-11-17 オーナー）。対象の選択肢が空の種類は入らない。一覧と `Decide` の判断が合っていることは、段階ごとの代表の状態で確かめている（`TestDecide_AcceptsExactlyTheActionChoices`）
- **プレイヤーの特定**: JWT が正しければ、プレイヤーに登録されていなくても拒否しない（初めての `registerPlayer` が登録するため）。誰のプレイヤーかは入力ではなく JWT の (iss, sub) だけで決める

## イベントストア

DDD + CQRS + Event Sourcing（設計メモ）。参照プロジェクトの api の形に、設計メモの 6 節の修正点を反映し、さらに次の点を変えた（#7）。

- 種別のレジストリ（`domaindef.Registry`）はパッケージの変数にせず、起動時に読み込んで `identifier`・`eventstore` に渡す
- 種別名・イベント名は、型が宣言する（ID の `EntityType()`、イベントの `EventType()`）。種別の id と名前はコードの一覧（`domaindef.Types`）が決め、起動時に DB ごとに `domaindef.Sync` で足してから、`Registry.Verify...` で照合し、食い違えば起動しない（core#33）
- イベントのスキーマの版は、イベントの型が宣言する（`SchemaVersion()`）。読み込み時は保存された版を `Unmarshal` に渡す
- 集約を足したら: 種別の一覧（`domaindef.Types`）にその集約とイベントを足し、起動時の `Verify` と `domaindef` のテストにその集約の `Types()` を足す（表が要るときは、マイグレーションも足して `make migrate-hash`・`make migrate`・`make gen-orm`）

中身を確かめるときは、種別の id を名前に展開した確認用の VIEW（`domain_entity_view`・`domain_event_view`・`domain_event_type_view`）を使う（アプリからは使わない）。

テストは `TEST_DB_DSN` のサーバーだけを使い、開発の core の DB（core_studio・core_game）には触らない（core#33）。DB を使うときは、パッケージごとにどちらか一方にそろえる（パッケージを見れば、共有の core_test に触るかがわかるように）。

- `rdbtest.Tx`: 共有の core_test で、テストの終わりに rollback する。1 つのトランザクションで済むパッケージ（domaindef・constraint・eventstore 等）
- `rdbtest.NewDatabase`: テンプレートの DB（`core_template`）から自分だけの DB を複製する（テストの終わりに消える）。commit するパッケージ（同時実行・HTTP のリクエスト・イベント駆動）と、ほかのデータが無いことを前提にするパッケージ（studio/app/command・studio/infrastructure/repository・eventdriven・platform/rdb）

共有の core_test に commit すると行が残り、ほかのテストの前提を崩すため、commit する道具（`Open`）は外に出さない。

結合テスト（tests/integration）は、`TestMain` で `rdbtest.CloneDatabase` により studio 用・game 用の DB を複製し、`internal/wiring` で組み立てたアプリ（Hub を含む）と共有して並列に流す。core_test とテンプレートは `make test`（`migrate-template`）と CI が、`tools/createdb` で作ってマイグレーションと種別（`tools/synctypes`）を流しておく。テストの種類と DB の使い分けの議論は core#9。

## テスト用環境（compose.test.yaml）

game / studio のテスト用に、使い捨ての core と DB を起動する compose。利用側の compose から include して使う。

- core は本番用イメージ（`.build/Dockerfile`、distroless）で動かす。air は使わない
- ホストにポートを公開せず、共有ネットワークにも参加しない。開発用の core と同時に起動できる
- DB のデータは tmpfs に置き、終了とともに破棄する

単体で試す場合:

```bash
docker compose -p core-test -f compose.test.yaml up -d --build --wait
docker compose -p core-test -f compose.test.yaml down -v
```

## リリースとイメージ配布（CI）

| パイプライン | ジョブ | 内容 |
|---|---|---|
| マイルストーンのブランチに向かう MR（Issue の MR） | check（手動） | ふだんは実行せず、手元の `make lint`・`make test` で確かめる。パイプラインは skipped になり、「スキップされたパイプラインを成功とみなす」の設定でマージできる。CI の手順を変えたとき等、CI で確かめたいときだけ手で動かす（失敗するとマージできなくなる） |
| main に向かう MR（マイルストーンの MR） | check | `make lint` → `make test` 相当を 1 つのジョブで順に流す（GitLab のコンピューティング時間を短縮するため、ジョブごとの準備を 1 回にする。lint で落ちたら test は流さない。core#79）。Go のモジュールとビルドの結果を GitLab の cache（`.cache-ci`。鍵は go.sum と GO_VERSION）に持ち、毎回のダウンロードとコンパイルを省く（core#78） |
| main に向かう MR | build-mr（手動） | `registry.gitlab.com/aimerzarashi/diecardomain/core:mr-<MR番号>` と `.../core/migrate:mr-<MR番号>` に push |
| main | release | semantic-release がコミットからバージョンを決め、タグ（`v1.2.0`）と GitLab リリースを作る。リリース対象のコミットが無ければ何もしない。入った MR・Issue へのコメント（どの版で入ったか）は書かない（`.releaserc.json` の `successCommentCondition: false`。書くと GitLab の回数の制限にかかることがあるため。core#77） |
| タグ（`v*`） | deploy | Docker Hub の `diecardomain/core:<タグ>`・`:latest` と `diecardomain/core-migrate:<タグ>`・`:latest` に push |

バージョンは Conventional Commits で決まる（`feat:` → マイナー、`fix:` / `perf:` → パッチ、`BREAKING CHANGE` → メジャー）。

マイルストーンのブランチに向かう Issue の MR では check のジョブを手動にして、ふだんは実行しない（手元の `make lint`・`make test` で確かめる。GitLab のコンピューティング時間を Issue ごとに使わないため）。手動のジョブだけのパイプラインは skipped になり、「スキップされたパイプラインを成功とみなす」の設定でマージできる（「パイプラインが成功する必要がある」の設定は、main に向かう MR の歯止めとして残す）。main への push では lint・test を流さない（直前の main に向かう MR で同じ中身を確かめているため）。main は直接 push できない設定（保護ブランチの push は No one）にして、すべての変更が main に向かう MR の check を通るようにしている（core#30・core#33）。

## カスタムリンター（tools/linter）

参照プロジェクトの api のカスタムリンターを移植したもの（#8）。`make lint` と CI の check のジョブ（lint の手順）で `go run ./tools/linter ./...` を実行する。対象の設定は `tools/linter/main.go` に書く（`make lint` と CI で同じ設定にするため）。

| 検査 | 内容 |
|---|---|
| factory_enforcer | `internal` の値の型（`type Xxx string` 等）を、ほかのパッケージで型変換・生の値の代入で作ることを禁止し、生成関数（`NewXxx`）を使わせる。internal 全体を対象にするのは、値の型を足したパッケージを対象に入れ忘れないため。テストも対象（検証を通らない値でテストしないため）。生成コード（先頭に `Code generated ... DO NOT EDIT.` のあるファイル。sqlboiler・gqlgen 等）は自動で除く（生成関数を持たず、手で直せないため） |
| import_alias_forbidder | core の中のパッケージを別名で import することを禁止する（外部のライブラリは名前の衝突で別名が要るため対象外）。生成コードは調べない |
| testify_msgandargs_forbidder | testify の検査にメッセージを付けることを禁止する（テストの名前で仕様がわかるようにするため） |
| test_context_enforcer | テストで `context.Background()`・`context.TODO()` を使わず `t.Context()` を使わせる |
| trun_naming_enforcer | サブテスト（`t.Run`）の名前を、英小文字のスネークケース（`[a-z0-9]` を `_` でつなぐ）にし、兄弟（同じテーブル・同じ親）で重複させない。文字列リテラルの名前だけを調べる（入力から作る名前は調べない） |

サブテストの名前は、Google の Go スタイルガイドに沿って、文章ではなく識別子のように付ける（例: `blank_subject`、`rejects_blank_issuer`）。その行の条件（と期待する結果）を表し、詳しい説明は失敗時のメッセージに書く。
`go test -run` で絞り込みやすく、テストの実行器が空白を `_` に置き換えて読みにくくならず、`/` が絞り込みの区切りと衝突しないため。
サブテストは、同じ振る舞いを入力を変えて確かめるテーブル駆動のときだけ使い、1 つの振る舞いは 1 つのテスト関数（`Test<対象>_<振る舞い>`）に書く。

参照の api の「正常系/」「異常系/」で始める規則は、`/` を含むうえ、分類は付いても何を確かめるかが名前に出ないため採らなかった。
名前に中身があるか（`case1` のような名前でないか）はレビューで見る。中身の無い名前の一覧をリンターに持つと、一覧を育て続けることになるため。

## DB マイグレーション

[Atlas Community Edition](https://atlasgo.io/community-edition)（`arigaio/atlas:1.3.5-community`）で、`migrations/NNNN_name.sql` のうち未適用のものだけを番号順に適用する。
core・studio・game で同じ形式・同じ実行役にそろえている（方針は #5）。

| ファイル | 内容 |
|---|---|
| `migrations/NNNN_name.sql` | PostgreSQL の SQL（手で書く） |
| `migrations/atlas.sum` | Atlas が作るハッシュの一覧。SQL と一緒にコミットする |
| `migrations/BASELINE` | 並びをどの作り直しから始めたかの印（1 行目）。`scripts/check-migrations.sh` が読む |
| `local/migrate/Dockerfile`・`atlas.hcl` | マイグレーション用イメージ（Atlas + migrations）。DB の接続先は実行時に `DATABASE_URL` で渡す |

### 追加の手順

1. `migrations/` に、その時点の最大の番号 + 1 で SQL を置く
2. `make migrate-hash` で `atlas.sum` を作り直す
3. `make migrate` で開発用の DB に適用する
4. SQL と `atlas.sum` を一緒にコミットする

### 決まり

- ファイル名は `NNNN_name.sql`（番号は 4 桁の数字、名前は小文字・数字・`_`）。Atlas は最初の `_` までを番号として読む
- 表の作り（DDL）だけを書き、studio 用・game 用の両方の DB に同じものを流す。種別・購読者の行は入れない（コードの一覧から、core が起動時に入れる。core#33）
- 追加のみ。down は無い。誤りは新しいマイグレーションで直す。適用済みのファイルは変更・削除・改名しない
- 例外として、リリース前（本番の DB ができる前）に限り、並びを作り直してよい。作り直したら `migrations/BASELINE` の 1 行目を書き換える（`check-migrations.sh` は比較元とこの行が違えば比べ合わせを飛ばす）
- マージで `atlas.sum` が衝突したら、自分のファイルの番号を付け直して `make migrate-hash` し直す
- トランザクション内で実行できない文（`CREATE INDEX CONCURRENTLY` 等）は、ファイルの先頭に `-- atlas:txmode none` を書き、**直後に空行を入れる**（空行が無いと指示が無視され、トランザクション内で実行されて失敗する）

  ```sql
  -- atlas:txmode none

  CREATE INDEX CONCURRENTLY cards_name_idx ON cards (name);
  ```

### Atlas が保証すること

- 何度実行しても、未適用のものだけを適用する。複数で同時に実行しても 1 回だけ適用される（ロック）
- 1 ファイルを 1 トランザクションで適用する。途中で失敗したらそのファイルの変更は残らず、未適用のまま止まる
- 番号の抜け（適用済みより小さい番号を後から足す）はエラーで止める
- `atlas.sum` と食い違うファイル（`make migrate-hash` のし忘れ）は「checksum mismatch」で止める
- 記録は `atlas_schema_revisions.atlas_schema_revisions` テーブル。実行時間はジョブのログ（CLI の出力）で確認する（`execution_time` 列の値は CLI の表示と合わず、意味を確認中）

### Atlas が検出しないこと（`scripts/check-migrations.sh` で補う）

Atlas は以下を黙って通す（`migrate validate` / `migrate lint` でも検出しない）ため、`make lint` と CI の check のジョブ（lint の手順）で検査する。
適用済みファイルの変更は、比較元からの差分で見る（`make lint` は origin/main との分岐点、CI は main に向かう MR の対象ブランチとの分岐点）。main は直接 push できない設定のため、MR を経ない変更は無い。lint が通らなければ build-mr も動かない。

| 検査 | Atlas に任せた場合 |
|---|---|
| 番号の重複 | 後のファイルが適用されないまま status が OK になる。未適用同士の重複は片方だけ適用して panic する |
| 適用済みファイルの変更・削除・改名（分岐点からの差分） | `atlas.sum` を作り直されると apply は何もせず通り、DB とファイルが食い違う |
| 比較元の最大より小さい番号の追加 | 空の DB に全部を適用するテストは通り、本番（適用済みの DB）で初めて out of order で止まる |
| ファイル名の形式 | `0002_5_x.sql` は番号 `0002` と読まれ、重複になる |
| 指示行の直後の空行 | `-- atlas:txmode none` が無視される |

| 環境 | 実行方法 |
|---|---|
| 開発（compose.yaml） | core-migrate-studio・core-migrate-game サービス（migrations をマウント）が core の起動前に 1 回実行。`make migrate`（種別の行も入れる） |
| テスト用（compose.test.yaml） | core-migrate-studio・core-migrate-game サービス（マイグレーション用イメージ） |
| CI | check のジョブ（test の手順）で Atlas（v1.3.5）を取得し、適用してから go test |
| リリース・本番 | タグのパイプラインで `diecardomain/core-migrate:<タグ>` を Docker Hub に push。本番では core より先に、studio 用・game 用の DB それぞれの `DATABASE_URL` を渡してジョブとして実行する |
