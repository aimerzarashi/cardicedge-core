-- DCB を入れる表の案。core#218 で決めている。説明は internal/eventstore/README.md の「表」。
-- マイグレーションにはまだしていない。方針が決まったら、後続の Issue でマイグレーションの並びを作り直し、このファイルを migrations に置き換える。
-- タグの持ち方は議論中で、ここでは仮にタグの辞書の表 domain_tags を置く。README の議論中の点 J。

-- 種別の行は、コードの一覧 internal/domaindef/catalog.go から起動時に入れる。id は自動で振らない。
CREATE TABLE domain_entity_types (
  id SMALLINT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE
);

COMMENT ON TABLE domain_entity_types IS 'entity の種別';

CREATE TABLE domain_event_types (
  id SMALLINT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE
);

COMMENT ON TABLE domain_event_types IS 'イベントの種別。名前は過去形の事実にする';

-- タグの種類。境界の種類ごとに 1 つ置く。行は起動時にコードの一覧から入れる。
CREATE TABLE domain_tag_types (
  id SMALLINT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE
);

COMMENT ON TABLE domain_tag_types IS 'タグの種類。例はデッキ、プレイヤーのデッキの名簿、マスタの名前';

-- 内部 ID と公開 ID の組。タグとは別のもので、ID の発行と公開 ID の引き直しに使う。
-- 追記専用。削除はイベントで表し、行は消さない。
CREATE TABLE domain_entities (
  id BIGSERIAL PRIMARY KEY,
  entity_type_id SMALLINT NOT NULL REFERENCES domain_entity_types(id),
  public_id UUID NOT NULL UNIQUE,
  created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE domain_entities IS '内部 ID と公開 ID の組。追記専用';
COMMENT ON COLUMN domain_entities.id IS '内部 ID。種類をまたいで重ならない通番';
COMMENT ON COLUMN domain_entities.public_id IS '外部に公開する ID';

-- タグの辞書。種類と値の組に id を振り、ほかの表は id で指す。
-- 初めてのタグは、追記と同じ取引で普通の INSERT で入れる。同時に入れて一意の制約に当たったら、衝突として取引ごとやり直す。
CREATE TABLE domain_tags (
  id BIGSERIAL PRIMARY KEY,
  tag_type_id SMALLINT NOT NULL REFERENCES domain_tag_types(id),
  value TEXT NOT NULL,
  UNIQUE (tag_type_id, value)
);

COMMENT ON TABLE domain_tags IS 'タグの種類と値の組。追記専用';
COMMENT ON COLUMN domain_tags.value IS 'タグの値。組み立て方はドメインが種類ごとに決め、ストアは中身を見ない';

-- id は採番の順で、commit の順には並ばない。順番の判定には使わない。
-- どの境界のイベントかは、タグで表す。entity の ID も版も持たない。
CREATE TABLE domain_events (
  id BIGSERIAL PRIMARY KEY,
  event_type_id SMALLINT NOT NULL REFERENCES domain_event_types(id),
  event_type_version INT NOT NULL,
  payload JSONB NOT NULL,
  -- DB の時刻ではなく、アプリが決めたイベントの発生時刻を入れる。順番の判定には使わない。
  occurred_at TIMESTAMP WITH TIME ZONE NOT NULL,
  traceparent TEXT
);

COMMENT ON TABLE domain_events IS 'すべてのイベント。どの境界のものかはタグで表す';
COMMENT ON COLUMN domain_events.event_type_version IS 'payload のスキーマの版';
COMMENT ON COLUMN domain_events.payload IS 'イベントの本体。メタ情報は含めない';
COMMENT ON COLUMN domain_events.occurred_at IS 'イベントの発生時刻。行を作った時刻ではない';
COMMENT ON COLUMN domain_events.traceparent IS '保存したときの W3C の traceparent。無ければ NULL';

-- イベントに付けたタグと、タグごとの版。今の aggregate_version を、集約からタグに移したもの。
-- 版は Decide が付け、ストアは入れるだけ。同じタグの同じ版がもうあれば一意の制約に当たり、先を越されたことをここで知る。
CREATE TABLE domain_event_tags (
  event_id BIGINT NOT NULL REFERENCES domain_events(id),
  tag_id BIGINT NOT NULL REFERENCES domain_tags(id),
  version BIGINT NOT NULL CHECK (version >= 1),
  PRIMARY KEY (event_id, tag_id),
  UNIQUE (tag_id, version)
);

COMMENT ON TABLE domain_event_tags IS 'イベントに付けたタグと、そのタグの中での版';
COMMENT ON COLUMN domain_event_tags.version IS 'そのタグの中で何番目のイベントか。1 から隙間なく増える';

-- タグのイベントを読むときに使う。版の順と最大の版は、一意の制約の索引で引く。
CREATE INDEX idx_domain_event_tags_tag_event ON domain_event_tags (tag_id, event_id);

-- 以下は購読者の表。投影とポリシーが、タグごとにイベントを受け取る。
-- 単位は購読者とタグの組。進み具合は、そのタグで最後に処理した版で持つ。今の集約の版と同じ考え。

-- 行は起動時にコードの一覧から入れる。id は自動で振らない。
CREATE TABLE event_subscribers (
  id SMALLINT PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('projection', 'policy')),
  name TEXT NOT NULL,
  UNIQUE (kind, name)
);

