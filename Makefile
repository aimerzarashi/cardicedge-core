# 環境管理

# 共有ネットワーク（game 用の diecardomain-game・studio 用の diecardomain-studio）が無ければ作成してから起動する
.PHONY: up
up:
	@for network in diecardomain-game diecardomain-studio; do \
	  docker network inspect $$network >/dev/null 2>&1 || docker network create $$network >/dev/null; \
	done
	docker compose up -d --build --wait

# 停止して DB を破棄する（次回 up で migrations が最初から適用される）。Go のキャッシュ用ボリュームは残す
.PHONY: down
down:
	docker compose rm -sfv core-db
	docker compose down

# down に加えて、トレースとログ（otel-lgtm の名前つきのボリューム）と core-db のログのボリュームも消す。down では調べるために残している（core#82・core#83）
.PHONY: clean
clean: down
	docker volume rm -f diecardomain-otel-lgtm-data diecardomain-core-db-log

# 未適用のマイグレーションだけを Atlas で適用する（DB を作り直さずに、追加した migrations を反映する）。
# 種別の行はマイグレーションで入れず、コードの一覧から入れる（core は起動時にも入れるが、テストが core を起動せずに使うため。core#33）
.PHONY: migrate
migrate:
	docker compose run --rm core-migrate-studio
	docker compose run --rm core-migrate-game
	docker compose exec core go run ./tools/synctypes -env STUDIO_DB_DSN
	docker compose exec core go run ./tools/synctypes -env GAME_DB_DSN

# テストが使う DB（core_test）と、複製するテンプレート（core_template）を、無ければ作り、マイグレーションを流して種別の行を入れる
# （make test の前に必ず実行する）。テンプレートを core_test と分けるのは、テストが書き込む DB を複製すると、書き込みの途中を写しうるため
.PHONY: migrate-template
migrate-template:
	docker compose exec core go run ./tools/createdb -env TEST_DB_DSN -name core_test
	docker compose exec core go run ./tools/createdb -env TEST_DB_DSN -name core_template
	docker compose run --rm -e DATABASE_URL="postgres://core_user:core_password@core-db:5432/core_test?sslmode=disable" core-migrate-studio
	docker compose run --rm -e DATABASE_URL="postgres://core_user:core_password@core-db:5432/core_template?sslmode=disable" core-migrate-studio
	docker compose exec core go run ./tools/synctypes -env TEST_DB_DSN
	docker compose exec core go run ./tools/synctypes -env TEST_DB_DSN -dbname core_template

# migrations/ のファイルを足したら実行し、atlas.sum を作り直す（SQL と一緒にコミットする）
.PHONY: migrate-hash
migrate-hash:
	docker compose run --rm --no-deps --user $$(id -u):$$(id -g) core-migrate-studio migrate hash --dir file:///migrations

# 開発ツール

# GraphQL のスキーマ（internal/service/{studio,game}/presentation/graphql/*.graphqls）から gqlgen のコードを生成する。生成したコードもコミットする
.PHONY: gen-api
gen-api:
	docker compose exec core sh -c 'cd internal/service/studio/presentation/graphql && go tool gqlgen generate'
	docker compose exec core sh -c 'cd internal/service/game/presentation/graphql && go tool gqlgen generate'
	docker compose exec core go mod tidy

# マイグレーション済みの core-db から sqlboiler のモデル（internal/platform/orm/sqlboiler/models）を生成する。
# migrations を足したら make migrate の後に実行し、生成したコードもコミットする。
# 生成の道具は go.mod の tool で版を固定する（go install @latest にしない）。ドライバーは sqlboiler が PATH から探すため、ビルドしてパスで渡す
.PHONY: gen-orm
gen-orm:
	docker compose exec core sh -c 'go build -o /tmp/sqlboiler-psql github.com/aarondl/sqlboiler/v4/drivers/sqlboiler-psql && cd internal/platform/orm/sqlboiler && go tool sqlboiler --config sqlboiler.toml /tmp/sqlboiler-psql'
	docker compose exec core go mod tidy


# フォーマットを自動修正する（lint はファイルを書き換えないため、修正はこちらで行う）
.PHONY: fmt
fmt:
	docker compose exec core gofmt -w .

# gofmt（違反ファイルの検出のみ。書き換えない）、go vet、staticcheck、カスタムリンター（tools/linter）、migrations の検査（origin/main との分岐点からの変更も見る）
.PHONY: lint
lint:
	docker compose exec core sh -c 'files=$$(gofmt -l .); [ -z "$$files" ] || { echo "gofmt:"; echo "$$files"; exit 1; }'
	docker compose exec core go vet ./...
	docker compose exec core go tool staticcheck ./...
	docker compose exec core go run ./tools/linter ./...
	docker compose exec core scripts/check-gen-api.sh
	scripts/check-migrations.sh $$(git merge-base origin/main HEAD)

# テスト
.PHONY: test
test: migrate-template
	# 同時に動かすパッケージを 3 つにする。既定の 6 だと load が 6 コアの 4 倍を超え、ほかの作業と重なると E2E が落ちるため（core#137）
	docker compose exec core go test ./... -race -p 3
