package command

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/matchaction"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type NPCMindsetHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[npcmindset.ID]
	now        func() time.Time
}

func NewNPCMindsetHandler(
	store domain.EventStore, identifier domain.Identifier[npcmindset.ID], now func() time.Time,
) *NPCMindsetHandler {
	return &NPCMindsetHandler{store: store, identifier: identifier, now: now}
}

// 操作の結果は、公開 ID と新しい revision だけにする（理由は ChangedNPCDeck と同じ）
type ChangedNPCMindset struct {
	ID       uuid.UUID
	Revision int64
}

// 使用可・未公開の思考パターンを作る。登録のときの重みはすべて 1（domain の既定値）。操作した人は context のオペレーター。
// 入力の誤りは input.Errors、使われている名前（公開・使用可否によらず、すべての思考パターンの中で）なら ErrNPCMindsetNameAlreadyInUse。
// revision は名前も持つ登録のイベントの位置
func (c *NPCMindsetHandler) Register(ctx context.Context, nameValue string) (ChangedNPCMindset, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	name, invalid := newNPCMindsetName("name", nameValue)
	if invalid != nil {
		return ChangedNPCMindset{}, input.Errors{invalid}
	}
	// 衝突のやり直しを取引の外で囲む理由と、名前のタグで衝突したら ID を発行し直して判断し直す理由は CardHandler.register と同じ
	registered, err := domain.RetryOnConflict(ctx, func() (ChangedNPCMindset, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) (ChangedNPCMindset, error) {
			npcMindsetID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return ChangedNPCMindset{}, err
			}
			command := npcmindset.RegisterCommand{
				NPCMindsetID:           npcMindsetID,
				PublicID:               publicID,
				Name:                   name,
				RegisteredByOperatorID: operatorID,
			}
			saved, err := domain.ExecuteOnce(ctx, c.store, command, c.now())
			if err != nil {
				return ChangedNPCMindset{}, err
			}
			return ChangedNPCMindset{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
		})
	})
	if err != nil {
		return ChangedNPCMindset{}, npcMindsetError(err)
	}
	return registered, nil
}

// 変える・消す操作は、どれも revision が画面で見た時点。無い・削除したなら ErrNPCMindsetNotFound、その時点より後に、操作が読む境界で
// この思考パターンが変わっていれば ErrRevisionConflict。変わらない操作（同じ名前・同じ重み等）は revision を進めない。
// 名前・重みは状態によらず変えられる（core#226。ライフサイクルの状態をほかの情報と依存させないため）

// 名前を変える。入力の誤りは input.Errors、ほかの思考パターンが使っている名前は ErrNPCMindsetNameAlreadyInUse。
// 書くのは名簿のタグだけなので、重み・状態の変更とは衝突しない
func (c *NPCMindsetHandler) Rename(
	ctx context.Context, id uuid.UUID, revision int64, nameValue string,
) (ChangedNPCMindset, error) {
	if _, ok := authentication.Operator(ctx); !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	name, invalid := newNPCMindsetName("name", nameValue)
	if invalid != nil {
		return ChangedNPCMindset{}, input.Errors{invalid}
	}
	operatorID, npcMindsetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	command := npcmindset.RenameCommand{
		NPCMindsetID:        npcMindsetID,
		Name:                name,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedNPCMindset{}, npcMindsetError(err)
	}
	return ChangedNPCMindset{ID: id, Revision: next}, nil
}

// 行動の種類ごとの重みを、渡した全種類の重みに置き換える。入力の誤りはまとめて input.Errors で返す。項目名は weights.<番号>（同じ種類の
// 2 つ目以降は input.Duplicated、範囲外の重みは weights.<番号>.weight の input.OutOfRange。範囲は 0〜100）。
// 種類のすべてがそろっていなければ weights の input.Required（知らない種類は、入力の型（enum）が作らせない）。
// 書くのは行動の種類の重みのタグだけなので、採点基準の重み・名前・状態の変更とは衝突しない
func (c *NPCMindsetHandler) SetActionWeights(
	ctx context.Context, id uuid.UUID, revision int64, weights []ActionWeightInput,
) (ChangedNPCMindset, error) {
	if _, ok := authentication.Operator(ctx); !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	actionWeights, err := parseActionWeights(weights)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	operatorID, npcMindsetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	command := npcmindset.SetActionWeightsCommand{
		NPCMindsetID:        npcMindsetID,
		ActionWeights:       actionWeights,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedNPCMindset{}, npcMindsetError(err)
	}
	return ChangedNPCMindset{ID: id, Revision: next}, nil
}

