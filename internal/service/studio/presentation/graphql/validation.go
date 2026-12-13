package graphql

import (
	"fmt"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/presentation/graphql/model"
)

// 入力の誤りは GraphQL の errors ではなく、操作の結果の型（ValidationErrors）で返す（呼び出し側が項目ごとに表示できるように）。
// 文言は作らない（studio が __typename と値から作る）。err が入力の誤りでなければ nil
func validationErrors(err error) *model.ValidationErrors {
	invalid, ok := input.AsErrors(err)
	if !ok {
		return nil
	}
	fieldErrors := make([]model.FieldError, len(invalid))
	for i, e := range invalid {
		switch e := e.(type) {
		case *input.Required:
			fieldErrors[i] = &model.FieldRequired{Field: e.Field}
		case *input.TooLong:
			fieldErrors[i] = &model.FieldTooLong{Field: e.Field, Max: e.Max}
		case *input.TooSmall:
			fieldErrors[i] = &model.FieldTooSmall{Field: e.Field, Min: e.Min}
		case *input.LessThan:
			fieldErrors[i] = &model.FieldLessThan{Field: e.Field, Than: e.Than}
		case *input.GreaterThan:
			fieldErrors[i] = &model.FieldGreaterThan{Field: e.Field, Than: e.Than}
		case *input.NotGreaterThan:
			fieldErrors[i] = &model.FieldNotGreaterThan{Field: e.Field, Than: e.Than}
		case *input.OutOfRange:
			fieldErrors[i] = &model.FieldOutOfRange{Field: e.Field, Min: e.Min, Max: e.Max}
		case *input.InvalidFormat:
			fieldErrors[i] = &model.FieldInvalidFormat{Field: e.Field}
		case *input.NotFound:
			fieldErrors[i] = &model.FieldNotFound{Field: e.Field}
		case *input.Unavailable:
			fieldErrors[i] = &model.FieldUnavailable{Field: e.Field}
		case *input.Duplicated:
			fieldErrors[i] = &model.FieldDuplicated{Field: e.Field}
		case *input.NotAdjacent:
			fieldErrors[i] = &model.FieldNotAdjacent{Field: e.Field}
		case *input.NotPairable:
			fieldErrors[i] = &model.FieldNotPairable{Field: e.Field}
		case *input.PairKindMismatch:
			fieldErrors[i] = &model.FieldPairKindMismatch{Field: e.Field}
		case *input.PairedWithSelf:
			fieldErrors[i] = &model.FieldPairedWithSelf{Field: e.Field}
		case *input.TotalTooLarge:
			fieldErrors[i] = &model.FieldTotalTooLarge{Field: e.Field, Max: e.Max}
		case *input.TotalMismatch:
			fieldErrors[i] = &model.FieldTotalMismatch{Field: e.Field, Required: e.Required}
		default:
			// 理由を application 層に足したのに、ここに写し方を足し忘れた（GraphQL の型を足すのを忘れずに気づけるよう、黙って別の型にしない）
			panic(fmt.Sprintf("unknown input error: %T", e))
		}
	}
	return &model.ValidationErrors{Errors: fieldErrors}
}
