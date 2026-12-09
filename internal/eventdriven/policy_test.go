package eventdriven_test

import (
	"log/slog"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.opentelemetry.io/otel/codes"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/sdk/trace/tracetest"
	"go.opentelemetry.io/otel/trace"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventdriven"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/platform/logtest"
)

// 処理している間に Poller が同じ単位を何度積んでも、済んだイベントは渡し直さない
func TestPolicy_HandlesEachEventOfUnitOnceInOrder(t *testing.T) {
	f := newFixture(t)
	options := testOptions()
	options.FullPollInterval = 5 * time.Millisecond
	hub := f.newHub(t, options)
	recorder := newPolicyRecorder()
	recorder.delay = 30 * time.Millisecond
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", operatorSubscriptions())))
	f.start(t, hub)

	operatorID := f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 2) == 0
	}, waitFor, tick)
	time.Sleep(10 * options.FullPollInterval)
	require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorEmailRegisteredEvent"}, recorder.eventTypesOf(operatorID))
}

func TestPolicy_LogsProcessedEventWithResult(t *testing.T) {
	logs := logtest.Capture(t)
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	recorder := newPolicyRecorder()
	recorder.failWhen = func(event domain.Event) bool {
		return !isRegistered(event)
	}
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", operatorSubscriptions())))
	f.start(t, hub)

	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return len(logs.Find("eventdriven: event processed")) >= 2
	}, waitFor, tick)
	processed := logs.Find("eventdriven: event processed")
	assert.Equal(t, eventdriven.KindPolicy, processed[0].Attrs["subscriber_kind"])
	assert.Equal(t, "OperatorRegisteredEvent", processed[0].Attrs["event_type"])
	assert.Equal(t, "success", processed[0].Attrs["result"])
	assert.Equal(t, "OperatorEmailRegisteredEvent", processed[1].Attrs["event_type"])
	assert.Equal(t, "failure", processed[1].Attrs["result"])
	assert.GreaterOrEqual(t, processed[1].Attrs["duration_ms"], int64(0))
	assert.GreaterOrEqual(t, processed[1].Attrs["lag_ms"], int64(0))
}

// ポリシーのコマンドが保存するイベントにも同じ trace_id が入るよう、保存したときのトレースを ctx に載せて渡す
func TestPolicy_CarriesTraceOfSavedEventToHandler(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	recorder := newPolicyRecorder()
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", registeredOnly())))
	f.start(t, hub)

	f.registerOperatorIn(t, trace.ContextWithSpanContext(f.ctx, savedSpan()))

	require.Eventually(t, func() bool {
		return len(recorder.all()) == 1
	}, waitFor, tick)
	require.Equal(t, savedSpan().TraceID(), recorder.all()[0].span.TraceID())
}

func TestPolicy_CarriesNoTraceForEventSavedWithoutTrace(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	recorder := newPolicyRecorder()
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", registeredOnly())))
	f.start(t, hub)

	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return len(recorder.all()) == 1
	}, waitFor, tick)
	require.False(t, recorder.all()[0].span.IsValid())
}

func TestPolicy_LogsFailureWithTraceOfSavedEvent(t *testing.T) {
	logs := logtest.Capture(t)
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	recorder := newPolicyRecorder()
	recorder.failWhen = isRegistered
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", registeredOnly())))
	f.start(t, hub)

	f.registerOperatorIn(t, trace.ContextWithSpanContext(f.ctx, savedSpan()))

	require.Eventually(t, func() bool {
		return len(logs.Find("eventdriven: policy failed")) > 0
	}, waitFor, tick)
	require.Equal(t, savedSpan().TraceID().String(), logs.Find("eventdriven: policy failed")[0].Attrs["trace_id"])
}

