-- NPC のアバターの read model。NPC のアバターのイベントから投影が作る。
-- 検索・絞り込み・並べ替えに使う値は列に、表示に使う値は metadata に持つ。
-- 使うデッキ・思考パターンは一覧の絞り込みと並べ替えに使わないので metadata に持つ。
-- 削除した NPC のアバターは行ごと消す。

CREATE TABLE npc_avatars (
  npc_avatar_id UUID PRIMARY KEY,
  -- COLLATE "C" の理由は cards と同じ
  sort_name TEXT COLLATE "C" NOT NULL,
  availability TEXT NOT NULL CHECK (availability IN ('available', 'unavailable')),
  publication TEXT NOT NULL CHECK (publication IN ('unpublished', 'published', 'changed')),
  metadata JSONB NOT NULL
);

COMMENT ON TABLE npc_avatars IS 'NPC のアバターの一覧と詳細の read model';
COMMENT ON COLUMN npc_avatars.npc_avatar_id IS 'NPC のアバターの公開用の ID。domain_entities への外部キーは張らない';
COMMENT ON COLUMN npc_avatars.sort_name IS '比べ方をそろえた名前。並べ替えと名前の部分一致に使う。名前の登録を当てる前は空';
COMMENT ON COLUMN npc_avatars.availability IS 'NPC のアバターの使用可否。available は使用可、unavailable は使用不可';
COMMENT ON COLUMN npc_avatars.publication IS 'NPC のアバターの公開の状態。unpublished は未公開、published は公開済み、changed は最後の公開より後に変更あり';
COMMENT ON COLUMN npc_avatars.metadata IS '表示に使う値。項目と形は studio の readmodel.NPCAvatarMetadata の json のタグが決める';

-- 一覧の並びと、カーソルで続きを取る位置。使用可否と公開の状態は値が少なく、絞る効果が小さいので索引に入れない
CREATE INDEX idx_npc_avatars_sort_name_npc_avatar_id ON npc_avatars (sort_name, npc_avatar_id);
