package domain

import "errors"

var (
	// 読んだ後に、同じタグへ先に書かれた。読むところからやり直す
	ErrConflict = errors.New("tag version conflict")
	// 読んでいないタグのイベントを書こうとした。コードの誤りでだけ起きるので、呼ぶ側は分岐せずにそのまま返す
	ErrUnreadTag = errors.New("unread tag")
	// 同じタグを違う版で持つ状態どうしをまとめようとした。コードの誤りでだけ起きる
	ErrVersionsMismatch = errors.New("versions mismatch")
	// 公開 ID・内部 ID に当たる識別子が無い
	ErrEntityNotFound = errors.New("entity not found")
)