// 失敗したイベントで止め、間隔が過ぎるまでやり直さない。過ぎたら、済んだイベントをやり直さずに続きから進む
func TestPolicy_RetriesFailedEventAfterInterval(t *testing.T) {
	const retryInterval = 300 * time.Millisecond
	f := newFixture(t)
	options := testOptions()
	options.RetryInterval = retryInterval
	options.MaxFailures = 10
	options.FullPollInterval = 20 * time.Millisecond
	hub := f.newHub(t, options)
	recorder := newPolicyRecorder()
	recorder.failWhen = func(event domain.Event) bool {
		return !isRegistered(event)
	}
	recorder.failRemaining.Store(1)
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", operatorSubscriptions())))
	f.start(t, hub)

	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 2) == 0 && f.failureCount(t, 2) == 0
	}, waitFor, tick)
	received := recorder.all()
	require.Len(t, received, 3)
	assert.Equal(t, "OperatorRegisteredEvent", received[0].eventType)
	assert.Equal(t, "OperatorEmailRegisteredEvent", received[1].eventType)
	assert.True(t, received[1].failed)
	assert.Equal(t, "OperatorEmailRegisteredEvent", received[2].eventType)
	assert.False(t, received[2].failed)
	assert.GreaterOrEqual(t, received[2].at.Sub(received[1].at), retryInterval)
}

// 失敗したイベントより後の、同じ単位のイベントは処理しない。ほかの単位は進む
func TestPolicy_StopsAtFailedEventOfUnit(t *testing.T) {
	f := newFixture(t)
	options := testOptions()
	options.RetryInterval = time.Hour
	options.MaxFailures = 10
	hub := f.newHub(t, options)
	recorder := newPolicyRecorder()
	var failing atomic.Int64
	recorder.failWhen = func(event domain.Event) bool {
		registered, ok := event.(*operator.OperatorRegisteredEvent)
		return ok && registered.OperatorID.Int64() == failing.Load()
	}
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", operatorSubscriptions())))
	require.NoError(t, f.sync(hub))
	// 失敗させる単位を決めてから動かすため、動かす前に保存する（受け箱には入り、起動時に拾う）
	failed := f.registerOperator(t)
	failing.Store(failed.Int64())
	f.start(t, hub)

	other := f.registerOperator(t)

	// 単位どうしの順は決まっていない（ワーカーが並んで処理する）ので、両方を待つ
	require.Eventually(t, func() bool {
		return len(recorder.eventTypesOf(other)) == 2 && len(recorder.eventTypesOf(failed)) > 0
	}, waitFor, tick)
	time.Sleep(2 * options.FullPollInterval)
	require.Equal(t, []string{"OperatorRegisteredEvent"}, recorder.eventTypesOf(failed))
	require.Equal(t, 2, f.inboxCount(t, 2))
}

// 待てば直る失敗がありうるため、上限に達するまでは WARN で、達したら ERROR にしてやり直さない
func TestPolicy_BecomesDeadLetterAtMaxFailures(t *testing.T) {
	logs := logtest.Capture(t)
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	recorder := newPolicyRecorder()
	recorder.failWhen = isRegistered
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", registeredOnly())))
	f.start(t, hub)

	operatorID := f.registerOperator(t)

	require.Eventually(t, func() bool {
		return len(logs.Find("eventdriven: policy became dead letter")) == 1
	}, waitFor, tick)
	time.Sleep(2 * testOptions().FullPollInterval)
	require.Equal(t, []string{unitOf(operatorID).String() + ": 2"},
		queryStrings(t, f.ctx, `SELECT unit || ': ' || failure_count FROM event_subscriber_failures WHERE subscriber_id = 2`))
	require.Len(t, recorder.all(), testOptions().MaxFailures)
	require.Equal(t, 1, f.inboxCount(t, 2))
	warned := logs.Find("eventdriven: policy failed")
	require.Len(t, warned, 1)
	require.Equal(t, slog.LevelWarn, warned[0].Level)
}

