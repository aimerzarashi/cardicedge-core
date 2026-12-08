package operator

import "gitlab.com/aimerzarashi/diecardomain/core/internal/domain"

// (iss, sub) の名簿の State。メールアドレスの名簿と同じく始まりを持たず、読んだアカウントのタグに付いたイベントを集め直したもの
type OperatorAccountState struct {
	// 読んだアカウントのうち、紐づいたオペレーターがいるもの
	Operators map[Account]ID
	Versions  domain.Versions
}

func (s OperatorAccountState) GetVersions() domain.Versions {
	return s.Versions
}

// アカウントに紐づいたオペレーター。読んでいないアカウントは、紐づいていない扱い
func (s OperatorAccountState) LinkedOperator(account Account) (ID, bool) {
	operatorID, linked := s.Operators[account]
	return operatorID, linked
}
