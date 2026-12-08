-- ゲーム全体のルールと、studio でマスタを作るときの決まりの read model。行はルールごとで、値はイベントから導く。
-- 検索に使う値は列に、表示に使う値は metadata に持つ。同じ値が両方に要れば両方に持つ。

CREATE TABLE game_rules (
  game_rules_id UUID PRIMARY KEY,
  normalized_name TEXT NOT NULL,
  registered_at TIMESTAMP WITH TIME ZONE NOT NULL,
  updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
  metadata JSONB NOT NULL
);

COMMENT ON TABLE game_rules IS 'ゲーム全体のルールの read model。game には make publish-master が写す';
COMMENT ON COLUMN game_rules.game_rules_id IS 'ルールの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN game_rules.normalized_name IS '比べ方をそろえた名前。名前でルールを引くのに使う。名前の登録を当てる前は空';
COMMENT ON COLUMN game_rules.registered_at IS '登録した日時。イベントの発生時刻';
COMMENT ON COLUMN game_rules.updated_at IS '最後に変わった日時。イベントの発生時刻';
COMMENT ON COLUMN game_rules.metadata IS '表示に使う値。項目と形は studio の readmodel.GameRulesMetadata の json のタグが決める';

CREATE INDEX idx_game_rules_normalized_name ON game_rules (normalized_name);

CREATE TABLE studio_rules (
  studio_rules_id UUID PRIMARY KEY,
  normalized_name TEXT NOT NULL,
  registered_at TIMESTAMP WITH TIME ZONE NOT NULL,
  updated_at TIMESTAMP WITH TIME ZONE NOT NULL,
  metadata JSONB NOT NULL
);

COMMENT ON TABLE studio_rules IS 'studio でマスタを作るときの決まりの read model。game には写さない';
COMMENT ON COLUMN studio_rules.studio_rules_id IS 'ルールの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN studio_rules.normalized_name IS '比べ方をそろえた名前。名前でルールを引くのに使う。名前の登録を当てる前は空';
COMMENT ON COLUMN studio_rules.registered_at IS '登録した日時。イベントの発生時刻';
COMMENT ON COLUMN studio_rules.updated_at IS '最後に変わった日時。イベントの発生時刻';
COMMENT ON COLUMN studio_rules.metadata IS '表示に使う値。項目と形は studio の readmodel.StudioRulesMetadata の json のタグが決める';

CREATE INDEX idx_studio_rules_normalized_name ON studio_rules (normalized_name);
