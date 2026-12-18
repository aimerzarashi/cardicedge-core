package eventstore_test

import (
	"context"
	"encoding/json/v2"
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"
	"time"

	"github.com/aarondl/sqlboiler/v4/queries/qm"
	"github.com/google/uuid"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domaindef"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventstore"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/orm/sqlboiler/models"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/rdb/rdbtest"
)

func TestStore_LoadReturnsSavedEventsWithPositionsAndTagVersions(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	r := newRegistration(t)
	require.NoError(t, saveRegistration(t, ctx, store, loadRegistration(t, ctx, store, r), r))

	idTag := operator.LifecycleTag(r.operatorID)
	emailTag := operator.EmailTag(r.email)
	loaded, err := store.Load(ctx, idTag, emailTag)

	require.NoError(t, err)
	ids := savedEventIDs(t, ctx)
	require.Len(t, ids, 2)
	require.Len(t, loaded, 2)

	require.Equal(t, ids[0], loaded[0].Position)
	require.Equal(t, []domain.RecordedTag{{Tag: idTag, Version: 1}}, loaded[0].Tags)
	registered, ok := loaded[0].Event.(*operator.RegisteredEvent)
	require.True(t, ok)
	require.Equal(t, r.operatorID, registered.OperatorID)
	require.Equal(t, r.publicID, registered.PublicID)
	require.True(t, r.now.Equal(registered.OccurredAt))

	require.Equal(t, ids[1], loaded[1].Position)
	require.Equal(t, []domain.RecordedTag{{Tag: emailTag, Version: 1}}, loaded[1].Tags)
	emailRegistered, ok := loaded[1].Event.(*operator.EmailRegisteredEvent)
	require.True(t, ok)
	require.Equal(t, r.email, emailRegistered.Email)
	require.Equal(t, r.operatorID, emailRegistered.OperatorID)
	require.True(t, r.now.Equal(emailRegistered.OccurredAt))
}

func TestStore_LoadReturnsOnlyEventsCarryingTheTag(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	r := newRegistration(t)
	require.NoError(t, saveRegistration(t, ctx, store, loadRegistration(t, ctx, store, r), r))

	// 名簿の登録のイベントは、payload にオペレーター ID を持つが、オペレーターのタグは付けない
	loaded, err := store.Load(ctx, operator.LifecycleTag(r.operatorID))

	require.NoError(t, err)
	require.Len(t, loaded, 1)
	require.IsType(t, &operator.RegisteredEvent{}, loaded[0].Event)
}

func TestStore_LoadReturnsNothingForUnwrittenTag(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)

	loaded, err := store.Load(ctx, operator.EmailTag(newRegistration(t).email))

	require.NoError(t, err)
	require.Empty(t, loaded)
}

// 版はタグごとにイベントを数える。読んだタグで引いたイベントも、読んでいないタグの版まで持つ
func TestStore_LoadReturnsVersionsOfAllTagsOfEachEvent(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	r := newRegistration(t)
	require.NoError(t, saveRegistration(t, ctx, store, loadRegistration(t, ctx, store, r), r))
	account := newAccount(t)
	require.NoError(t, saveAccountLink(t, ctx, store, r.email, account))

	emailTag := operator.EmailTag(r.email)
	loaded, err := store.Load(ctx, emailTag)

	require.NoError(t, err)
	require.Len(t, loaded, 2)
	require.Equal(t, []domain.RecordedTag{{Tag: emailTag, Version: 1}}, loaded[0].Tags)
	require.Equal(t, []domain.RecordedTag{{Tag: emailTag, Version: 2}, {Tag: operator.AccountTag(account), Version: 1}}, loaded[1].Tags)
}

func TestStore_SaveReturnsTheSavedEventsAsLoadReturnsThem(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	r := newRegistration(t)
	versions, events := decideRegistration(t, loadRegistration(t, ctx, store, r), r)

	saved, err := store.Save(ctx, domain.SaveCondition{Write: versions}, events)

	require.NoError(t, err)
	loaded, err := store.Load(ctx, operator.LifecycleTag(r.operatorID), operator.EmailTag(r.email))
	require.NoError(t, err)
	require.Len(t, saved, 2)
	for i := range saved {
		require.Equal(t, loaded[i].Position, saved[i].Position)
		require.Equal(t, loaded[i].Tags, saved[i].Tags)
		require.Same(t, events[i], saved[i].Event)
	}
}

