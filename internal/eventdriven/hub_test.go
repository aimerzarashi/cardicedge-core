package eventdriven_test

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"
	"go.opentelemetry.io/otel/trace"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventdriven"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/logtest"
)

var errFailed = errors.New("failed on purpose")

func TestHub_ProjectionAppliesEachEventOnceInOrderOfUnit(t *testing.T) {
	logs := logtest.Capture(t)
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	f.start(t, hub)

	first := f.registerOperator(t)
	second := f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0
	}, waitFor, tick)
	// 長い間隔で積み直しても、受け箱の行が無いので 2 回目は当たらない
	time.Sleep(2 * testOptions().FullPollInterval)
	for _, operatorID := range []operator.ID{first, second} {
		require.Equal(t,
			[]string{"OperatorRegisteredEvent", "OperatorAccountLinkedEvent"},
			queryStrings(t, f.ctx, `SELECT event_type FROM applied WHERE unit = $1 ORDER BY seq`, unitOf(operatorID).String()))
	}
	processed := logs.Find("eventdriven: event processed")
	require.Len(t, processed, 4)
	for _, record := range processed {
		require.Equal(t, "success", record.Attrs["result"])
		require.Equal(t, "operators", record.Attrs["subscriber_name"])
	}
}

// 画面の revision をコマンドが Load で読む位置と同じ値にするため、投影はイベントの位置（domain_events.id）を受け取る
func TestHub_ProjectionReceivesPositionOfEachEvent(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	f.start(t, hub)

	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0
	}, waitFor, tick)
	require.Equal(t,
		queryStrings(t, f.ctx, `SELECT id::text FROM domain_events ORDER BY id`),
		queryStrings(t, f.ctx, `SELECT position::text FROM applied ORDER BY position`))
}

func TestHub_ProjectionKeepsLaterEventsOfUnitAfterFailure(t *testing.T) {
	logs := logtest.Capture(t)
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), isRegistered)))
	f.start(t, hub)

	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return len(logs.Find("eventdriven: subscriber failed")) > 0
	}, waitFor, tick)
	// 前のイベントで失敗したので、後のイベントも当てずに受け箱に残す
	require.Empty(t, queryStrings(t, f.ctx, `SELECT event_type FROM applied`))
	require.Equal(t, 2, f.inboxCount(t, 1))
	failed := logs.Find("eventdriven: event processed")
	require.NotEmpty(t, failed)
	require.Equal(t, "failure", failed[0].Attrs["result"])
	require.Equal(t, "OperatorRegisteredEvent", failed[0].Attrs["event_type"])
}

// Loki で保存のログと同じ trace_id 1 つで引けるよう、処理のログには保存したときのトレースを載せる
func TestHub_LogsProcessedEventWithTraceOfSavedEvent(t *testing.T) {
	logs := logtest.Capture(t)
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", registeredOnly(), nil)))
	f.start(t, hub)

	f.registerOperatorIn(t, trace.ContextWithSpanContext(f.ctx, savedSpan()))
	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return len(logs.Find("eventdriven: event processed")) == 2
	}, waitFor, tick)
	traceIDs := []any{}
	for _, record := range logs.Find("eventdriven: event processed") {
		traceIDs = append(traceIDs, record.Attrs["trace_id"])
	}
	// トレースが無いイベントのログには付かない
	require.ElementsMatch(t, []any{savedSpan().TraceID().String(), nil}, traceIDs)
}

func TestHub_ProjectionSpanIsChildOfSavedTrace(t *testing.T) {
	f := newFixture(t)
	options, spans := withSpanRecorder(testOptions())
	hub := f.newHub(t, options)
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", registeredOnly(), nil)))
	f.start(t, hub)

	f.registerOperatorIn(t, trace.ContextWithSpanContext(f.ctx, savedSpan()))

	span := waitSpan(t, spans, "projection operators")
	assert.Equal(t, savedSpan().SpanID(), span.Parent().SpanID())
	assert.Equal(t, savedSpan().TraceID(), span.SpanContext().TraceID())
	assert.Equal(t, trace.SpanKindConsumer, span.SpanKind())
	assert.Equal(t, "projection", spanAttributes(span)["subscriber_kind"])
}