func TestPolicy_ClearsFailureAfterSucceeding(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	recorder := newPolicyRecorder()
	recorder.failWhen = isRegistered
	recorder.failRemaining.Store(1)
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", registeredOnly())))
	f.start(t, hub)

	f.registerOperator(t)

	// 受け箱の行はイベントごとに、失敗の記録は単位を処理し終えてから消すので、両方を待つ
	require.Eventually(t, func() bool {
		return f.inboxCount(t, 2) == 0 && f.failureCount(t, 2) == 0
	}, waitFor, tick)
	require.Len(t, recorder.all(), 2)
}

// 失敗の記録の行を消す（デッドレターを外す）と、続きから進む
func TestPolicy_ResumesWhenFailureRecordIsRemoved(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	recorder := newPolicyRecorder()
	recorder.failWhen = isRegistered
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", operatorSubscriptions())))
	f.start(t, hub)
	operatorID := f.registerOperator(t)
	require.Eventually(t, func() bool {
		return f.failureCount(t, 2) == testOptions().MaxFailures
	}, waitFor, tick)
	recorder.failRemaining.Store(0)

	exec(t, f.ctx, `DELETE FROM event_subscriber_failures WHERE subscriber_id = 2 AND unit = $1`, unitOf(operatorID).String())

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 2) == 0
	}, waitFor, tick)
	require.Equal(t,
		[]string{"OperatorRegisteredEvent", "OperatorRegisteredEvent", "OperatorRegisteredEvent", "OperatorEmailRegisteredEvent"},
		recorder.eventTypesOf(operatorID))
	require.Zero(t, f.failureCount(t, 2))
}

// 投影とポリシーを同じ Hub に登録しても、それぞれ動く
func TestPolicy_RunsAlongsideProjection(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	recorder := newPolicyRecorder()
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", operatorSubscriptions())))
	f.start(t, hub)

	operatorID := f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0 && f.inboxCount(t, 2) == 0
	}, waitFor, tick)
	require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorEmailRegisteredEvent"}, recorder.eventTypesOf(operatorID))
	require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorEmailRegisteredEvent"},
		queryStrings(t, f.ctx, `SELECT event_type FROM applied WHERE unit = $1 ORDER BY seq`, unitOf(operatorID).String()))
}

// 止めた後に別の Hub（再起動した core）が、済んだイベントを渡し直さず、止まっている間のイベントを拾う
func TestPolicy_ResumesAfterRestartWithoutDuplicatesOrGaps(t *testing.T) {
	f := newFixture(t)
	recorder := newPolicyRecorder()
	first := f.newHub(t, testOptions())
	require.NoError(t, first.RegisterPolicy(recorder.policy(2, "recorder", operatorSubscriptions())))
	f.start(t, first)
	before := f.registerOperator(t)
	// 受け箱の行が消えるまで待つ。Handle の後、行を消す前に止めると、もう 1 回動くのが決まり（少なくとも 1 回）で、
	// このテストが確かめる「処理し終えた後に止めて動かし直す」場面ではなくなるため
	require.Eventually(t, func() bool {
		return len(recorder.eventTypesOf(before)) == 2 && f.inboxCount(t, 2) == 0
	}, waitFor, tick)
	first.Stop()

	during := f.registerOperator(t)
	second := f.newHub(t, testOptions())
	require.NoError(t, second.RegisterPolicy(recorder.policy(2, "recorder", operatorSubscriptions())))
	f.start(t, second)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 2) == 0
	}, waitFor, tick)
	time.Sleep(2 * testOptions().FullPollInterval)
	require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorEmailRegisteredEvent"}, recorder.eventTypesOf(before))
	require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorEmailRegisteredEvent"}, recorder.eventTypesOf(during))
}

