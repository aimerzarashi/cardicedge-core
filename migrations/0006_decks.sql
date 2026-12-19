-- プリセットデッキと NPC のデッキの read model。デッキのイベントから投影が作る。
-- 検索・絞り込み・並べ替えに使う値は列に、表示に使う値は metadata に持つ。同じ値が両方に要れば両方に持つ。
-- 入れたカードは metadata に公開 ID と枚数だけ持ち、カード名・種類は書き写さない。読むときに cards から引く。
-- 削除したデッキは行ごと消す。

CREATE TABLE preset_decks (
  preset_deck_id UUID PRIMARY KEY,
  -- COLLATE "C" の理由は cards と同じ
  sort_name TEXT COLLATE "C" NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('draft', 'published', 'retired')),
  total_count INT NOT NULL,
  metadata JSONB NOT NULL
);

COMMENT ON TABLE preset_decks IS 'プリセットデッキの一覧と詳細の read model。make publish-master は全行を game に写し、game は公開中だけを解放する';
COMMENT ON COLUMN preset_decks.preset_deck_id IS 'プリセットデッキの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN preset_decks.sort_name IS '比べ方をそろえた名前。並べ替えと名前の部分一致に使う。名前の登録を当てる前は空';
COMMENT ON COLUMN preset_decks.status IS 'プリセットデッキの状態。draft は準備中、published は公開中、retired は使用不可';
COMMENT ON COLUMN preset_decks.total_count IS 'カードの枚数の合計';
COMMENT ON COLUMN preset_decks.metadata IS '表示に使う値。項目と形は studio の readmodel.DeckMetadata の json のタグが決める';

-- 一覧の並びと、カーソルで続きを取る位置。状態は 3 値で絞る効果が小さいので索引に入れない
CREATE INDEX idx_preset_decks_sort_name_preset_deck_id ON preset_decks (sort_name, preset_deck_id);

CREATE TABLE npc_decks (
  npc_deck_id UUID PRIMARY KEY,
  sort_name TEXT COLLATE "C" NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('draft', 'published', 'retired')),
  total_count INT NOT NULL,
  metadata JSONB NOT NULL
);

COMMENT ON TABLE npc_decks IS 'NPC のデッキの一覧と詳細の read model。make publish-master は NPC のアバターが使うものだけを game に写す';
COMMENT ON COLUMN npc_decks.npc_deck_id IS 'NPC のデッキの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN npc_decks.sort_name IS '比べ方をそろえた名前。並べ替えと名前の部分一致に使う。名前の登録を当てる前は空';
COMMENT ON COLUMN npc_decks.status IS 'NPC のデッキの状態。draft は準備中、published は公開中、retired は使用不可';
COMMENT ON COLUMN npc_decks.total_count IS 'カードの枚数の合計';
COMMENT ON COLUMN npc_decks.metadata IS '表示に使う値。項目と形は studio の readmodel.DeckMetadata の json のタグが決める';

CREATE INDEX idx_npc_decks_sort_name_npc_deck_id ON npc_decks (sort_name, npc_deck_id);