// 採点基準ごとの重みを、渡した全基準の重みに置き換える。誤りの項目名と意味、衝突しないものは SetActionWeights と同じ
func (c *NPCMindsetHandler) SetCriterionWeights(
	ctx context.Context, id uuid.UUID, revision int64, weights []CriterionWeightInput,
) (ChangedNPCMindset, error) {
	if _, ok := authentication.Operator(ctx); !ok {
		return ChangedNPCMindset{}, ErrNotOperator
	}
	criterionWeights, err := parseCriterionWeights(weights)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	operatorID, npcMindsetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	command := npcmindset.SetCriterionWeightsCommand{
		NPCMindsetID:        npcMindsetID,
		CriterionWeights:    criterionWeights,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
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
			invalid = append(invalid, &input.OutOfRange{
				Field: field + ".weight",
				Min:   npcmindset.MinWeight,
				Max:   npcmindset.MaxWeight,
			})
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
			invalid = append(invalid, &input.OutOfRange{
				Field: field + ".weight",
				Min:   npcmindset.MinWeight,
				Max:   npcmindset.MaxWeight,
			})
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

// 公開する（今の姿の Snapshot を出す）。使用可なら、満たしていない条件のすべてを *NotPublishableError で返す。
// 公開する中身が画面の見た時点より後に変わっていれば断る
func (c *NPCMindsetHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedNPCMindset, error) {
	operatorID, npcMindsetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	command := npcmindset.PublishCommand{NPCMindsetID: npcMindsetID, PublishedByOperatorID: operatorID}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedNPCMindset{}, npcMindsetError(err)
	}
	return ChangedNPCMindset{ID: id, Revision: next}, nil
}

// 使用可否を変える。同じ値なら変えずに成功する。参照しているマスタがあっても断らない（参照する側が、公開するときに確かめるため。core#231）
func (c *NPCMindsetHandler) ChangeAvailability(
	ctx context.Context, id uuid.UUID, revision int64, availabilityValue string,
) (ChangedNPCMindset, error) {
	availability, err := master.NewAvailability(availabilityValue)
	if err != nil {
		return ChangedNPCMindset{}, input.Errors{&input.InvalidFormat{Field: "availability"}}
	}
	operatorID, npcMindsetID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCMindset{}, err
	}
	command := npcmindset.ChangeAvailabilityCommand{
		NPCMindsetID:        npcMindsetID,
		Availability:        availability,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedNPCMindset{}, npcMindsetError(err)
	}
	return ChangedNPCMindset{ID: id, Revision: next}, nil
}

// 公開したことが無いものだけ消せる（公開したものは NPC のアバターから使われうるため）。公開したことがあれば ErrNPCMindsetAlreadyPublished。
// 名前も手放す（後でほかの思考パターンが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）
func (c *NPCMindsetHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, npcMindsetID, err := c.prepare(ctx, id)
	if err != nil {
		return err
	}
	command := npcmindset.DeleteCommand{
		NPCMindsetID:        npcMindsetID,
		DeletedByOperatorID: operatorID,
	}
	_, executed := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	return npcMindsetError(executed)
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。各メソッドが domain.ExecuteSince を直接呼ぶ理由は CardHandler.prepare と同じ
func (c *NPCMindsetHandler) prepare(ctx context.Context, publicID uuid.UUID) (operator.ID, npcmindset.ID, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return 0, 0, ErrNotOperator
	}
	npcMindsetID, err := c.resolve(ctx, publicID)
	if err != nil {
		return 0, 0, err
	}
	return operatorID, npcMindsetID, nil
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
	case errors.Is(err, npcmindset.ErrNPCMindsetDeleted):
		return ErrNPCMindsetDeleted
	case errors.Is(err, npcmindset.ErrNameAlreadyRegistered):
		return ErrNPCMindsetNameAlreadyInUse
	case errors.Is(err, npcmindset.ErrAlreadyPublished):
		return ErrNPCMindsetAlreadyPublished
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
