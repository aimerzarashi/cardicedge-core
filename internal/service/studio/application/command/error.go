package command

import (
	"errors"
	"fmt"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

var (
	ErrOperatorEmailAlreadyRegistered = errors.New("command: operator email already registered")
	ErrGameRuleNameAlreadyInUse       = errors.New("command: game rule name already in use")
	ErrStudioRuleNameAlreadyInUse     = errors.New("command: studio rule name already in use")
	ErrGameRuleNotFound               = errors.New("command: game rule not found")
	ErrStudioRuleNotFound             = errors.New("command: studio rule not found")
	// 起動時に登録する「デフォルト」のゲーム全体のルールが無い（起動の順のコードの誤り）
	ErrDefaultGameRuleNotFound = errors.New("command: default game rule not found")
	// JWT の iss・sub の形が正しくない。presentation 層が 401 にする
	ErrInvalidCredentials = errors.New("command: invalid credentials")
	// context にオペレーターが載っていない（presentation 層の認可を通らずに呼んだコードの誤り）
	ErrNotOperator          = errors.New("command: not an operator")
	ErrCardNameAlreadyInUse = errors.New("command: card name already in use")
	// 無いカード・操作の種類と違う種類のカード
	ErrCardNotFound                = errors.New("command: card not found")
	ErrInvalidCardStatusTransition = errors.New("command: invalid card status transition")
	ErrItemEffectNotAllowed        = errors.New("command: item effect not allowed in the category")
	// 無い（登録していない）プリセットデッキ
	ErrPresetDeckNotFound = errors.New("command: grant deck not found")
	// 削除したプリセットデッキ
	ErrPresetDeckDeleted                 = errors.New("command: grant deck deleted")
	ErrPresetDeckNameAlreadyInUse        = errors.New("command: grant deck name already in use")
	ErrPresetDeckNotDraft                = errors.New("command: grant deck is not draft")
	ErrInvalidPresetDeckStatusTransition = errors.New("command: invalid grant deck status transition")
	// 無い・削除した NPC のデッキ
	ErrNPCDeckNotFound                = errors.New("command: npc deck not found")
	ErrNPCDeckDeleted                 = errors.New("command: npc deck deleted")
	ErrNPCDeckNameAlreadyInUse        = errors.New("command: npc deck name already in use")
	ErrNPCDeckNotDraft                = errors.New("command: npc deck is not draft")
	ErrInvalidNPCDeckStatusTransition = errors.New("command: invalid npc deck status transition")
	// 無い・削除した NPC の思考パターン
	ErrNPCMindsetNotFound                = errors.New("command: npc mindset not found")
	ErrNPCMindsetDeleted                 = errors.New("command: npc mindset deleted")
	ErrNPCMindsetNameAlreadyInUse        = errors.New("command: npc mindset name already in use")
	ErrNPCMindsetNotDraft                = errors.New("command: npc mindset is not draft")
	ErrInvalidNPCMindsetStatusTransition = errors.New("command: invalid npc mindset status transition")
	// 無い・削除した NPC のアバター
	ErrNPCAvatarNotFound                = errors.New("command: npc avatar not found")
	ErrNPCAvatarDeleted                 = errors.New("command: npc avatar deleted")
	ErrNPCAvatarNameAlreadyInUse        = errors.New("command: npc avatar name already in use")
	ErrNPCAvatarNotDraft                = errors.New("command: npc avatar is not draft")
	ErrInvalidNPCAvatarStatusTransition = errors.New("command: invalid npc avatar status transition")
	// 起動時に登録する「デフォルト」の studio_rules が無い（起動の順のコードの誤り）
	ErrDefaultStudioRuleNotFound = errors.New("command: default studio rule not found")
	// 無い・削除したボード
	ErrBoardNotFound                = errors.New("command: board not found")
	ErrBoardDeleted                 = errors.New("command: board deleted")
	ErrBoardNameAlreadyInUse        = errors.New("command: board name already in use")
	ErrBoardNotDraft                = errors.New("command: board is not draft")
	ErrInvalidBoardStatusTransition = errors.New("command: invalid board status transition")
	// 無い・削除したスターターセット
	ErrStarterSetNotFound                = errors.New("command: starter set not found")
	ErrStarterSetDeleted                 = errors.New("command: starter set deleted")
	ErrStarterSetNameAlreadyInUse        = errors.New("command: starter set name already in use")
	ErrStarterSetNotDraft                = errors.New("command: starter set is not draft")
	ErrInvalidStarterSetStatusTransition = errors.New("command: invalid starter set status transition")
	// 公開中のスターターセットの数の上限に達している。上限の値は LimitReachedError で受け取る
	ErrStarterSetLimitReached = errors.New("command: starter set limit reached")
	// 画面が見ていた revision より後に、ほかの操作で変わっていた（読んでから保存するまでの間を含む）。
	// 比べる流れ（domain.ExecuteSince）が返すものと同じ値にする（読み替えの分岐を操作ごとに書かないため）
	ErrRevisionConflict = domain.ErrRevisionConflict
)

// 上限に達した。画面が「N 個まで」と文言に出せるよう、そのときの上限の値を持つ（studio は上限の値を書き写さないため）。
// errors.Is は理由ごとの Err...LimitReached と一致する（値の要らない呼び出し側は、理由だけで見分けられる）
type LimitReachedError struct {
	reason error
	Max    int
}

func (e *LimitReachedError) Error() string {
	return fmt.Sprintf("%s (max %d)", e.reason, e.Max)
}

func (e *LimitReachedError) Unwrap() error {
	return e.reason
}