func TestStore_HasTagTypeAnswersWhetherAnyEventWasSaved(t *testing.T) {
	// 種類だけで読むので、ほかのテストの行が無い DB で確かめる
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	store := newStore(t, ctx)
	before, err := store.HasTagType(ctx, operator.LifecycleTagType())
	require.NoError(t, err)
	r := newRegistration(t)
	require.NoError(t, saveRegistration(t, ctx, store, loadRegistration(t, ctx, store, r), r))

	after, err := store.HasTagType(ctx, operator.LifecycleTagType())

	require.NoError(t, err)
	require.False(t, before)
	require.True(t, after)
}

func TestStore_SaveRejectsUnreadTag(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	r := newRegistration(t)
	versions, events := decideRegistration(t, loadRegistration(t, ctx, store, r), r)

	// オペレーターの登録のタグ（OperatorLifecycleTag）を読んだ版を渡さない
	delete(versions, operator.LifecycleTag(r.operatorID))
	_, err := store.Save(ctx, domain.SaveCondition{Write: versions}, events)

	require.ErrorIs(t, err, domain.ErrUnreadTag)
}

func TestStore_SavesPayloadWithGoFieldNamesWithoutMeta(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	r := newRegistration(t)

	require.NoError(t, saveRegistration(t, ctx, store, loadRegistration(t, ctx, store, r), r))

	payloads := savedPayloads(t, ctx)
	require.Len(t, payloads, 2)
	require.JSONEq(t, fmt.Sprintf(`{"OperatorID":%d,"PublicID":%q}`, r.operatorID, r.publicID), payloads[0])
	require.JSONEq(t, fmt.Sprintf(`{"Email":%q,"OperatorID":%d}`, r.email, r.operatorID), payloads[1])
}

func TestStore_LoadRejectsPayloadWithUnknownMember(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	r := newRegistration(t)
	require.NoError(t, saveRegistration(t, ctx, store, loadRegistration(t, ctx, store, r), r))
	// 項目名を Operator から OperatorID に変えた後に、変える前の名前で保存した payload を読む場面を、payload の側を変えて作る
	exec, err := rdb.GetExecutor(ctx)
	require.NoError(t, err)
	_, updateErr := exec.ExecContext(ctx,
		`UPDATE domain_events SET payload = jsonb_build_object('Email', payload->'Email', 'Operator', payload->'OperatorID') WHERE payload ? 'OperatorID'`)
	require.NoError(t, updateErr)

	_, loadErr := store.Load(ctx, operator.EmailTag(r.email))

	require.ErrorIs(t, loadErr, json.ErrUnknownName)
}

func TestStore_SaveRejectsSameTagVersion(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	first := newRegistration(t)
	second := newRegistration(t)
	second.email = first.email
	// 同じ名簿の版を読んだ 2 つの登録。後から保存するほうが、名簿のタグの同じ版に当たる
	loaded := loadRegistration(t, ctx, store, first)
	require.NoError(t, saveRegistration(t, ctx, store, loaded, first))

	err := saveRegistration(t, ctx, store, loaded, second)

	require.ErrorIs(t, err, domain.ErrConflict)
}

// 読むだけのタグは書かないが、読んだ後にほかが書いて版が進んでいれば、判断の前提が変わったので衝突にする
func TestStore_SaveRejectsWhenReadTagAdvanced(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	read := newRegistration(t)
	readTag := operator.EmailTag(read.email)
	// 読んだ時点では、読むタグにイベントが無かった（版 0）。その後にほかが書いた
	require.NoError(t, saveRegistration(t, ctx, store, loadRegistration(t, ctx, store, read), read))
	r := newRegistration(t)
	versions, events := decideRegistration(t, loadRegistration(t, ctx, store, r), r)

	readVersions := domain.Versions{readTag: 0}
	_, err := store.Save(ctx, domain.SaveCondition{Write: versions, Read: readVersions}, events)

	require.ErrorIs(t, err, domain.ErrConflict)
}

