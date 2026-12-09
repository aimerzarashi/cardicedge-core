package command

import "errors"

var (
	ErrOperatorEmailAlreadyRegistered = errors.New("command: operator email already registered")
	ErrGameRulesNameAlreadyInUse      = errors.New("command: game rules name already in use")
	ErrStudioRulesNameAlreadyInUse    = errors.New("command: studio rules name already in use")
	// JWT の iss・sub の形が正しくない。presentation 層が 401 にする
	ErrInvalidCredentials = errors.New("command: invalid credentials")
	// context にオペレーターが載っていない（presentation 層の認可を通らずに呼んだコードの誤り）
	ErrNotOperator          = errors.New("command: not an operator")
	ErrCardNameAlreadyInUse = errors.New("command: card name already in use")
	// 無いカード・操作の種類と違う種類のカード
	ErrCardNotFound                = errors.New("command: card not found")
	ErrInvalidCardStatusTransition = errors.New("command: invalid card status transition")
	ErrSpellEffectRequired         = errors.New("command: spell effect required")
	ErrCardNotDraft                = errors.New("command: card is not draft")
	ErrItemEffectNotAllowed        = errors.New("command: item effect not allowed in the category")
	// 画面が見ていた revision より後に、ほかの操作で変わっていた（読んでから保存するまでの間を含む）
	ErrRevisionConflict = errors.New("command: revision conflict")
)
