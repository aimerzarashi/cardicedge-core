-- ボードの read model。ボードのイベントから投影が作る。
-- 検索・絞り込み・並べ替えに使う値は列に、表示に使う値は metadata に持つ。
-- マスとつながりと対は表示にだけ使うので metadata に持つ。
-- 削除したボードは行ごと消す。

CREATE TABLE boards (
  board_id UUID PRIMARY KEY,
  -- COLLATE "C" の理由は cards と同じ
  sort_name TEXT COLLATE "C" NOT NULL,
  status TEXT NOT NULL CHECK (status IN ('draft', 'published', 'retired')),
  metadata JSONB NOT NULL
);

COMMENT ON TABLE boards IS 'ボードの一覧と詳細の read model。make publish-master は公開中と使用不可の行を game に写す';
COMMENT ON COLUMN boards.board_id IS 'ボードの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN boards.sort_name IS '比べ方をそろえた名前。並べ替えと名前の部分一致に使う。名前の登録を当てる前は空';
COMMENT ON COLUMN boards.status IS 'ボードの状態。draft は準備中、published は公開中、retired は使用不可';
COMMENT ON COLUMN boards.metadata IS '表示に使う値。項目と形は studio の readmodel.BoardMetadata の json のタグが決める';

-- 一覧の並びと、カーソルで続きを取る位置。状態は 3 値で絞る効果が小さいので索引に入れない
CREATE INDEX idx_boards_sort_name_board_id ON boards (sort_name, board_id);
