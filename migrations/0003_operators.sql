-- オペレーターの read model。行はオペレーターごとで、値はイベントから導く。
-- 検索と並べ替えに使う値は列に、表示に使う値は metadata に持つ。同じ値が両方に要れば両方に持つ。

CREATE TABLE operators (
  operator_id UUID PRIMARY KEY,
  registered_at TIMESTAMP WITH TIME ZONE NOT NULL,
  updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
  metadata JSONB NOT NULL
);

COMMENT ON TABLE operators IS 'オペレーターの read model';
COMMENT ON COLUMN operators.operator_id IS 'オペレーターの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN operators.registered_at IS '登録した日時。イベントの発生時刻';
COMMENT ON COLUMN operators.updated_at IS '最後に変わった日時。イベントの発生時刻。一覧を新しい順に並べるのに使う';
COMMENT ON COLUMN operators.metadata IS '表示に使う値。項目と形は studio の readmodel.OperatorMetadata の json のタグが決める';

-- 一覧を更新の新しい順に取る。同じ日時でも順が決まるよう operator_id を末尾に置く。
CREATE INDEX idx_operators_updated_at_operator_id ON operators (updated_at DESC, operator_id DESC);
