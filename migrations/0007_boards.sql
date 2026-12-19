-- ボードの read model。ボードのイベントから投影が作る。
-- 検索・絞り込み・並べ替えに使う値は列に、表示に使う値は metadata に持つ。
-- マスとつながりと対は表示にだけ使うので metadata に持つ。
-- 削除したボードは行ごと消す。

CREATE TABLE boards (
  board_id UUID PRIMARY KEY,
  -- COLLATE "C" の理由は cards と同じ
  sort_name TEXT COLLATE "C" NOT NULL,
  availability TEXT NOT NULL CHECK (availability IN ('available', 'unavailable')),
  publication TEXT NOT NULL CHECK (publication IN ('unpublished', 'published', 'changed')),
  metadata JSONB NOT NULL
);

COMMENT ON TABLE boards IS 'ボードの一覧と詳細の read model';
COMMENT ON COLUMN boards.board_id IS 'ボードの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN boards.sort_name IS '比べ方をそろえた名前。並べ替えと名前の部分一致に使う。名前の登録を当てる前は空';
COMMENT ON COLUMN boards.availability IS 'ボードの使用可否。available は使用可、unavailable は使用不可';
COMMENT ON COLUMN boards.publication IS 'ボードの公開の状態。unpublished は未公開、published は公開済み、changed は最後の公開より後に変更あり';
COMMENT ON COLUMN boards.metadata IS '表示に使う値。項目と形は studio の readmodel.BoardMetadata の json のタグが決める';

-- 一覧の並びと、カーソルで続きを取る位置。使用可否と公開の状態は値が少なく、絞る効果が小さいので索引に入れない
CREATE INDEX idx_boards_sort_name_board_id ON boards (sort_name, board_id);