func TestHub_ProjectionSpanRecordsFailure(t *testing.T) {
	f := newFixture(t)
	options, spans := withSpanRecorder(testOptions())
	hub := f.newHub(t, options)
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", registeredOnly(), isRegistered)))
	f.start(t, hub)

	f.registerOperatorIn(t, trace.ContextWithSpanContext(f.ctx, savedSpan()))

	span := waitSpan(t, spans, "projection operators")
	assert.Equal(t, codes.Error, span.Status().Code)
	assert.NotEmpty(t, span.Events())
}

// panic を拾わないとプロセスごと落ちるため、エラーと同じに扱い、受け箱に残った行を後でやり直す
func TestHub_KeepsWorkingAfterProjectionPanics(t *testing.T) {
	logs := logtest.Capture(t)
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	var panicked atomic.Bool
	projection := recordingProjection(1, "operators", operatorSubscriptions(), nil)
	apply := projection.Apply
	projection.Apply = func(ctx context.Context, position int64, event domain.Event) error {
		if panicked.CompareAndSwap(false, true) {
			panic("panicked on purpose")
		}
		return apply(ctx, position, event)
	}
	require.NoError(t, hub.RegisterProjection(projection))
	f.start(t, hub)

	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0
	}, waitFor, tick)
	require.Len(t, queryStrings(t, f.ctx, `SELECT event_type FROM applied`), 2)
	failed := logs.Find("eventdriven: subscriber failed")
	require.NotEmpty(t, failed)
	cause, ok := failed[0].Attrs["error"].(error)
	require.True(t, ok)
	require.ErrorContains(t, cause, "panic: panicked on purpose")
}

// 止まっている間に受け箱に入った行は、起動したときに拾う
func TestHub_ProjectsInboxLeftBeforeStart(t *testing.T) {
	f := newFixture(t)
	options := testOptions()
	options.FullPollInterval = time.Hour
	hub := f.newHub(t, options)
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	require.NoError(t, f.sync(hub))
	operatorID := f.registerOperator(t)

	f.start(t, hub)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0
	}, waitFor, tick)
	require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorAccountLinkedEvent"},
		queryStrings(t, f.ctx, `SELECT event_type FROM applied WHERE unit = $1 ORDER BY seq`, unitOf(operatorID).String()))
}

// 短い間隔の読み込みは、前に読んだ行を積み直さない（失敗し続ける投影が、その間隔ごとに ERROR を出さないため）
func TestHub_ShortPollingDoesNotRequeueRowsAlreadyRead(t *testing.T) {
	logs := logtest.Capture(t)
	f := newFixture(t)
	options := testOptions()
	options.FullPollInterval = time.Hour
	hub := f.newHub(t, options)
	// 紐づけは別の取引で後から入るので、購読すると同じ単位が新しい行で積み直され、失敗が 2 回になりうる
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", registeredOnly(), isRegistered)))
	f.start(t, hub)

	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return len(logs.Find("eventdriven: subscriber failed")) == 1
	}, waitFor, tick)
	time.Sleep(10 * options.PollInterval)
	require.Len(t, logs.Find("eventdriven: subscriber failed"), 1)
}

// 失敗した行が残る単位に新しい行が入ったら、残った行から積み直す（後の行だけを当てて順を崩さないため）
func TestHub_RequeuesUnitFromLeftRowsWhenNewRowArrives(t *testing.T) {
	f := newFixture(t)
	options := testOptions()
	options.FullPollInterval = time.Hour
	hub := f.newHub(t, options)
	var failed atomic.Bool
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", sharedUnitSubscriptions(), func(event domain.Event) bool {
		return isRegistered(event) && failed.CompareAndSwap(false, true)
	})))
	f.start(t, hub)
	first := f.registerOperator(t)
	require.Eventually(t, func() bool {
		return failed.Load()
	}, waitFor, tick)

	second := f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0
	}, waitFor, tick)
	require.Equal(t,
		[]string{
			unitOf(first).String() + " OperatorRegisteredEvent", unitOf(first).String() + " OperatorAccountLinkedEvent",
			unitOf(second).String() + " OperatorRegisteredEvent", unitOf(second).String() + " OperatorAccountLinkedEvent",
		},
		queryStrings(t, f.ctx, `SELECT unit || ' ' || event_type FROM applied ORDER BY seq`))
}

