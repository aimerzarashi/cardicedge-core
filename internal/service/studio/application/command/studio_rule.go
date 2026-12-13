package command

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/studiorule"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

// presentation 層から受け取る素の値。項目名は入力の項目のパス（minSize・maxSize）と対にする
type StudioRuleBoardSpecInput struct {
	MinSize int
	MaxSize int
}

type StudioRuleHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[studiorule.ID]
	now        func() time.Time
}

func NewStudioRuleHandler(store domain.EventStore, identifier domain.Identifier[studiorule.ID], now func() time.Time) *StudioRuleHandler {
	return &StudioRuleHandler{store: store, identifier: identifier, now: now}
}

// 結果の形は ChangedGameRule と同じ
type ChangedStudioRule struct {
	ID       uuid.UUID
	Revision int64
}

// 入力と結果の扱いは GameRuleHandler.Register と同じ
func (c *StudioRuleHandler) Register(ctx context.Context, nameValue string) (ChangedStudioRule, error) {
	name, err := newStudioRuleName(nameValue)
	if err != nil {
		return ChangedStudioRule{}, err
	}
	registered, err := c.register(ctx, name)
	if errors.Is(err, studiorule.ErrStudioRuleNameAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
		// 同じ名前の登録が同時に来て先を越されたのも、名前が使われていたのと同じ
		return ChangedStudioRule{}, ErrStudioRuleNameAlreadyInUse
	}
	return registered, err
}

// 起動時に呼ぶ。判断の仕方と、先を越されたときの扱いは GameRuleHandler.RegisterInitial と同じ
func (c *StudioRuleHandler) RegisterInitial(ctx context.Context) (bool, error) {
	registered, err := c.store.HasTagType(ctx, studiorule.StudioRuleLifecycleTagType())
	if err != nil || registered {
		return false, err
	}
	name, err := studiorule.NewName(domain.DefaultName)
	if err != nil {
		return false, err
	}
	if _, err := c.register(ctx, name); err != nil {
		if errors.Is(err, studiorule.ErrStudioRuleNameAlreadyRegistered) || errors.Is(err, domain.ErrConflict) {
			return false, nil
		}
		return false, err
	}
	return true, nil
}

// revision と結果の扱いは GameRuleHandler.ChangePlayerSpec と同じ。入力の誤りは input.Errors（newStudioRuleBoardSpec の 2 段）
func (c *StudioRuleHandler) ChangeBoardSpec(ctx context.Context, id uuid.UUID, revision int64, values StudioRuleBoardSpecInput) (ChangedStudioRule, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedStudioRule{}, ErrNotOperator
	}
	spec, err := newStudioRuleBoardSpec(values)
	if err != nil {
		return ChangedStudioRule{}, err
	}
	studioRuleID, err := c.identifier.Resolve(ctx, id)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return ChangedStudioRule{}, ErrStudioRuleNotFound
	}
	if err != nil {
		return ChangedStudioRule{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.StudioRuleBoardSpec(studioRuleID), revision, func(state studiorule.StudioRuleBoardSpec) ([]domain.Event, error) {
		return studiorule.DecideStudioRuleChangeBoardSpec(state, studiorule.StudioRuleChangeBoardSpecCommand{Spec: spec, ChangedByOperatorID: operatorID}, c.now())
	})
	if errors.Is(err, studiorule.ErrStudioRuleNotFound) {
		return ChangedStudioRule{}, ErrStudioRuleNotFound
	}
	if err != nil {
		return ChangedStudioRule{}, err
	}
	return ChangedStudioRule{ID: id, Revision: next}, nil
}

// コマンドが確かめに使う studio_rules の読み方。どのルールを読むかを決めるまで、名前「デフォルト」のルールのボードの spec を使う（core#226 の決定 F）
type GetStudioRuleFunc func(ctx context.Context) (studiorule.BoardSpec, error)

