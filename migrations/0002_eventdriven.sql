-- 読む側（投影・ポリシー）に届ける表。考え方は internal/eventstore/README.md の「読む側」。
-- 購読者・購読の行はマイグレーションで入れず、起動時にコードの宣言から入れる。id は自動で振らない。

CREATE TABLE event_subscribers (
  id SMALLINT PRIMARY KEY,
  kind TEXT NOT NULL CHECK (kind IN ('projection', 'policy')),
  name TEXT NOT NULL,
  UNIQUE (kind, name)
);

COMMENT ON TABLE event_subscribers IS '投影とポリシーの名前と id の対応';

-- タグでは届けない。読む側はイベントの種別で受け取り、単位は payload から自分で決める。
CREATE TABLE event_subscriptions (
  subscriber_id SMALLINT NOT NULL REFERENCES event_subscribers(id),
  event_type_id SMALLINT NOT NULL REFERENCES domain_event_types(id),
  PRIMARY KEY (subscriber_id, event_type_id)
);

-- 保存のときに、イベントの種別から購読者を引く。
CREATE INDEX idx_event_subscriptions_event_type ON event_subscriptions (event_type_id);

COMMENT ON TABLE event_subscriptions IS '購読者が受け取るイベントの種別';

-- イベントストアが追記と同じ取引で入れ、購読者が処理したら消す。
-- 後から位置や時刻で拾うと、遅れて確定した小さい id を取りこぼすため、この表で届ける。
CREATE TABLE event_subscriber_inbox (
  subscriber_id SMALLINT NOT NULL REFERENCES event_subscribers(id),
  event_id BIGINT NOT NULL REFERENCES domain_events(id),
  PRIMARY KEY (subscriber_id, event_id)
);

COMMENT ON TABLE event_subscriber_inbox IS '購読者がまだ処理していないイベント。行は処理するまでのあいだだけある';

-- 行は失敗しているあいだだけある。回数が上限に達した行がデッドレターで、消すと続きから進む。
CREATE TABLE event_subscriber_failures (
  subscriber_id SMALLINT NOT NULL REFERENCES event_subscribers(id),
  unit TEXT NOT NULL,
  failure_count INTEGER NOT NULL CHECK (failure_count >= 1),
  last_failed_at TIMESTAMP WITH TIME ZONE NOT NULL,
  PRIMARY KEY (subscriber_id, unit)
);

COMMENT ON TABLE event_subscriber_failures IS '購読者 × 単位ごとの、続けて失敗した回数と最後に失敗した時刻';
COMMENT ON COLUMN event_subscriber_failures.unit IS '購読者が payload から取り出した単位の鍵';

-- 人が DB を調べるためのビュー。アプリは読まない。sqlboiler の生成からも外す。

CREATE VIEW event_subscriptions_view AS
SELECT
  sub.kind AS subscriber_kind,
  sub.name AS subscriber_name,
  et.name AS event_type
FROM event_subscriptions s
JOIN event_subscribers sub ON sub.id = s.subscriber_id
JOIN domain_event_types et ON et.id = s.event_type_id;

COMMENT ON VIEW event_subscriptions_view IS 'event_subscriptions に購読者とイベントの種別の名前を添えたもの';

CREATE VIEW event_subscriber_inbox_view AS
SELECT
  sub.kind AS subscriber_kind,
  sub.name AS subscriber_name,
  i.event_id,
  et.name AS event_type,
  e.occurred_at
FROM event_subscriber_inbox i
JOIN event_subscribers sub ON sub.id = i.subscriber_id
JOIN domain_events e ON e.id = i.event_id
JOIN domain_event_types et ON et.id = e.event_type_id;

COMMENT ON VIEW event_subscriber_inbox_view IS 'event_subscriber_inbox に購読者とイベントの種別の名前を添えたもの';

CREATE VIEW event_subscriber_failures_view AS
SELECT
  sub.kind AS subscriber_kind,
  sub.name AS subscriber_name,
  f.unit,
  f.failure_count,
  f.last_failed_at
FROM event_subscriber_failures f
JOIN event_subscribers sub ON sub.id = f.subscriber_id;

COMMENT ON VIEW event_subscriber_failures_view IS 'event_subscriber_failures に購読者の名前を添えたもの';
