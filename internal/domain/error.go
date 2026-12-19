package domain

import "errors"

var (
	// 読んだ後に、同じタグへ先に書かれた。読むところからやり直す
	ErrConflict = errors.New("tag version conflict")
	// 画面が見ていた時点より後に、ほかの操作で対象が変わっていた（読んでから保存するまでの間を含む）
	ErrRevisionConflict = errors.New("revision conflict")
	// 読んでいないタグのイベントを書こうとした。コードの誤りでだけ起きるので、呼ぶ側は分岐せずにそのまま返す
	ErrUnreadTag = errors.New("unread tag")
	// 公開 ID・内部 ID に当たる識別子が無い
	ErrEntityNotFound      = errors.New("entity not found")
	ErrAvailabilityUnknown = errors.New("unknown availability")
)
