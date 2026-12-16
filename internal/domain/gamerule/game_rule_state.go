package gamerule

// コマンドごとに、判断に要る値だけを持つ State を 1 つ置く（grantdeck と同じ。core#228）。
// 版・位置は持たない。対象が無い（登録していない）ことは State で表さず、Evolve が ErrGameRuleNotFound を返す

type GameRuleRegisterState struct {
	// 発行した ID のルールがもう登録されている（ID の使い回しで、コードの誤り）
	Registered bool
	// 名前をほかのルールが使っている
	NameUsed bool
}

type GameRuleChangePlayerSpecState struct {
	Spec PlayerSpec
}

type GameRuleChangeMatchSpecState struct {
	Spec MatchSpec
}

// ほかのコマンドに渡すために対戦の spec を読む State（GetDefault）。判断も保存もしないので、コマンドとは対にしない
type GameRuleMatchSpecReadState struct {
	Spec MatchSpec
}
