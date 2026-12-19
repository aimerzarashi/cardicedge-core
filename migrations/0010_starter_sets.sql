-- スターターセットの read model。スターターセットのイベントから投影が作る。
-- 検索・絞り込み・並べ替えに使う値は列に、表示に使う値は metadata に持つ。
-- 解放するプリセットデッキ・解放するボード・解放する NPC のアバターは一覧の絞り込みと並べ替えに使わないので metadata に持つ。
-- 削除したスターターセットは行ごと消す。

CREATE TABLE starter_sets (
  starter_set_id UUID PRIMARY KEY,
  -- COLLATE "C" の理由は cards と同じ
  sort_name TEXT COLLATE "C" NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('draft', 'published', 'retired')),
  metadata JSONB NOT NULL
);

COMMENT ON TABLE starter_sets IS 'スターターセットの一覧と詳細の read model。make publish-master は全行を状態つきで game に写す';
COMMENT ON COLUMN starter_sets.starter_set_id IS 'スターターセットの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN starter_sets.sort_name IS '比べ方をそろえた名前。並べ替えと名前の部分一致に使う。名前の登録を当てる前は空';
COMMENT ON COLUMN starter_sets.status IS 'スターターセットの状態。draft は準備中、published は公開中、retired は使用不可';
COMMENT ON COLUMN starter_sets.metadata IS '表示に使う値。項目と形は studio の readmodel.StarterSetMetadata の json のタグが決める';

-- 一覧の並びと、カーソルで続きを取る位置。状態は 3 値で絞る効果が小さいので索引に入れない
CREATE INDEX idx_starter_sets_sort_name_starter_set_id ON starter_sets (sort_name, starter_set_id);
