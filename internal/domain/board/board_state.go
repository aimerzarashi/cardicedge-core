package board

// コマンドごとに、判断に要る値だけを持つ State を 1 つ置く（grantdeck と同じ。core#228）。
// 版・位置は持たない。対象が無い（登録していない・削除した）ことは State で表さず、Evolve が ErrBoardNotFound を返す

type BoardRegisterState struct {
	// 発行した ID のボードがもう登録されている（ID の使い回しで、コードの誤り）
	Registered bool
	// 名前をほかのボードが使っている
	NameUsed bool
}

type BoardChangeLayoutState struct {
	Layout Layout
}

type BoardChangeDefaultRulesState struct {
	DefaultRules DefaultRules
}

type BoardPublishState struct {
	Status Status
}

type BoardRetireState struct {
	Status Status
}

// 削除は準備中かを見て、今の名前を手放す
type BoardDeleteState struct {
	Status Status
	Name   Name
}
