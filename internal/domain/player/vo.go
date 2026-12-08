package player

// プレイヤー 1 人が持てるデッキの数の上限（game_rules の Player.MaxDecks）。1 以上。
// 「プレイヤーが持てる数」なので、持ち主の player に置く（deck に置くと、deck の下の層が gamerules を読み、gamerules が deck を読んで循環するため）
type MaxDecks int

func NewMaxDecks(value int) (MaxDecks, error) {
	if value <= 0 {
		return 0, ErrMaxDecksNotPositive
	}
	return MaxDecks(value), nil
}

func (m MaxDecks) Int() int {
	return int(m)
}

// プレイヤー 1 人が持てるアバターの数の上限（game_rules の Player.MaxAvatars）。1 以上
type MaxAvatars int

func NewMaxAvatars(value int) (MaxAvatars, error) {
	if value <= 0 {
		return 0, ErrMaxAvatarsNotPositive
	}
	return MaxAvatars(value), nil
}

func (m MaxAvatars) Int() int {
	return int(m)
}
