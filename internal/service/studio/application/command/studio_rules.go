package command

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorules"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// presentation 層から受け取る素の値
type StudioRulesValuesInput struct {
	BoardMinSize int
	BoardMaxSize int
}

type StudioRulesHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[studiorules.ID]
	now        func() time.Time
}

func NewStudioRulesHandler(store domain.EventStore, identifier domain.Identifier[studiorules.ID], now func() time.Time) *StudioRulesHandler {
	return &StudioRulesHandler{store: store, identifier: identifier, now: now}
}

// 登録したルールの公開 ID を返す。入力の誤りは input.Errors、名前が使われていれば ErrStudioRulesNameAlreadyInUse
func (c *StudioRulesHandler) Register(ctx context.Context, nameValue string, values StudioRulesValuesInput) (uuid.UUID, error) {
	name, nameErr := newStudioRulesName(nameValue)
	rules, rulesErr := newStudioRules(values)
	invalid := input.Errors{}
	for _, err := range []error{nameErr, rulesErr} {
		if errs, ok := input.AsErrors(err); ok {
			invalid = append(invalid, errs...)
		} else if err != nil {
			return uuid.Nil, err
		}
	}
	if len(invalid) > 0 {
		return uuid.Nil, invalid
	}
	publicID, err := c.register(ctx, name, rules)
	if errors.Is(err, studiorules.ErrStudioRulesNameAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
		// 同じ名前の登録が同時に来て先を越されたのも、名前が使われていたのと同じ
		return uuid.Nil, ErrStudioRulesNameAlreadyInUse
	}
	return publicID, err
}

// 起動時に呼ぶ。判断の仕方と、先を越されたときの扱いは GameRulesHandler.RegisterInitial と同じ
func (c *StudioRulesHandler) RegisterInitial(ctx context.Context) (bool, error) {
	registered, err := c.store.HasTagType(ctx, studiorules.StudioRulesTagType())
	if err != nil || registered {
		return false, err
	}
	name, err := studiorules.NewName(studiorules.DefaultName)
	if err != nil {
		return false, err
	}
	if _, err := c.register(ctx, name, studiorules.Defaults()); err != nil {
		if errors.Is(err, studiorules.ErrStudioRulesNameAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

func (c *StudioRulesHandler) register(ctx context.Context, name studiorules.Name, rules studiorules.Rules) (uuid.UUID, error) {
	// 取引の外で読む理由は OperatorHandler.register と同じ
	loaded, err := c.store.Load(ctx, studiorules.StudioRulesNameTag(name))
	if err != nil {
		return uuid.Nil, err
	}
	nameState, err := studiorules.EvolveStudioRulesName(name, loaded)
	if err != nil {
		return uuid.Nil, err
	}
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	return rdb.Transact(ctx, func(ctx context.Context) (uuid.UUID, error) {
		studioRulesID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return uuid.Nil, err
		}
		now := c.now()
		rulesState := studiorules.StudioRulesInitialState(studioRulesID)
		registered, err := studiorules.DecideStudioRulesRegister(rulesState, studiorules.StudioRulesRegisterCommand{PublicID: publicID, Rules: rules}, now)
		if err != nil {
			return uuid.Nil, err
		}
		nameRegistered, err := studiorules.DecideStudioRulesNameRegister(nameState, studiorules.StudioRulesNameRegisterCommand{StudioRulesID: studioRulesID, Name: name}, now)
		if err != nil {
			return uuid.Nil, err
		}
		versions, err := domain.MergeVersions(rulesState, nameState)
		if err != nil {
			return uuid.Nil, err
		}
		if _, err := c.store.Save(ctx, versions, append(registered, nameRegistered...)); err != nil {
			return uuid.Nil, err
		}
		return publicID, nil
	})
}

func newStudioRulesName(value string) (studiorules.Name, error) {
	name, err := studiorules.NewName(value)
	switch {
	case errors.Is(err, studiorules.ErrNameEmpty):
		return "", input.Errors{&input.Required{Field: "name"}}
	case errors.Is(err, studiorules.ErrNameTooLong):
		return "", input.Errors{&input.TooLong{Field: "name", Max: studiorules.MaxNameLength}}
	}
	return name, err
}

// 1 段目で下限・上限それぞれの 1 以上を、満たしたときだけ 2 段目で上限 ≥ 下限を確かめる
func newStudioRules(values StudioRulesValuesInput) (studiorules.Rules, error) {
	invalid := input.Errors{}
	minSize, err := board.NewMinSize(values.BoardMinSize)
	if err != nil {
		invalid = append(invalid, &input.TooSmall{Field: "board.minSize", Min: 1})
	}
	maxSize, err := board.NewMaxSize(values.BoardMaxSize)
	if err != nil {
		invalid = append(invalid, &input.TooSmall{Field: "board.maxSize", Min: 1})
	}
	if len(invalid) > 0 {
		return studiorules.Rules{}, invalid
	}
	sizeRange, err := board.NewSizeRange(minSize, maxSize)
	if err != nil {
		return studiorules.Rules{}, input.Errors{&input.LessThan{Field: "board.maxSize", Than: "board.minSize"}}
	}
	return studiorules.Rules{Board: sizeRange}, nil
}
