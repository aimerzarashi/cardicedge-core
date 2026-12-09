package model

import (
	"fmt"
	"io"
	"strconv"

	"github.com/99designs/gqlgen/graphql"
)

func MarshalBigInt(value int64) graphql.Marshaler {
	return graphql.WriterFunc(func(w io.Writer) {
		_, _ = io.WriteString(w, strconv.Quote(strconv.FormatInt(value, 10)))
	})
}

// 数のまま送られた値は受け付けない。JavaScript で 2^53 を超えて丸まった値を、黙って別の revision として受け取らないため
func UnmarshalBigInt(value any) (int64, error) {
	text, ok := value.(string)
	if !ok {
		return 0, fmt.Errorf("BigInt must be a decimal string, got %T", value)
	}
	parsed, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return 0, fmt.Errorf("BigInt must be a decimal string: %w", err)
	}
	return parsed, nil
}
