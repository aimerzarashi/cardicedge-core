package eventdriven_test

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHub_SyncBackfillsInboxOnlyForProjection(t *testing.T) {
	f := newFixture(t)
	f.registerOperator(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	require.NoError(t, hub.RegisterPolicy(newPolicyRecorder().policy(2, "from_now_on", registeredOnly())))

	require.NoError(t, f.sync(hub))

	require.Equal(t, 2, f.inboxCount(t, 1))
	require.Equal(t, 0, f.inboxCount(t, 2))
	require.Equal(t,
		[]string{"1: projection/operators", "2: policy/from_now_on"},
		queryStrings(t, f.ctx, `SELECT id || ': ' || kind || '/' || name FROM event_subscribers ORDER BY id`))
}

func TestHub_SyncRemovesInboxOfDroppedSubscription(t *testing.T) {
	f := newFixture(t)
	f.registerOperator(t)
	before := f.newHub(t, testOptions())
	require.NoError(t, before.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	require.NoError(t, f.sync(before))
	after := f.newHub(t, testOptions())
	require.NoError(t, after.RegisterProjection(recordingProjection(1, "operators", registeredOnly(), nil)))

	require.NoError(t, f.sync(after))

	require.Equal(t, []string{"OperatorRegisteredEvent"}, queryStrings(t, f.ctx, `SELECT et.name
		FROM event_subscriber_inbox i JOIN domain_events e ON e.id = i.event_id JOIN domain_event_types et ON et.id = e.event_type_id`))
	require.Equal(t, []string{"OperatorRegisteredEvent"}, queryStrings(t, f.ctx, `SELECT et.name
		FROM event_subscriptions s JOIN domain_event_types et ON et.id = s.event_type_id`))
}

// 失敗の記録は種別を持たないので、購読をやめたら数え直す（やめた種別で上限に達した単位が、残った種別でも止まったままにならないため）
func TestHub_SyncRemovesFailuresOfSubscriberWithDroppedSubscription(t *testing.T) {
	f := newFixture(t)
	before := f.newHub(t, testOptions())
	require.NoError(t, before.RegisterPolicy(newPolicyRecorder().policy(2, "recorder", operatorSubscriptions())))
	require.NoError(t, f.sync(before))
	exec(t, f.ctx, `INSERT INTO event_subscriber_failures (subscriber_id, unit, failure_count, last_failed_at) VALUES (2, 'unit', 3, now())`)
	after := f.newHub(t, testOptions())
	require.NoError(t, after.RegisterPolicy(newPolicyRecorder().policy(2, "recorder", registeredOnly())))

	require.NoError(t, f.sync(after))

	require.Zero(t, f.failureCount(t, 2))
}

// DB の行は消さない（受け箱・失敗の記録も消えるため）。コードと食い違えば起動を止める
func TestHub_SyncRejectsSubscriberDifferentFromCode(t *testing.T) {
	tests := []struct {
		name string
		row  string
		want string
	}{
		{name: "removed_from_code", row: `INSERT INTO event_subscribers (id, kind, name) VALUES (99, 'projection', 'removed')`,
			want: "event_subscribers has a subscriber not registered in code: 99: projection/removed"},
		{name: "renamed_in_code", row: `INSERT INTO event_subscribers (id, kind, name) VALUES (1, 'projection', 'renamed')`,
			want: "subscriber is not in event_subscribers: 1: projection/operators"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newFixture(t)
			exec(t, f.ctx, tt.row)
			hub := f.newHub(t, testOptions())
			require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))

			err := f.sync(hub)

			require.ErrorContains(t, err, tt.want)
		})
	}
}

func TestHub_SyncRejectsAfterStart(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
	f.start(t, hub)

	err := f.sync(hub)

	require.ErrorContains(t, err, "Sync is called after Start")
}
