package operator

import (
	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
)

// domain.State を含めるのは、application 層が状態の型を確かめずに、読んだ版を Save へ渡せるようにするため
type OperatorState interface {
	domain.State
	isOperatorState()
}

// ID は識別子の発行で先に取るので、登録の前から持つ
type UnregisteredOperator struct {
	ID       ID
	Versions domain.Versions
}

func (UnregisteredOperator) isOperatorState() {}

func (s UnregisteredOperator) GetVersions() domain.Versions {
	return s.Versions
}

type Operator struct {
	ID       ID
	PublicID uuid.UUID
	Versions domain.Versions
}

func (Operator) isOperatorState() {}

func (s Operator) GetVersions() domain.Versions {
	return s.Versions
}

// 新しいオペレーターは、自分のタグの版 0 から始まる
func OperatorInitialState(operatorID ID) OperatorState {
	return UnregisteredOperator{ID: operatorID, Versions: domain.NewVersions(OperatorLifecycleTag(operatorID))}
}