COMMENT ON TABLE event_subscribers IS 'イベントの購読者。行は起動時にコードの一覧から入れる';

-- 購読者は、単位にするタグの種類と、受け取るイベントの種別を宣言する。
-- イベントの種別で絞るので、ほかの境界のイベントに同じタグが付いても、その購読者には届かない。
CREATE TABLE event_subscriptions (
  subscriber_id SMALLINT NOT NULL REFERENCES event_subscribers(id),
  tag_type_id SMALLINT NOT NULL REFERENCES domain_tag_types(id),
  event_type_id SMALLINT NOT NULL REFERENCES domain_event_types(id),
  PRIMARY KEY (subscriber_id, tag_type_id, event_type_id)
);

COMMENT ON TABLE event_subscriptions IS '購読者が単位にするタグの種類と、受け取るイベントの種別。行は起動時にコードの宣言に合わせる';

-- まだ処理していない単位。イベントストアが追記と同じ取引で入れる。
CREATE TABLE event_subscriber_pending (
  subscriber_id SMALLINT NOT NULL REFERENCES event_subscribers(id),
  tag_id BIGINT NOT NULL REFERENCES domain_tags(id),
  version BIGINT NOT NULL,
  PRIMARY KEY (subscriber_id, tag_id)
);

COMMENT ON TABLE event_subscriber_pending IS 'まだ処理していない購読者とタグの組。処理した版以下なら、処理と同じ取引で消す';
COMMENT ON COLUMN event_subscriber_pending.version IS 'そのタグに入った、購読するイベントのうち最新の版。処理した印ではない';

CREATE TABLE event_subscriber_checkpoints (
  subscriber_id SMALLINT NOT NULL REFERENCES event_subscribers(id),
  tag_id BIGINT NOT NULL REFERENCES domain_tags(id),
  last_version BIGINT NOT NULL,
  updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
  PRIMARY KEY (subscriber_id, tag_id)
);

COMMENT ON TABLE event_subscriber_checkpoints IS '購読者とタグの組ごとの進み具合。行は 1 件以上処理したときだけある';
COMMENT ON COLUMN event_subscriber_checkpoints.last_version IS 'そのタグで最後に処理した版。今より大きいときだけ書く';
COMMENT ON COLUMN event_subscriber_checkpoints.updated_at IS '最後に処理した時刻。書き込む SQL が入れる';

-- ポリシーの失敗の記録。間隔を空けて流し直し、上限を超えたら止める。
CREATE TABLE event_subscriber_failures (
  subscriber_id SMALLINT NOT NULL REFERENCES event_subscribers(id),
  tag_id BIGINT NOT NULL REFERENCES domain_tags(id),
  failure_count INTEGER NOT NULL CHECK (failure_count >= 1),
  last_failed_at TIMESTAMP WITH TIME ZONE NOT NULL,
  PRIMARY KEY (subscriber_id, tag_id)
);

COMMENT ON TABLE event_subscriber_failures IS 'ポリシーの、購読者とタグの組ごとの失敗の記録';
