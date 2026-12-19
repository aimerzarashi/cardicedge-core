package command

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/master"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcavatar"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcdeck"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/npcmindset"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/authentication"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/service/studio/application/input"
)

type NPCAvatarHandler struct {
	store      domain.EventStore
	identifier domain.Identifier[npcavatar.ID]
	// 割り当てる NPC のデッキ・思考パターンの公開 ID を引く。ほかの種類の ID は引けないので、種類の違いも「無い」になる
	npcDecks    domain.Identifier[npcdeck.ID]
	npcMindsets domain.Identifier[npcmindset.ID]
	now         func() time.Time
}

func NewNPCAvatarHandler(
	store domain.EventStore,
	identifier domain.Identifier[npcavatar.ID],
	npcDecks domain.Identifier[npcdeck.ID],
	npcMindsets domain.Identifier[npcmindset.ID],
	now func() time.Time,
) *NPCAvatarHandler {
	return &NPCAvatarHandler{
		store:       store,
		identifier:  identifier,
		npcDecks:    npcDecks,
		npcMindsets: npcMindsets,
		now:         now,
	}
}

// 操作の結果は、公開 ID と新しい revision だけにする（理由は ChangedNPCDeck と同じ）
type ChangedNPCAvatar struct {
	ID       uuid.UUID
	Revision int64
}

// 使用可・未公開の NPC のアバターを、使うデッキ・思考パターンが空のまま作る。操作した人は context のオペレーター。
// 入力の誤りは input.Errors、使われている名前（公開・使用可否によらず、すべての NPC のアバターの中で）なら ErrNPCAvatarNameAlreadyInUse。
// revision は名前も持つ登録のイベントの位置
func (c *NPCAvatarHandler) Register(ctx context.Context, nameValue string) (ChangedNPCAvatar, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return ChangedNPCAvatar{}, ErrNotOperator
	}
	name, invalid := newNPCAvatarName("name", nameValue)
	if invalid != nil {
		return ChangedNPCAvatar{}, input.Errors{invalid}
	}
	// 衝突のやり直しを取引の外で囲む理由と、名前のタグで衝突したら ID を発行し直して判断し直す理由は CardHandler.register と同じ
	registered, err := domain.RetryOnConflict(ctx, func() (ChangedNPCAvatar, error) {
		// 発行した ID とイベントを同じ取引で確定する（登録できなければ、ID も残さない）
		return rdb.Transact(ctx, func(ctx context.Context) (ChangedNPCAvatar, error) {
			npcAvatarID, publicID, err := c.identifier.Issue(ctx)
			if err != nil {
				return ChangedNPCAvatar{}, err
			}
			command := npcavatar.RegisterCommand{
				NPCAvatarID:            npcAvatarID,
				PublicID:               publicID,
				Name:                   name,
				RegisteredByOperatorID: operatorID,
			}
			saved, err := domain.ExecuteOnce(ctx, c.store, command, c.now())
			if err != nil {
				return ChangedNPCAvatar{}, err
			}
			return ChangedNPCAvatar{ID: publicID, Revision: saved[len(saved)-1].Position}, nil
		})
	})
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return registered, nil
}

// 変える・消す操作は、どれも revision が画面で見た時点。登録していなければ ErrNPCAvatarNotFound、削除したなら ErrNPCAvatarDeleted、
// その時点より後に、操作が読むタグでこの NPC のアバターが変わっていれば ErrRevisionConflict。
// 変わらない操作（同じ名前・同じ割り当て等）は revision を進めない。
// 名前・割り当ては状態によらず変えられる（core#226。ライフサイクルの状態をほかの情報と依存させないため）

