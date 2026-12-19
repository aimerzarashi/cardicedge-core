-- カードの read model。カードのイベントから投影が作る。
-- 検索・絞り込み・並べ替えに使う値は列に、表示に使う値は metadata に持つ。同じ値が両方に要れば両方に持つ。
-- 値はすべてイベントから導き、DB の現在時刻には頼らない。

CREATE TABLE cards (
  card_id UUID PRIMARY KEY,
  card_type SMALLINT NOT NULL,
  -- en_US.utf8 の照合順序で並べないのは、glibc の版で並び方が変わり、カーソルで続きを取る順と索引が崩れるため
  sort_name TEXT COLLATE "C" NOT NULL,
  availability TEXT NOT NULL CHECK (availability IN ('available', 'unavailable')),
  publication TEXT NOT NULL CHECK (publication IN ('unpublished', 'published', 'changed')),
  metadata JSONB NOT NULL
);

COMMENT ON TABLE cards IS 'カードの一覧と、ほかの read model から引くカードの read model';
COMMENT ON COLUMN cards.card_id IS 'カードの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN cards.card_type IS 'カードの種類。値の大小が並び順で、1 がクリーチャー、2 がアイテム、3 がスペル';
COMMENT ON COLUMN cards.sort_name IS '比べ方をそろえた名前。並べ替えと名前の部分一致に使う。名前の登録を当てる前は空';
COMMENT ON COLUMN cards.availability IS 'カードの使用可否。available は使用可、unavailable は使用不可';
COMMENT ON COLUMN cards.publication IS 'カードの公開の状態。unpublished は未公開、published は公開済み、changed は最後の公開より後に変更あり';
COMMENT ON COLUMN cards.metadata IS '表示に使う値。項目と形は studio の readmodel.CardMetadata の json のタグが決める';

-- 一覧の並びと、カーソルで続きを取る位置。同じ順位の決め手を内部の ID にしないのは、カーソルは中身を読めるため
CREATE INDEX idx_cards_card_type_sort_name_card_id ON cards (card_type, sort_name, card_id);
