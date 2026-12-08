// 入力の誤り。コマンド・問い合わせのどちらも返し、presentation 層が理由の型ごとに GraphQL の型（ValidationErrors の FieldError）へ写す
package input

import (
	"errors"
	"fmt"
	"strings"
)

// 理由ごとに型を分け、その理由に要る値だけを持つ。理由の型は、使う操作を作り直すときに v0.21.0 から戻す
type Error interface {
	error
	InputField() string
}

type InvalidFormat struct{ Field string }

func (e *InvalidFormat) Error() string {
	return fmt.Sprintf("%s has an invalid format", e.Field)
}

func (e *InvalidFormat) InputField() string {
	return e.Field
}

type OutOfRange struct {
	Field string
	Min   int
	Max   int
}

func (e *OutOfRange) Error() string {
	return fmt.Sprintf("%s is out of range %d..%d", e.Field, e.Min, e.Max)
}

func (e *OutOfRange) InputField() string {
	return e.Field
}

// 項目が増えても、最初の 1 つで止めずにまとめて返すため
type Errors []Error

func (e Errors) Error() string {
	messages := make([]string, len(e))
	for i, err := range e {
		messages[i] = err.Error()
	}
	return "input: invalid input: " + strings.Join(messages, "; ")
}

// 呼ぶ側に空の Errors を宣言させないため（factory_enforcer）
func AsErrors(err error) (Errors, bool) {
	var invalid Errors
	ok := errors.As(err, &invalid)
	return invalid, ok
}
