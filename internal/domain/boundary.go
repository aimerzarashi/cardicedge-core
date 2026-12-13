package domain

// 保存の条件。Write は書くタグの読んだ版で、書くイベントのタグの版はここから 1 つずつ振る。
// Read は判断の前提として読んだだけのタグの版で、版を進めず、保存のときに進んでいないことだけを確かめる
type SaveCondition struct {
	Write Versions
	Read  Versions
}

// 判断の境界 1 つ分。コマンド 1 つにつき 1 つ作り、State・Evolve・Decide と同じドメインのパッケージに置く。
// 版と位置は State に持たせず、境界が読んだイベントのタグから集める
type Boundary[S any] struct {
	writeTags []Tag
	readTags  []Tag
	evolve    func(events []RecordedEvent) (S, error)
	position  func(events []RecordedEvent) int64
}

// writeTags は書くタグ（判断の結果のイベントに付き、画面の revision と比べる）、readTags は読むだけのタグ。
// 同じタグを両方に入れない（読むだけのタグには書けず、保存が ErrUnreadTag を返す）
func NewBoundary[S any](writeTags, readTags []Tag, evolve func(events []RecordedEvent) (S, error)) Boundary[S] {
	return Boundary[S]{writeTags: writeTags, readTags: readTags, evolve: evolve}
}

// 画面の revision と比べる位置を、書くタグの最後のイベントから変える。
// 名前の名簿のように、書くタグにほかの対象のイベントも並ぶ境界が、対象の分だけを返すために使う
func (b Boundary[S]) WithPosition(position func(events []RecordedEvent) int64) Boundary[S] {
	b.position = position
	return b
}

// 1 回で読むタグ（書くタグ → 読むタグ）
func (b Boundary[S]) Tags() []Tag {
	tags := make([]Tag, 0, len(b.writeTags)+len(b.readTags))
	tags = append(tags, b.writeTags...)
	return append(tags, b.readTags...)
}

func (b Boundary[S]) Evolve(events []RecordedEvent) (S, error) {
	return b.evolve(events)
}

// 画面の revision と比べる位置。既定は書くタグのどれかを持つ最後のイベントの位置（読むタグは比べない。
// 読むだけのものの変更で、画面が見ていない操作を「先に変えられた」にしないため）
func (b Boundary[S]) Position(events []RecordedEvent) int64 {
	if b.position != nil {
		return b.position(events)
	}
	return LastPositionOf(b.writeTags, events)
}

// 読んだイベントから保存の条件を作る
func (b Boundary[S]) Condition(events []RecordedEvent) SaveCondition {
	return SaveCondition{
		Write: WriteVersions(b.writeTags, b.readTags, events),
		Read:  ReadVersions(b.readTags, events),
	}
}

// 書くための版。書くタグ（イベントが無ければ 0）に加えて、読んだイベントに付いたほかのタグの版も集める。
// 名前を変えるときの前の名前のように、読む前に値が分からないタグの版も、前の名前を取ったイベントのタグから拾えるため。
// 読んだイベントで見えた版が古ければ、保存が衝突して読み直すので安全側に倒れる。
// 読むだけのタグは入れない（書けば ErrUnreadTag にして、読むだけのはずのタグへの書き込みを見つけるため）
func WriteVersions(writeTags, readTags []Tag, events []RecordedEvent) Versions {
	read := make(map[Tag]bool, len(readTags))
	for _, tag := range readTags {
		read[tag] = true
	}
	versions := NewVersions(writeTags...)
	for _, recorded := range events {
		for _, tag := range recorded.Tags {
			if read[tag.Tag] {
				continue
			}
			if tag.Version > versions[tag.Tag] {
				versions[tag.Tag] = tag.Version
			}
		}
	}
	return versions
}

// 読むだけのタグの、読んだ最後の版（イベントが無ければ 0）
func ReadVersions(readTags []Tag, events []RecordedEvent) Versions {
	versions := NewVersions(readTags...)
	for _, recorded := range events {
		for _, tag := range recorded.Tags {
			if current, ok := versions[tag.Tag]; ok && tag.Version > current {
				versions[tag.Tag] = tag.Version
			}
		}
	}
	return versions
}

// 渡したタグのどれかを持つ最後のイベントの位置（無ければ 0）
func LastPositionOf(tags []Tag, events []RecordedEvent) int64 {
	wanted := make(map[Tag]bool, len(tags))
	for _, tag := range tags {
		wanted[tag] = true
	}
	var position int64
	for _, recorded := range events {
		for _, tag := range recorded.Tags {
			if wanted[tag.Tag] {
				position = recorded.Position
				break
			}
		}
	}
	return position
}
