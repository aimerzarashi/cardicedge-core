package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/command/boundary"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type NPCMindsetHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[npcmindset.ID]
	now        func() time.Time
}

func NewNPCMindsetHandler(store domain.EventStore, identifier domain.Identifier[npcmindset.ID], now func() time.Time) *NPCMindsetHandler {
	return &NPCMindsetHandler{store: store, identifier: identifier, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（理由は ChangedNPCDeck と同じ）
type ChangedNPCMindset struct {
	ID       uuid.UUID
	Revision int64
}

// 準備中の思考パターンを作る。登録のときの重みはすべて 1（domain の既定値）。操作した人は context のオペレーター。
// 入力の誤りは input.Errors、使われている名前（状態によらず、すべての思考パターンの中で）なら ErrNPCMindsetNameAlreadyInUse。
// revision は保存した最後のイベント（名前の登録）の位置（理由は NPCDeckHandler.Register と同じ）
func (c *NPCMindsetHandler) Register(ctx context.Context, nameValue string) (ChangedNPCMindset, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	name, invalid := newNPCMindsetName("name", nameValue)
	if invalid != nil {
		return ChangedNPCMindset{}, input.Errors{invalid}
	}
	// 名前のタグで衝突したら読み直して判断し直す（理由は CardHandler.register と同じ）
	registered, err := boundary.RetryOnConflict(ctx, func() (ChangedNPCMindset, error) {
		return c.registerOnce(ctx, operatorID, name)
	})
	if errors.Is(err, npcmindset.ErrNameAlreadyRegistered) {
		return ChangedNPCMindset{}, ErrNPCMindsetNameAlreadyInUse
	}
	return registered, err
}

func (c *NPCMindsetHandler) registerOnce(ctx context.Context, operatorID operator.ID, name npcmindset.Name) (ChangedNPCMindset, error) {
	// 取引の外で読む理由は OperatorHandler.register と同じ。持ち主のタグは読まない（これから発行する ID なので、イベントは無い）
	loaded, err := c.store.Load(ctx, npcmindset.NPCMindsetNameTag(name))
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	now := c.now()
	// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
	return rdb.Transact(ctx, func(ctx context.Context) (ChangedNPCMindset, error) {
		npcMindsetID, publicID, err := c.identifier.Issue(ctx)
		if err != nil {
			return ChangedNPCMindset{}, err
		}
		nameState, err := npcmindset.EvolveNPCMindsetName(npcMindsetID, name, loaded)
		if err != nil {
			return ChangedNPCMindset{}, err
		}
		mindsetState := npcmindset.NPCMindsetInitialState(npcMindsetID)
		registered, err := npcmindset.DecideNPCMindsetRegister(mindsetState, npcmindset.NPCMindsetRegisterCommand{PublicID: publicID, RegisteredByOperatorID: operatorID}, now)
		if err != nil {
			return ChangedNPCMindset{}, err
		}
		nameRegistered, err := npcmindset.DecideNPCMindsetNameRegister(nameState, npcmindset.NPCMindsetNameRegisterCommand{NPCMindsetID: npcMindsetID, Name: name}, now)
		if err != nil {
			return ChangedNPCMindset{}, err
		}
		versions, err := domain.MergeVersions(mindsetState, nameState)
		if err != nil {
			return ChangedNPCMindset{}, err
		}
		saved, err := c.store.Save(ctx, domain.SaveCondition{Write: versions}, append(registered, nameRegistered...))
		if err != nil {
			return ChangedNPCMindset{}, err
		}
		return ChangedNPCMindset{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
	})
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrNPCMindsetNotFound、その時点より後に、操作が読む境界で
// この思考パターンが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前・同じ重み等）は revision を進めない。
// 名前・重みは状態によらず変えられる（core#226。ライフサイクルの状態をほかの情報と依存させないため）

// 名前を変える。入力の誤りは input.Errors、ほかの思考パターンが使っている名前は ErrNPCMindsetNameAlreadyInUse。
// 書くのは名簿のタグだけなので、重み・状態の変更とは衝突しない
func (c *NPCMindsetHandler) Rename(ctx context.Context, id uuid.UUID, revision int64, nameValue string) (ChangedNPCMindset, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	name, invalid := newNPCMindsetName("name", nameValue)
	if invalid != nil {
		return ChangedNPCMindset{}, input.Errors{invalid}
	}
	npcMindsetID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCMindsetName(npcMindsetID, name), revision, func(state npcmindset.NPCMindsetNameState) ([]domain.Event, error) {
		return npcmindset.DecideNPCMindsetNameChange(state, npcmindset.NPCMindsetNameChangeCommand{NPCMindsetID: npcMindsetID, Name: name, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedNPCMindset{}, npcMindsetError(err)
	}
	return ChangedNPCMindset{ID: id, Revision: next}, nil
}

// 行動の種類ごとの重みを、渡した全種類の重みに置き換える。入力の誤りはまとめて input.Errors で返す。項目名は weights.<番号>（同じ種類の
// 2 つ目以降は input.Duplicated、範囲外の重みは weights.<番号>.weight の input.OutOfRange。範囲は 0〜100）。
// 種類のすべてがそろっていなければ weights の input.Required（知らない種類は、入力の型（enum）が作らせない）。
// 書くのは行動の種類の重みのタグだけなので、採点基準の重み・名前・状態の変更とは衝突しない
func (c *NPCMindsetHandler) SetActionWeights(ctx context.Context, id uuid.UUID, revision int64, weights []ActionWeightInput) (ChangedNPCMindset, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	actionWeights, err := parseActionWeights(weights)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	npcMindsetID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCMindsetActionWeights(npcMindsetID), revision, func(state npcmindset.NPCMindsetActionWeights) ([]domain.Event, error) {
		return npcmindset.DecideNPCMindsetSetActionWeights(state, npcmindset.NPCMindsetSetActionWeightsCommand{ActionWeights: actionWeights, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedNPCMindset{}, npcMindsetError(err)
	}
	return ChangedNPCMindset{ID: id, Revision: next}, nil
}

// 採点基準ごとの重みを、渡した全基準の重みに置き換える。誤りの項目名と意味、衝突しないものは SetActionWeights と同じ
func (c *NPCMindsetHandler) SetCriterionWeights(ctx context.Context, id uuid.UUID, revision int64, weights []CriterionWeightInput) (ChangedNPCMindset, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	criterionWeights, err := parseCriterionWeights(weights)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	npcMindsetID, err := c.resolve(ctx, id)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCMindsetCriterionWeights(npcMindsetID), revision, func(state npcmindset.NPCMindsetCriterionWeights) ([]domain.Event, error) {
		return npcmindset.DecideNPCMindsetSetCriterionWeights(state, npcmindset.NPCMindsetSetCriterionWeightsCommand{CriterionWeights: criterionWeights, ChangedByOperatorID: operatorID}, c.now())
	})
	if err != nil {
		return ChangedNPCMindset{}, npcMindsetError(err)
	}
	return ChangedNPCMindset{ID: id, Revision: next}, nil
}

// 行動の種類とその重み。種類は application 層の入力として文字列で受け、ここで domain の値にする（presentation 層に domain を見せないため）
type ActionWeightInput struct {
	Action string
	Weight int
}

type CriterionWeightInput struct {
	Criterion string
	Weight    int
}

func parseActionWeights(inputs []ActionWeightInput) (npcmindset.ActionWeights, error) {
	invalid := input.Errors{}
	weights := make(npcmindset.ActionWeights, len(inputs))
	for i, in := range inputs {
		field := fmt.Sprintf("weights.%d", i)
		action, err := matchaction.NewAction(in.Action)
		if err != nil {
			invalid = append(invalid, &input.InvalidFormat{Field: field})
			continue
		}
		if _, seen := weights[action]; seen {
			invalid = append(invalid, &input.Duplicated{Field: field})
			continue
		}
		weight, err := npcmindset.NewWeight(in.Weight)
		if err != nil {
			invalid = append(invalid, &input.OutOfRange{Field: field + ".weight", Min: npcmindset.MinWeight, Max: npcmindset.MaxWeight})
			// 重みの誤りでも種類は使ったことにする（同じ種類の重複と、足りない種類を二重に報告しないため）
			weights[action] = 0
			continue
		}
		weights[action] = weight
	}
	if len(invalid) == 0 && len(weights) != len(matchaction.Actions()) {
		invalid = append(invalid, &input.Required{Field: "weights"})
	}
	if len(invalid) > 0 {
		return nil, invalid
	}
	return weights, nil
}

func parseCriterionWeights(inputs []CriterionWeightInput) (npcmindset.CriterionWeights, error) {
	invalid := input.Errors{}
	weights := make(npcmindset.CriterionWeights, len(inputs))
	for i, in := range inputs {
		field := fmt.Sprintf("weights.%d", i)
		criterion, err := npcmindset.NewCriterion(in.Criterion)
		if err != nil {
			invalid = append(invalid, &input.InvalidFormat{Field: field})
			continue
		}
		if _, seen := weights[criterion]; seen {
			invalid = append(invalid, &input.Duplicated{Field: field})
			continue
		}
		weight, err := npcmindset.NewWeight(in.Weight)
		if err != nil {
			invalid = append(invalid, &input.OutOfRange{Field: field + ".weight", Min: npcmindset.MinWeight, Max: npcmindset.MaxWeight})
			weights[criterion] = 0
			continue
		}
		weights[criterion] = weight
	}
	if len(invalid) == 0 && len(weights) != len(npcmindset.Criteria()) {
		invalid = append(invalid, &input.Required{Field: "weights"})
	}
	if len(invalid) > 0 {
		return nil, invalid
	}
	return weights, nil
}

// 公開中にする（使用不可からの公開し直しも）。公開に満たす条件は無い。すでに公開中なら変えずに成功する
func (c *NPCMindsetHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedNPCMindset, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(state npcmindset.NPCMindsetLifecycle) ([]domain.Event, error) {
		return npcmindset.DecideNPCMindsetPublish(state, npcmindset.NPCMindsetPublishCommand{PublishedByOperatorID: operatorID}, c.now())
	})
}

// 使用不可にする。すでに使用不可なら変えずに成功する。準備中なら ErrInvalidNPCMindsetStatusTransition
func (c *NPCMindsetHandler) Retire(ctx context.Context, id uuid.UUID, revision int64) (ChangedNPCMindset, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	return c.changeLifecycle(ctx, id, revision, func(state npcmindset.NPCMindsetLifecycle) ([]domain.Event, error) {
		return npcmindset.DecideNPCMindsetRetire(state, npcmindset.NPCMindsetRetireCommand{RetiredByOperatorID: operatorID}, c.now())
	})
}

// 準備中のものだけ消せる（公開したものは NPC のアバターから使われうるため）。準備中でなければ ErrNPCMindsetNotDraft。
// 名前も手放す（後でほかの思考パターンが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）
func (c *NPCMindsetHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ErrNotOperator
	}
	npcMindsetID, err := c.resolve(ctx, id)
	if err != nil {
		return err
	}
	_, err = boundary.RetryOnConflict(ctx, func() (struct{}, error) {
		return struct{}{}, c.deleteOnce(ctx, npcMindsetID, revision, operatorID)
	})
	// 上限まで衝突し続けたのは、先に変えられたのと同じに扱う（boundary.Change と同じ）
	if errors.Is(err, domain.ErrConflict) {
		return ErrRevisionConflict
	}
	return npcMindsetError(err)
}

// 2 つの重み・ライフサイクルの状態・名簿の持ち主の 4 つの境界を 1 回で読み、どれかが画面の見た時点より後に変わっていれば断る
// （理由は NPCDeckHandler.deleteOnce と同じ）
func (c *NPCMindsetHandler) deleteOnce(ctx context.Context, npcMindsetID npcmindset.ID, revision int64, operatorID operator.ID) error {
	loaded, err := c.store.Load(ctx,
		npcmindset.NPCMindsetActionWeightsSpecTag(npcMindsetID), npcmindset.NPCMindsetCriterionWeightsSpecTag(npcMindsetID),
		npcmindset.NPCMindsetLifecycleTag(npcMindsetID), npcmindset.NPCMindsetNameOwnerTag(npcMindsetID),
	)
	if err != nil {
		return err
	}
	actionState, err := npcmindset.EvolveNPCMindsetActionWeights(npcmindset.NPCMindsetActionWeightsInitialState(npcMindsetID), loaded)
	if err != nil {
		return err
	}
	actionWeights, ok := actionState.(npcmindset.NPCMindsetActionWeights)
	if !ok {
		return npcmindset.ErrNPCMindsetNotFound
	}
	criterionState, err := npcmindset.EvolveNPCMindsetCriterionWeights(npcmindset.NPCMindsetCriterionWeightsInitialState(npcMindsetID), loaded)
	if err != nil {
		return err
	}
	criterionWeights, ok := criterionState.(npcmindset.NPCMindsetCriterionWeights)
	if !ok {
		return npcmindset.ErrNPCMindsetNotFound
	}
	lifecycleState, err := npcmindset.EvolveNPCMindsetLifecycle(npcmindset.NPCMindsetLifecycleInitialState(npcMindsetID), loaded)
	if err != nil {
		return err
	}
	lifecycle, ok := lifecycleState.(npcmindset.NPCMindsetLifecycle)
	if !ok {
		return npcmindset.ErrNPCMindsetNotFound
	}
	nameState, err := npcmindset.EvolveNPCMindsetNameOwner(npcMindsetID, loaded)
	if err != nil {
		return err
	}
	if actionWeights.Position > revision || criterionWeights.Position > revision || lifecycle.Position > revision || nameState.Position > revision {
		return ErrRevisionConflict
	}
	events, err := npcmindset.DecideNPCMindsetDelete(actionWeights, criterionWeights, lifecycle, nameState, npcmindset.NPCMindsetDeleteCommand{DeletedByOperatorID: operatorID}, c.now())
	if err != nil {
		return err
	}
	versions, err := domain.MergeVersions(actionWeights, criterionWeights, lifecycle, nameState)
	if err != nil {
		return err
	}
	_, err = c.store.Save(ctx, domain.SaveCondition{Write: versions}, events)
	return err
}

func (c *NPCMindsetHandler) changeLifecycle(ctx context.Context, publicID uuid.UUID, revision int64, decide func(state npcmindset.NPCMindsetLifecycle) ([]domain.Event, error)) (ChangedNPCMindset, error) {
	npcMindsetID, err := c.resolve(ctx, publicID)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	next, err := boundary.Change(ctx, c.store, boundary.NPCMindsetLifecycle(npcMindsetID), revision, decide)
	if err != nil {
		return ChangedNPCMindset{}, npcMindsetError(err)
	}
	return ChangedNPCMindset{ID: publicID, Revision: next}, nil
}

func (c *NPCMindsetHandler) resolve(ctx context.Context, publicID uuid.UUID) (npcmindset.ID, error) {
	npcMindsetID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrNPCMindsetNotFound
	}
	return npcMindsetID, err
}

// presentation 層にドメインのエラーを見せないため、application 層のエラーに変える
func npcMindsetError(err error) error {
	switch {
	case errors.Is(err, npcmindset.ErrNPCMindsetNotFound):
		return ErrNPCMindsetNotFound
	case errors.Is(err, npcmindset.ErrNameAlreadyRegistered):
		return ErrNPCMindsetNameAlreadyInUse
	case errors.Is(err, npcmindset.ErrNotDraft):
		return ErrNPCMindsetNotDraft
	case errors.Is(err, npcmindset.ErrInvalidStatusTransition):
		return ErrInvalidNPCMindsetStatusTransition
	default:
		return err
	}
}

// 入力の誤りでなければ input.Error は nil
func newNPCMindsetName(field, value string) (npcmindset.Name, input.Error) {
	name, err := npcmindset.NewName(value)
	switch {
	case errors.Is(err, npcmindset.ErrNameEmpty):
		return "", &input.Required{Field: field}
	case errors.Is(err, npcmindset.ErrNameTooLong):
		return "", &input.TooLong{Field: field, Max: npcmindset.MaxNameLength}
	case err != nil:
		return "", &input.InvalidFormat{Field: field}
	}
	return name, nil
}