// 長い間隔の読み込みは、新しい行が無くても残った行をすべて積み、失敗した投影をやり直す
func TestHub_FullPollingRetriesFailedProjection(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	var failed atomic.Bool
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), func(event domain.Event) bool {
		return failed.CompareAndSwap(false, true)
	})))
	f.start(t, hub)

	operatorID := f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0
	}, waitFor, tick)
	require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorAccountLinkedEvent"},
		queryStrings(t, f.ctx, `SELECT event_type FROM applied WHERE unit = $1 ORDER BY seq`, unitOf(operatorID).String()))
}

// README の「作り直す手順」（read model の行を消し、購読する種別のイベントを受け箱に入れ直す）で、すべてを当て直せる
func TestHub_RebuildProcedureReappliesAllEvents(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	f.start(t, hub)
	first := f.registerOperator(t)
	second := f.registerOperator(t)
	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0 && len(queryStrings(t, f.ctx, `SELECT event_type FROM applied`)) == 4
	}, waitFor, tick)

	tx, err := f.db.BeginTx(f.ctx, nil)
	require.NoError(t, err)
	_, deleteErr := tx.ExecContext(f.ctx, `DELETE FROM applied`)
	require.NoError(t, deleteErr)
	_, insertErr := tx.ExecContext(f.ctx, `
		INSERT INTO event_subscriber_inbox (subscriber_id, event_id)
		SELECT $1, e.id
		FROM domain_events e
		JOIN event_subscriptions s ON s.subscriber_id = $1 AND s.event_type_id = e.event_type_id
		WHERE NOT EXISTS (SELECT 1 FROM event_subscriber_inbox i WHERE i.subscriber_id = $1 AND i.event_id = e.id)`, 1)
	require.NoError(t, insertErr)
	require.NoError(t, tx.Commit())

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0 && len(queryStrings(t, f.ctx, `SELECT event_type FROM applied`)) == 4
	}, waitFor, tick)
	for _, operatorID := range []operator.ID{first, second} {
		require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorAccountLinkedEvent"},
			queryStrings(t, f.ctx, `SELECT event_type FROM applied WHERE unit = $1 ORDER BY seq`, unitOf(operatorID).String()))
	}
}

func TestHub_RegisterRejectsInvalidDeclaration(t *testing.T) {
	f := newFixture(t)
	noApply := recordingProjection(1, "operators", registeredOnly(), nil)
	noApply.Apply = nil
	tests := []struct {
		name       string
		projection eventdriven.Projection
		want       string
	}{
		{name: "zero_id", projection: recordingProjection(0, "operators", operatorSubscriptions(), nil), want: "id must be at least 1"},
		{name: "blank_name", projection: recordingProjection(1, "", operatorSubscriptions(), nil), want: "name is required"},
		{name: "no_subscriptions", projection: recordingProjection(1, "operators", nil, nil), want: "subscriptions is required"},
		{name: "duplicate_subscription", projection: recordingProjection(1, "operators", append(registeredOnly(), registeredOnly()...), nil), want: "duplicate subscription: OperatorRegisteredEvent"},
		{name: "no_apply", projection: noApply, want: "function is required"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			hub := f.newHub(t, testOptions())

			err := hub.RegisterProjection(tt.projection)

			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestHub_RegisterRejectsDuplicateSubscriber(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))

	err := hub.RegisterProjection(recordingProjection(1, "others", operatorSubscriptions(), nil))

	require.ErrorContains(t, err, "duplicate subscriber")
}

// 動き出した後に足すと、ワーカーが登録を読むのと書き換えが重なるため
func TestHub_RegisterRejectsAfterStart(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	f.start(t, hub)

	err := hub.RegisterProjection(recordingProjection(2, "others", operatorSubscriptions(), nil))

	require.ErrorContains(t, err, "registered after Start")
}

func TestHub_StartRejectsSecondCall(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	f.start(t, hub)

	err := hub.Start(f.ctx)

	require.ErrorContains(t, err, "already started")
}