func TestStore_SaveAcceptsWhenReadTagUnchanged(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	read := newRegistration(t)
	readTag := operator.EmailTag(read.email)
	require.NoError(t, saveRegistration(t, ctx, store, loadRegistration(t, ctx, store, read), read))
	r := newRegistration(t)
	versions, events := decideRegistration(t, loadRegistration(t, ctx, store, r), r)

	readVersions := domain.Versions{readTag: 1}
	saved, err := store.Save(ctx, domain.SaveCondition{Write: versions, Read: readVersions}, events)

	require.NoError(t, err)
	require.Len(t, saved, 2)
	// 読むだけのタグの版は進めない
	loaded, err := store.Load(ctx, readTag)
	require.NoError(t, err)
	require.Len(t, loaded, 1)
}

func TestStore_SaveRejectsWritingReadOnlyTag(t *testing.T) {
	ctx := rdbtest.Tx(t)
	store := newStore(t, ctx)
	r := newRegistration(t)
	versions, events := decideRegistration(t, loadRegistration(t, ctx, store, r), r)
	emailTag := operator.EmailTag(r.email)
	// 書くイベントが持つタグを、書く版でなく読む版にだけ入れる
	write := domain.Versions{}
	for tag, version := range versions {
		if tag != emailTag {
			write[tag] = version
		}
	}

	readVersions := domain.Versions{emailTag: versions[emailTag]}
	_, err := store.Save(ctx, domain.SaveCondition{Write: write, Read: readVersions}, events)

	require.ErrorIs(t, err, domain.ErrUnreadTag)
}

type registration struct {
	operatorID operator.ID
	publicID   uuid.UUID
	email      operator.Email
	now        time.Time
}

func TestStore_SaveDeliversEventsToSubscribersOfTheirType(t *testing.T) {
	// コードの一覧に無い購読者を足すので、ほかのテストの照合を崩さないよう複製した DB で確かめる
	db, _ := rdbtest.NewDatabase(t)
	ctx := rdb.WithDB(t.Context(), db)
	exec, err := rdb.GetExecutor(ctx)
	require.NoError(t, err)
	for _, query := range []string{
		`INSERT INTO event_subscribers (id, kind, name) VALUES (1, 'projection', 'registered_only'), (2, 'policy', 'both')`,
		`INSERT INTO event_subscriptions (subscriber_id, event_type_id)
		SELECT 1, id FROM domain_event_types WHERE name = 'OperatorRegisteredEvent'
		UNION ALL SELECT 2, id FROM domain_event_types WHERE name IN ('OperatorRegisteredEvent', 'OperatorEmailRegisteredEvent')`,
	} {
		_, err := exec.ExecContext(ctx, query)
		require.NoError(t, err)
	}
	store := newStore(t, ctx)
	r := newRegistration(t)

	require.NoError(t, saveRegistration(t, ctx, store, loadRegistration(t, ctx, store, r), r))

	rows, err := exec.QueryContext(ctx, `SELECT s.name || ' ' || et.name
		FROM event_subscriber_inbox i
		JOIN event_subscribers s ON s.id = i.subscriber_id
		JOIN domain_events e ON e.id = i.event_id
		JOIN domain_event_types et ON et.id = e.event_type_id
		ORDER BY 1`)
	require.NoError(t, err)
	defer rows.Close()
	var delivered []string
	for rows.Next() {
		var row string
		require.NoError(t, rows.Scan(&row))
		delivered = append(delivered, row)
	}
	require.NoError(t, rows.Err())
	require.Equal(t, []string{
		"both OperatorEmailRegisteredEvent",
		"both OperatorRegisteredEvent",
		"registered_only OperatorRegisteredEvent",
	}, delivered)
}

// 共有の core_test で同時に動くほかのテストとタグが重ならないよう、ID とメールアドレスを毎回変える
func newRegistration(t *testing.T) registration {
	t.Helper()
	operatorID, err := operator.NewID(rand.Int64N(1<<62) + 1)
	require.NoError(t, err)
	email, err := operator.NewEmail(uuid.NewString() + "@example.com")
	require.NoError(t, err)
	// DB の時刻はマイクロ秒までなので、読み戻した時刻と比べられるようにそろえる
	return registration{operatorID: operatorID, publicID: uuid.New(), email: email, now: time.Now().Truncate(time.Microsecond)}
}

