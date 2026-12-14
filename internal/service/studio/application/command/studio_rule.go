package command

import (
	"context"
	"errors"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/board"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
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

func NewStudioRuleHandler(
	store domain.EventStore, identifier domain.Identifier[studiorule.ID], now func() time.Time,
) *StudioRuleHandler {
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
func (c *StudioRuleHandler) ChangeBoardSpec(
	ctx context.Context, id uuid.UUID, revision int64, values StudioRuleBoardSpecInput,
) (ChangedStudioRule, error) {
	spec, err := newStudioRuleBoardSpec(values)
	if err != nil {
		return ChangedStudioRule{}, err
	}
	operatorID, studioRuleID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedStudioRule{}, err
	}
	next, err := boundary.ExecuteSince(
		ctx, c.store, studiorule.StudioRuleChangeBoardSpecBoundary(studioRuleID), revision,
		func(state studiorule.StudioRuleChangeBoardSpecState) ([]domain.Event, error) {
			return studiorule.DecideStudioRuleChangeBoardSpec(state, studiorule.StudioRuleChangeBoardSpecCommand{
				StudioRuleID:        studioRuleID,
				Spec:                spec,
				ChangedByOperatorID: operatorID,
			}, c.now())
		},
	)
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
	nameLoaded, err := c.store.Load(ctx, studiorule.StudioRuleNameTag(name))
	if err != nil {
		return studiorule.BoardSpec{}, err
	}
	nameUser, err := studiorule.EvolveStudioRuleNameUser(name, nameLoaded)
	if err != nil {
		return studiorule.BoardSpec{}, err
	}
	if !nameUser.Used {
		return studiorule.BoardSpec{}, ErrDefaultStudioRuleNotFound
	}
	specLoaded, err := c.store.Load(ctx, studiorule.StudioRuleBoardSpecTag(nameUser.StudioRuleID))
	if err != nil {
		return studiorule.BoardSpec{}, err
	}
	state, err := studiorule.EvolveStudioRuleBoardSpecRead(nameUser.StudioRuleID, specLoaded)
	if errors.Is(err, studiorule.ErrStudioRuleNotFound) {
		return studiorule.BoardSpec{}, ErrDefaultStudioRuleNotFound
	}
	if err != nil {
		return studiorule.BoardSpec{}, err
	}
	return state.Spec, nil
}

// 登録の流れと、衝突のやり直しを取引の外で囲む理由は GameRuleHandler.register と同じ
func (c *StudioRuleHandler) register(ctx context.Context, name studiorule.Name) (ChangedStudioRule, error) {
	return boundary.RetryOnConflict(ctx, func() (ChangedStudioRule, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) (ChangedStudioRule, error) {
			studioRuleID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return ChangedStudioRule{}, err
			}
			saved, err := boundary.ExecuteOnce(
				ctx, c.store, studiorule.StudioRuleRegisterBoundary(studioRuleID, name),
				func(state studiorule.StudioRuleRegisterState) ([]domain.Event, error) {
					return studiorule.DecideStudioRuleRegister(state, studiorule.StudioRuleRegisterCommand{
						StudioRuleID: studioRuleID,
						PublicID:     publicID,
						Name:         name,
					}, c.now())
				},
			)
			if err != nil {
				return ChangedStudioRule{}, err
			}
			return ChangedStudioRule{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
		})
	})
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。各メソッドが boundary.ExecuteSince を直接呼ぶ理由は GrantDeckHandler.prepare と同じ
func (c *StudioRuleHandler) prepare(ctx context.Context, publicID uuid.UUID) (operator.ID, studiorule.ID, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return 0, 0, ErrNotOperator
	}
	studioRuleID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, 0, ErrStudioRuleNotFound
	}
	if err != nil {
		return 0, 0, err
	}
	return operatorID, studioRuleID, nil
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