// 名前「デフォルト」のルールのボードの spec を読む。読み方と、使う側の Save の条件に入れない理由は GameRuleHandler.GetDefault と同じ
// （ルールの変更とボードの操作を衝突させないため）。無ければ ErrDefaultStudioRuleNotFound
func (c *StudioRuleHandler) GetDefault(ctx context.Context) (studiorule.BoardSpec, error) {
	name, err := studiorule.NewName(domain.DefaultName)
	if err != nil {
		return studiorule.BoardSpec{}, err
	}
	loaded, err := c.store.Load(ctx, studiorule.StudioRuleNameTag(name))
	if err != nil {
		return studiorule.BoardSpec{}, err
	}
	nameState, err := studiorule.EvolveStudioRuleName(name, loaded)
	if err != nil {
		return studiorule.BoardSpec{}, err
	}
	studioRuleID, ok := nameState.Users[domain.NormalizeName(name.String())]
	if !ok {
		return studiorule.BoardSpec{}, ErrDefaultStudioRuleNotFound
	}
	specLoaded, err := c.store.Load(ctx, studiorule.StudioRuleBoardSpecTag(studioRuleID))
	if err != nil {
		return studiorule.BoardSpec{}, err
	}
	state, err := studiorule.EvolveStudioRuleBoardSpec(studiorule.StudioRuleBoardSpecInitialState(studioRuleID), specLoaded)
	if err != nil {
		return studiorule.BoardSpec{}, err
	}
	registered, ok := state.(studiorule.StudioRuleBoardSpec)
	if !ok {
		return studiorule.BoardSpec{}, ErrDefaultStudioRuleNotFound
	}
	return registered.Spec, nil
}

func (c *StudioRuleHandler) register(ctx context.Context, name studiorule.Name) (ChangedStudioRule, error) {
	// 取引の外で読む理由は OperatorHandler.register と同じ
	loaded, err := c.store.Load(ctx, studiorule.StudioRuleNameTag(name))
	if err != nil {
		return ChangedStudioRule{}, err
	}
	nameState, err := studiorule.EvolveStudioRuleName(name, loaded)
	if err != nil {
		return ChangedStudioRule{}, err
	}
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	return rdb.Transact(ctx, func(ctx context.Context) (ChangedStudioRule, error) {
		studioRuleID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return ChangedStudioRule{}, err
		}
		now := c.now()
		ruleState := studiorule.StudioRuleInitialState(studioRuleID)
		registered, err := studiorule.DecideStudioRuleRegister(ruleState, studiorule.StudioRuleRegisterCommand{PublicID: publicID}, now)
		if err != nil {
			return ChangedStudioRule{}, err
		}
		nameRegistered, err := studiorule.DecideStudioRuleNameRegister(nameState, studiorule.StudioRuleNameRegisterCommand{StudioRuleID: studioRuleID, Name: name}, now)
		if err != nil {
			return ChangedStudioRule{}, err
		}
		versions, err := domain.MergeVersions(ruleState, nameState)
		if err != nil {
			return ChangedStudioRule{}, err
		}
		saved, err := c.store.Save(ctx, domain.SaveCondition{Write: versions}, append(registered, nameRegistered...))
		if err != nil {
			return ChangedStudioRule{}, err
		}
		return ChangedStudioRule{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
	})
}

func newStudioRuleName(value string) (studiorule.Name, error) {
	name, err := studiorule.NewName(value)
	switch {
	case errors.Is(err, studiorule.ErrNameEmpty):
		return "", input.Errors{&input.Required{Field: "name"}}
	case errors.Is(err, studiorule.ErrNameTooLong):
		return "", input.Errors{&input.TooLong{Field: "name", Max: studiorule.MaxNameLength}}
	}
	return name, err
}

// 1 段目で下限・上限それぞれの 1 以上を、満たしたときだけ 2 段目で上限 ≥ 下限を確かめる
func newStudioRuleBoardSpec(values StudioRuleBoardSpecInput) (studiorule.BoardSpec, error) {
	invalid := input.Errors{}
	minSize, err := board.NewMinSize(values.MinSize)
	if err != nil {
		invalid = append(invalid, &input.TooSmall{Field: "minSize", Min: 1})
	}
	maxSize, err := board.NewMaxSize(values.MaxSize)
	if err != nil {
		invalid = append(invalid, &input.TooSmall{Field: "maxSize", Min: 1})
	}
	if len(invalid) > 0 {
		return studiorule.BoardSpec{}, invalid
	}
	sizeRange, err := board.NewSizeRange(minSize, maxSize)
	if err != nil {
		return studiorule.BoardSpec{}, input.Errors{&input.LessThan{Field: "maxSize", Than: "minSize"}}
	}
	return studiorule.BoardSpec{Size: sizeRange}, nil
}