func newStore(t *testing.T, ctx context.Context) *eventstore.Store {
	t.Helper()
	registry, err := domaindef.Load(ctx)
	require.NoError(t, err)
	store, err := eventstore.New(registry, operator.Types())
	require.NoError(t, err)
	return store
}

// 登録のコマンドが読むタグで読む
func loadRegistration(t *testing.T, ctx context.Context, store *eventstore.Store, r registration) []domain.RecordedEvent {
	t.Helper()
	command := r.command()
	loaded, err := store.Load(ctx, slices.Concat(command.RevisionTags(), command.ReferenceTags())...)
	require.NoError(t, err)
	return loaded
}

// 共有の core_test で同時に動くほかのテストとタグが重ならないよう、毎回変える
func newAccount(t *testing.T) operator.Account {
	t.Helper()
	issuer, err := operator.NewIssuer("https://issuer.example.com")
	require.NoError(t, err)
	subject, err := operator.NewSubject(uuid.NewString())
	require.NoError(t, err)
	return operator.Account{Issuer: issuer, Subject: subject}
}

// 紐づけのコマンドと同じく、コマンドが読むタグで読んで 1 つのイベントを保存する
func saveAccountLink(t *testing.T, ctx context.Context, store *eventstore.Store, email operator.Email, account operator.Account) error {
	t.Helper()
	command := operator.LinkAccountCommand{Account: account, Email: email}
	readTags := slices.Concat(command.RevisionTags(), command.ReferenceTags())
	loaded, loadErr := store.Load(ctx, readTags...)
	require.NoError(t, loadErr)
	state, evolveErr := command.Evolve(loaded)
	require.NoError(t, evolveErr)
	events, decideErr := command.Decide(state, time.Now())
	require.NoError(t, decideErr)
	_, saveErr := store.Save(ctx, domain.NewSaveCondition(readTags, loaded, events), events)
	return saveErr
}

// 登録のコマンドと同じく、読んだイベントから判断し、保存の条件の書く版とイベントを返す
func decideRegistration(t *testing.T, loaded []domain.RecordedEvent, r registration) (domain.Versions, []domain.Event) {
	t.Helper()
	command := r.command()
	state, evolveErr := command.Evolve(loaded)
	require.NoError(t, evolveErr)
	events, decideErr := command.Decide(state, r.now)
	require.NoError(t, decideErr)
	readTags := slices.Concat(command.RevisionTags(), command.ReferenceTags())
	return domain.NewSaveCondition(readTags, loaded, events).Write, events
}

func (r registration) command() operator.RegisterCommand {
	return operator.RegisterCommand{OperatorID: r.operatorID, PublicID: r.publicID, Email: r.email}
}

func saveRegistration(t *testing.T, ctx context.Context, store *eventstore.Store, loaded []domain.RecordedEvent, r registration) error {
	t.Helper()
	versions, events := decideRegistration(t, loaded, r)
	_, err := store.Save(ctx, domain.SaveCondition{Write: versions}, events)
	return err
}

// rdbtest.Tx の取引の中なので、見えるのはこのテストが保存した行だけ
func savedPayloads(t *testing.T, ctx context.Context) []string {
	t.Helper()
	exec, err := rdb.GetExecutor(ctx)
	require.NoError(t, err)
	rows, err := models.DomainEvents(qm.OrderBy(models.DomainEventColumns.ID)).All(ctx, exec)
	require.NoError(t, err)
	payloads := make([]string, len(rows))
	for i, row := range rows {
		payloads[i] = string(row.Payload)
	}
	return payloads
}

// rdbtest.Tx の取引の中なので、見えるのはこのテストが保存した行だけ
func savedEventIDs(t *testing.T, ctx context.Context) []int64 {
	t.Helper()
	exec, err := rdb.GetExecutor(ctx)
	require.NoError(t, err)
	rows, err := models.DomainEvents(qm.OrderBy(models.DomainEventColumns.ID)).All(ctx, exec)
	require.NoError(t, err)
	ids := make([]int64, len(rows))
	for i, row := range rows {
		ids[i] = row.ID
	}
	return ids
}
