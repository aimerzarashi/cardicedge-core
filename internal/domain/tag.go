package domain

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
)

// タグの種類。各モジュールだけが生成関数で宣言する（string のままだと、種類の名前とほかの名前を取り違えてもコンパイルが通るため）
type TagType struct {
	name string
}

// name は「リソース.値の中身」（domain_tag_types の名前）
func NewTagType(name string) TagType {
	return TagType{name: name}
}

func (t TagType) String() string {
	return t.name
}

// タグの値。組み立て方は、モジュールが種類ごとの関数に閉じる。ストアは中身を見ない
type TagValue string

func NewTagValue(value string) TagValue {
	return TagValue(value)
}

// 中身を DB の索引とログに残したくない値（メールアドレス等）のタグの値。同じ値なら同じタグの値になることだけを保つ。
// 方式はこの関数だけで決める。頭に方式の名前を付けるのは、方式を変えたときに、どの方式で作った値かを読み分けられるようにするため。
// 方式を変えると保存済みのタグの値と合わなくなるので、変えるときは DB を作り直すか、タグの値を移す
func NewHashedTagValue(value string) TagValue {
	sum := sha256.Sum256([]byte(value))
	return TagValue(hashedTagValuePrefix + hex.EncodeToString(sum[:]))
}

const hashedTagValuePrefix = "sha256:"

func (v TagValue) String() string {
	return string(v)
}

// 判断の境界。コマンドが Load で読んで判断に使い、付いたイベントを書くときは衝突を確かめる。
// 投影・ポリシーには使わない（読む側はイベントの種別で受け取り、単位は自分で payload から決める）
type Tag struct {
	Type  TagType
	Value TagValue
}

func NewTag(tagType TagType, value TagValue) Tag {
	return Tag{Type: tagType, Value: value}
}

func (t Tag) String() string {
	return fmt.Sprintf("%s:%s", t.Type, t.Value)
}

// 読んだタグごとの最後の版。イベントが無いタグは 0
type Versions map[Tag]int64

// 渡したタグを版 0 で持つ（境界が、イベントの無いタグの版を 0 にするために使う）
func NewVersions(tags ...Tag) Versions {
	versions := make(Versions, len(tags))
	for _, tag := range tags {
		versions[tag] = 0
	}
	return versions
}