func TestPolicy_SpanIsChildOfSavedTrace(t *testing.T) {
	f := newFixture(t)
	options, spans := withSpanRecorder(testOptions())
	hub := f.newHub(t, options)
	recorder := newPolicyRecorder()
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", registeredOnly())))
	f.start(t, hub)

	operatorID := f.registerOperatorIn(t, trace.ContextWithSpanContext(f.ctx, savedSpan()))

	span := waitSpan(t, spans, "policy recorder")
	assert.Equal(t, savedSpan().SpanID(), span.Parent().SpanID())
	assert.Equal(t, savedSpan().TraceID(), span.SpanContext().TraceID())
	assert.Equal(t, trace.SpanKindConsumer, span.SpanKind())
	assert.Equal(t, span.SpanContext().SpanID(), recorder.all()[0].span.SpanID())
	attrs := spanAttributes(span)
	assert.Equal(t, "policy", attrs["subscriber_kind"])
	assert.Equal(t, "recorder", attrs["subscriber_name"])
	assert.Equal(t, "OperatorRegisteredEvent", attrs["event_type"])
	assert.Equal(t, unitOf(operatorID).String(), attrs["unit"])
	assert.NotZero(t, attrs["event_id"])
}

func TestPolicy_SpanRecordsFailure(t *testing.T) {
	f := newFixture(t)
	options, spans := withSpanRecorder(testOptions())
	hub := f.newHub(t, options)
	recorder := newPolicyRecorder()
	recorder.failWhen = isRegistered
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", registeredOnly())))
	f.start(t, hub)

	f.registerOperatorIn(t, trace.ContextWithSpanContext(f.ctx, savedSpan()))

	span := waitSpan(t, spans, "policy recorder")
	assert.Equal(t, codes.Error, span.Status().Code)
	assert.NotEmpty(t, span.Events())
}

// 元のトレースが無いイベント（初期データ等）の処理は、スパンにしない（Tempo の一覧が埋まるため）
func TestPolicy_CreatesNoSpanForEventSavedWithoutTrace(t *testing.T) {
	f := newFixture(t)
	options, spans := withSpanRecorder(testOptions())
	hub := f.newHub(t, options)
	recorder := newPolicyRecorder()
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", registeredOnly())))
	f.start(t, hub)

	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 2) == 0
	}, waitFor, tick)
	require.Empty(t, spans.Ended())
}

func TestHub_RegisterPolicyRejectsMissingHandle(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	policy := newPolicyRecorder().policy(2, "recorder", registeredOnly())
	policy.Handle = nil

	err := hub.RegisterPolicy(policy)

	require.ErrorContains(t, err, `policy "recorder": function is required`)
}

func TestNewHub_RejectsInvalidOptions(t *testing.T) {
	f := newFixture(t)
	tests := []struct {
		name   string
		modify func(*eventdriven.Options)
		want   string
	}{
		{name: "zero_worker_count", modify: func(o *eventdriven.Options) { o.WorkerCount = 0 }, want: "WorkerCount must be at least 1"},
		{name: "zero_poll_interval", modify: func(o *eventdriven.Options) { o.PollInterval = 0 }, want: "PollInterval must be positive"},
		{name: "zero_full_poll_interval", modify: func(o *eventdriven.Options) { o.FullPollInterval = 0 }, want: "FullPollInterval must be positive"},
		{name: "zero_retry_interval", modify: func(o *eventdriven.Options) { o.RetryInterval = 0 }, want: "RetryInterval must be positive"},
		{name: "zero_max_failures", modify: func(o *eventdriven.Options) { o.MaxFailures = 0 }, want: "MaxFailures must be at least 1"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			options := testOptions()
			tt.modify(&options)

			_, err := eventdriven.NewHub(f.registry, f.store, options)

			require.ErrorContains(t, err, tt.want)
		})
	}
}

// 名前の span が終わるのを待って返す
func waitSpan(t *testing.T, spans *tracetest.SpanRecorder, name string) sdktrace.ReadOnlySpan {
	t.Helper()
	var found sdktrace.ReadOnlySpan
	require.Eventually(t, func() bool {
		for _, span := range spans.Ended() {
			if span.Name() == name {
				found = span
				return true
			}
		}
		return false
	}, waitFor, tick)
	return found
}

func spanAttributes(span sdktrace.ReadOnlySpan) map[string]any {
	attrs := make(map[string]any)
	for _, kv := range span.Attributes() {
		attrs[string(kv.Key)] = kv.Value.AsInterface()
	}
	return attrs
}