// 名前を変える。入力の誤りは input.Errors、ほかの NPC のアバターが使っている名前は ErrNPCAvatarNameAlreadyInUse。
// 書くのは名簿のタグだけなので、割り当て・状態の変更とは衝突しない
func (c *NPCAvatarHandler) Rename(
	ctx context.Context, id uuid.UUID, revision int64, nameValue string,
) (ChangedNPCAvatar, error) {
	name, invalid := newNPCAvatarName("name", nameValue)
	if invalid != nil {
		return ChangedNPCAvatar{}, input.Errors{invalid}
	}
	operatorID, npcAvatarID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	command := npcavatar.RenameCommand{
		NPCAvatarID:         npcAvatarID,
		Name:                name,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return ChangedNPCAvatar{ID: id, Revision: next}, nil
}

// 使うデッキの一覧を deckIDs（NPC のデッキの公開 ID）に置き換える。一覧は 0 件でもよく、件数の上限は持たない
// （決まりから導ける値が無く、新しい決まりをここで作らないため）。入力の誤りはまとめて input.Errors で返す。項目名は deckIds.<番号>
// （同じデッキの 2 つ目以降は input.Duplicated、無い・削除した・NPC のデッキでないものは input.NotFound、新しく割り当てるもので
// 使用不可のものは input.Unavailable）。同じデッキの集まりなら（順番だけ違っても）変えずに成功する。
// 新しく割り当てるデッキのライフサイクルのタグを読むタグで読み、保存までに使用不可になれば衝突して読み直す（core#231）。
// 書くのは使うデッキのタグだけなので、思考パターン・名前・状態の変更とは衝突しない
func (c *NPCAvatarHandler) SetDecks(
	ctx context.Context, id uuid.UUID, revision int64, deckIDs []uuid.UUID,
) (ChangedNPCAvatar, error) {
	npcDeckIDs, err := parseAssignments(ctx, "deckIds", c.npcDecks, deckIDs)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	operatorID, npcAvatarID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	command := npcavatar.SetDecksCommand{
		NPCAvatarID:         npcAvatarID,
		NPCDeckIDs:          npcDeckIDs,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if unavailable, ok := errors.AsType[*npcavatar.AssignmentUnavailableError[npcdeck.ID]](err); ok {
		return ChangedNPCAvatar{}, unavailableAssignments(
			"deckIds", npcDeckIDs, unavailable.NotFoundIDs, unavailable.UnavailableIDs,
		)
	}
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return ChangedNPCAvatar{ID: id, Revision: next}, nil
}

// 使う思考パターンの一覧を mindsetIDs（NPC の思考パターンの公開 ID）に置き換える。作りと誤りは SetDecks と同じで、項目名は mindsetIds.<番号>。
// 書くのは使う思考パターンのタグだけなので、デッキ・名前・状態の変更とは衝突しない
func (c *NPCAvatarHandler) SetMindsets(
	ctx context.Context, id uuid.UUID, revision int64, mindsetIDs []uuid.UUID,
) (ChangedNPCAvatar, error) {
	npcMindsetIDs, err := parseAssignments(ctx, "mindsetIds", c.npcMindsets, mindsetIDs)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	operatorID, npcAvatarID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	command := npcavatar.SetMindsetsCommand{
		NPCAvatarID:         npcAvatarID,
		NPCMindsetIDs:       npcMindsetIDs,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if unavailable, ok := errors.AsType[*npcavatar.AssignmentUnavailableError[npcmindset.ID]](err); ok {
		return ChangedNPCAvatar{}, unavailableAssignments(
			"mindsetIds", npcMindsetIDs, unavailable.NotFoundIDs, unavailable.UnavailableIDs,
		)
	}
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return ChangedNPCAvatar{ID: id, Revision: next}, nil
}

// 公開 ID を内部 ID にする。誤りは最初の 1 つで止めず、まとめて返す（parseCardCounts と同じ）。
// 削除したものも識別子は残るので、ここでは引ける（削除したかは Decide が、読んだライフサイクルで見分ける）
func parseAssignments[I domain.ID](
	ctx context.Context, field string, identifier domain.Identifier[I], publicIDs []uuid.UUID,
) ([]I, error) {
	resolved, err := identifier.ResolveAll(ctx, publicIDs)
	if err != nil {
		return nil, err
	}
	invalid := input.Errors{}
	ids := make([]I, 0, len(publicIDs))
	seen := make(map[uuid.UUID]bool, len(publicIDs))
	for i, publicID := range publicIDs {
		itemField := fmt.Sprintf("%s.%d", field, i)
		if seen[publicID] {
			invalid = append(invalid, &input.Duplicated{Field: itemField})
			continue
		}
		seen[publicID] = true
		id, found := resolved[publicID]
		if !found {
			invalid = append(invalid, &input.NotFound{Field: itemField})
			continue
		}
		ids = append(ids, id)
	}
	if len(invalid) > 0 {
		return nil, invalid
	}
	return ids, nil
}

// Decide が返した、使えない新しい割り当てを、入力の番号（requested の並び。parseAssignments の結果なので入力と同じ並び）の項目に写す。
// 無い・削除したものは input.NotFound、使用不可のものは input.Unavailable
func unavailableAssignments[I comparable](field string, requested, notFoundIDs, unavailableIDs []I) input.Errors {
	invalid := input.Errors{}
	for i, id := range requested {
		itemField := fmt.Sprintf("%s.%d", field, i)
		switch {
		case slices.Contains(notFoundIDs, id):
			invalid = append(invalid, &input.NotFound{Field: itemField})
		case slices.Contains(unavailableIDs, id):
			invalid = append(invalid, &input.Unavailable{Field: itemField})
		}
	}
	return invalid
}

// 公開する（今の姿の Snapshot を出す）。使用可なら、満たしていない条件のすべてを *NotPublishableError で返す。
// 公開する中身が画面の見た時点より後に変わっていれば断る
func (c *NPCAvatarHandler) Publish(ctx context.Context, id uuid.UUID, revision int64) (ChangedNPCAvatar, error) {
	operatorID, npcAvatarID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	// 先に読む理由は PresetDeckHandler.Publish と同じ
	loaded, err := c.store.Load(
		ctx,
		npcavatar.DecksSpecTag(npcAvatarID),
		npcavatar.MindsetsSpecTag(npcAvatarID),
	)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	npcDeckIDs, err := npcavatar.EvolveDecks(npcAvatarID, loaded)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	npcMindsetIDs, err := npcavatar.EvolveMindsets(npcAvatarID, loaded)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	command := npcavatar.PublishCommand{
		NPCAvatarID:           npcAvatarID,
		NPCDeckIDs:            npcDeckIDs,
		NPCMindsetIDs:         npcMindsetIDs,
		PublishedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if refused, ok := errors.AsType[*npcavatar.NotPublishableError](err); ok {
		return ChangedNPCAvatar{}, c.notPublishable(ctx, refused.Problems)
	}
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return ChangedNPCAvatar{ID: id, Revision: next}, nil
}

// 使用可否を変える。同じ値なら変えずに成功する。参照しているマスタがあっても断らない（参照する側が、公開するときに確かめるため。core#231）
func (c *NPCAvatarHandler) ChangeAvailability(
	ctx context.Context, id uuid.UUID, revision int64, availabilityValue string,
) (ChangedNPCAvatar, error) {
	availability, err := master.NewAvailability(availabilityValue)
	if err != nil {
		return ChangedNPCAvatar{}, input.Errors{&input.InvalidFormat{Field: "availability"}}
	}
	operatorID, npcAvatarID, err := c.prepare(ctx, id)
	if err != nil {
		return ChangedNPCAvatar{}, err
	}
	command := npcavatar.ChangeAvailabilityCommand{
		NPCAvatarID:         npcAvatarID,
		Availability:        availability,
		ChangedByOperatorID: operatorID,
	}
	next, err := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	if err != nil {
		return ChangedNPCAvatar{}, npcAvatarError(err)
	}
	return ChangedNPCAvatar{ID: id, Revision: next}, nil
}

// 公開したことが無いものだけ消せる（公開したものはスターターセット等から使われうるため）。公開したことがあれば ErrNPCAvatarAlreadyPublished。
// 名前も手放す（後でほかの NPC のアバターが使える）。識別子の行は残す（イベントが ID を指し続けるため。core#223 の決定 E）。
// 使うデッキ・使う思考パターン・ライフサイクル・名前のどれかが画面の見た時点より後に変わっていれば断る（削除はすべての面を終えるため）
func (c *NPCAvatarHandler) Delete(ctx context.Context, id uuid.UUID, revision int64) error {
	operatorID, npcAvatarID, err := c.prepare(ctx, id)
	if err != nil {
		return err
	}
	command := npcavatar.DeleteCommand{
		NPCAvatarID:         npcAvatarID,
		DeletedByOperatorID: operatorID,
	}
	_, executed := domain.ExecuteSince(ctx, c.store, command, revision, c.now())
	return npcAvatarError(executed)
}

// 変える操作に共通の前処理（操作した人と、公開 ID の内部 ID）。各メソッドが domain.ExecuteSince を直接呼ぶ理由は CardHandler.prepare と同じ
func (c *NPCAvatarHandler) prepare(ctx context.Context, publicID uuid.UUID) (operator.ID, npcavatar.ID, error) {
	operatorID, ok := authentication.Operator(ctx)
	if !ok {
		return 0, 0, ErrNotOperator
	}
	npcAvatarID, err := c.resolve(ctx, publicID)
	if err != nil {
		return 0, 0, err
	}
	return operatorID, npcAvatarID, nil
}

func (c *NPCAvatarHandler) resolve(ctx context.Context, publicID uuid.UUID) (npcavatar.ID, error) {
	npcAvatarID, err := c.identifier.Resolve(ctx, publicID)
	if errors.Is(err, domain.ErrEntityNotFound) {
		return 0, ErrNPCAvatarNotFound
	}
	return npcAvatarID, err
}

// presentation 層にドメインのエラーを見せないため、application 層のエラーに変える
func npcAvatarError(err error) error {
	switch {
	case errors.Is(err, npcavatar.ErrNPCAvatarNotFound):
		return ErrNPCAvatarNotFound
	case errors.Is(err, npcavatar.ErrNPCAvatarDeleted):
		return ErrNPCAvatarDeleted
	case errors.Is(err, npcavatar.ErrNameAlreadyRegistered):
		return ErrNPCAvatarNameAlreadyInUse
	case errors.Is(err, npcavatar.ErrAlreadyPublished):
		return ErrNPCAvatarAlreadyPublished
	default:
		return err
	}
}

// 入力の誤りでなければ input.Error は nil
func newNPCAvatarName(field, value string) (npcavatar.Name, input.Error) {
	name, err := npcavatar.NewName(value)
	switch {
	case errors.Is(err, npcavatar.ErrNameEmpty):
		return "", &input.Required{Field: field}
	case errors.Is(err, npcavatar.ErrNameTooLong):
		return "", &input.TooLong{Field: field, Max: npcavatar.MaxNameLength}
	case err != nil:
		return "", &input.InvalidFormat{Field: field}
	}
	return name, nil
}

func (c *NPCAvatarHandler) notPublishable(ctx context.Context, refused []npcavatar.PublishProblem) error {
	problems := make([]PublishProblem, 0, len(refused))
	for _, problem := range refused {
		switch found := problem.(type) {
		case npcavatar.NPCDeckMissing:
			problems = append(problems, AssignmentMissing{Kind: MasterKindNPCDeck})
		case npcavatar.NPCMindsetMissing:
			problems = append(problems, AssignmentMissing{Kind: MasterKindNPCMindset})
		case npcavatar.NPCDecksUnavailable:
			references, err := npcDeckReferences(ctx, c.store, c.npcDecks, found.NPCDeckIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnavailable{References: references})
		case npcavatar.NPCDecksUnpublished:
			references, err := npcDeckReferences(ctx, c.store, c.npcDecks, found.NPCDeckIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnpublished{References: references})
		case npcavatar.NPCMindsetsUnavailable:
			references, err := npcMindsetReferences(ctx, c.store, c.npcMindsets, found.NPCMindsetIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnavailable{References: references})
		case npcavatar.NPCMindsetsUnpublished:
			references, err := npcMindsetReferences(ctx, c.store, c.npcMindsets, found.NPCMindsetIDs)
			if err != nil {
				return err
			}
			problems = append(problems, ReferencesUnpublished{References: references})
		default:
			return fmt.Errorf("command: unknown publish problem: %T", problem)
		}
	}
	return &NotPublishableError{Problems: problems}
}
