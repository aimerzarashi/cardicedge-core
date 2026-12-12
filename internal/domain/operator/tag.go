package operator

import (
	"fmt"
	"strconv"
	"unicode/utf8"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	operatorLifecycleTagType = domain.NewTagType("OperatorLifecycleTag")
	operatorEmailTagType     = domain.NewTagType("OperatorEmailTag")
	operatorAccountTagType   = domain.NewTagType("OperatorAccountTag")
)

// 値を問わず種類だけで読むのは、初期オペレーターを登録するかの起動時の判断（一度でも登録したか）だけ
func OperatorLifecycleTagType() domain.TagType {
	return operatorLifecycleTagType
}

// オペレーター 1 人の判断の境界
func OperatorLifecycleTag(operatorID ID) domain.Tag {
	return domain.NewTag(operatorLifecycleTagType, domain.NewTagValue(strconv.FormatInt(operatorID.Int64(), 10)))
}

// メールアドレスの名簿の判断の境界。正規化した後のアドレス（NewEmail が小文字にそろえる）をハッシュにして値にする
// （タグの値は索引と保存のログに出るため。アドレスそのものはイベントの payload が持つ）
func OperatorEmailTag(email Email) domain.Tag {
	return domain.NewTag(operatorEmailTagType, domain.NewHashedTagValue(email.String()))
}

// (iss, sub) の名簿の判断の境界。iss と sub をつないだものをハッシュにして値にする（メールアドレスと同じく、アカウントを索引とログに出さない）。
// iss の文字数を頭に付けるのは、iss と sub をただつなぐと「a」+「bc」と「ab」+「c」が同じ値になり、別のアカウントが同じタグを取り合うため
func OperatorAccountTag(account Account) domain.Tag {
	value := fmt.Sprintf("%d:%s%s", utf8.RuneCountInString(account.Issuer.String()), account.Issuer, account.Subject)
	return domain.NewTag(operatorAccountTagType, domain.NewHashedTagValue(value))
}
