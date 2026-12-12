-- イベントストアの表。考え方は internal/eventstore/README.md。購読者の表は 0002。

-- 種別の行は、起動時にコードの一覧から入れる。id は自動で振らない。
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

-- タグは判断の境界だけを表す。読む側はタグでなくイベントの種別で受け取る。
CREATE TABLE domain_tag_types (
  id SMALLINT PRIMARY KEY,
  name TEXT NOT NULL UNIQUE
);

COMMENT ON TABLE domain_tag_types IS 'タグの種類。判断の境界ごとに 1 つ置く';
COMMENT ON COLUMN domain_tag_types.name IS 'リソースの名前に Tag を付けた名前。例は OperatorTag';

-- 追記専用。削除はイベントで表し、行は消さない。
CREATE TABLE domain_entities (
  id BIGSERIAL PRIMARY KEY,
  entity_type_id SMALLINT NOT NULL REFERENCES domain_entity_types(id),
  public_id UUID NOT NULL UNIQUE DEFAULT gen_random_uuid(),
  created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

COMMENT ON TABLE domain_entities IS '内部 ID と公開 ID の組。追記専用';
COMMENT ON COLUMN domain_entities.id IS '内部 ID。種類をまたいで重ならない通番';
COMMENT ON COLUMN domain_entities.public_id IS '外部に公開する ID';

-- id は採番の順。同じタグの中では commit の順と一致するが、タグをまたいだ順には使わない。
-- どの境界のイベントかはタグで表し、entity の ID も版も持たない。
CREATE TABLE domain_events (
  id BIGSERIAL PRIMARY KEY,
  event_type_id SMALLINT NOT NULL REFERENCES domain_event_types(id),
  event_type_version INT NOT NULL,
  payload JSONB NOT NULL,
  occurred_at TIMESTAMP WITH TIME ZONE NOT NULL,
  traceparent TEXT
);

COMMENT ON TABLE domain_events IS 'すべてのイベント。どの境界のものかはタグで表す';
COMMENT ON COLUMN domain_events.event_type_version IS 'payload のスキーマの版';
COMMENT ON COLUMN domain_events.payload IS 'イベントの本体。メタ情報は含めない';
COMMENT ON COLUMN domain_events.occurred_at IS 'イベントの発生時刻。アプリが決めた時刻で、行を作った時刻ではない';
COMMENT ON COLUMN domain_events.traceparent IS '保存したときの W3C の traceparent。無ければ NULL';

-- Load と衝突の確かめに使う。
-- 辞書の表を置かず、種類と値を直に持つ。
-- 版はタグごとにイベントを数える。保存ごとに数えると同じ保存のイベントが同じ版になり、一意の制約を張れないため。
-- 同じタグの同じ版がもうあれば一意の制約に当たり、先を越されたことをここで知る。
-- 最大の版は、一意の制約の索引の端で引く。
CREATE TABLE domain_event_tags (
  event_id BIGINT NOT NULL REFERENCES domain_events(id),
  tag_type_id SMALLINT NOT NULL REFERENCES domain_tag_types(id),
  value TEXT NOT NULL,
  version BIGINT NOT NULL CHECK (version >= 1),
  PRIMARY KEY (event_id, tag_type_id, value),
  UNIQUE (tag_type_id, value, version)
);

COMMENT ON TABLE domain_event_tags IS 'イベントに付けたタグと、そのタグでの版。追記専用';
COMMENT ON COLUMN domain_event_tags.value IS 'タグの値。組み立て方はドメインが種類ごとに決め、ストアは中身を見ない';
COMMENT ON COLUMN domain_event_tags.version IS 'そのタグが付いたイベントの通し番号。1 から隙間なく増え、同じタグの中では commit の順と一致する';

-- 種別の id を名前に引き直して読むためのビュー。人が DB を調べるときに使う。
-- アプリは読まない。sqlboiler の生成からも外す。

CREATE VIEW domain_entities_view AS
SELECT
  e.id,
  et.name AS entity_type,
  e.public_id,
  e.created_at
FROM domain_entities e
JOIN domain_entity_types et ON et.id = e.entity_type_id;

COMMENT ON VIEW domain_entities_view IS 'domain_entities に種別の名前を添えたもの';

-- タグは種類の名前と値を「:」でつなぐ。アプリのログの書き方と同じ。
CREATE VIEW domain_events_view AS
SELECT
  e.id,
  et.name AS event_type,
  e.event_type_version,
  e.occurred_at,
  e.payload,
  ARRAY(
    SELECT tt.name || ':' || t.value
    FROM domain_event_tags t
    JOIN domain_tag_types tt ON tt.id = t.tag_type_id
    WHERE t.event_id = e.id
    ORDER BY tt.name, t.value
  ) AS tags,
  e.traceparent
FROM domain_events e
JOIN domain_event_types et ON et.id = e.event_type_id;

COMMENT ON VIEW domain_events_view IS 'domain_events に種別の名前と付けたタグを添えたもの';

CREATE VIEW domain_event_tags_view AS
SELECT
  t.event_id,
  tt.name AS tag_type,
  t.value,
  t.version
FROM domain_event_tags t
JOIN domain_tag_types tt ON tt.id = t.tag_type_id;

COMMENT ON VIEW domain_event_tags_view IS 'domain_event_tags に種類の名前を添えたもの';
