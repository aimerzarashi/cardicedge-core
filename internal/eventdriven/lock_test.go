package eventdriven_test

import (
	"database/sql"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/internal/domain/operator"
	"gitlab.com/aimerzarashi/diecardomain/core/internal/eventdriven"
)

// pg_locks は 64 ビットのアドバイザリーロックの番号を、上位・下位の 32 ビットに分けて見せる
func (f fixture) advisoryLockCount(t *testing.T, lockID int64) int {
	t.Helper()
	var count int
	require.NoError(t, f.db.QueryRowContext(f.ctx,
		`SELECT count(*) FROM pg_locks WHERE locktype = 'advisory' AND classid = $1 AND objid = $2 AND objsubid = 1`,
		lockID>>32, lockID&0xffffffff).Scan(&count))
	return count
}

// core を 2 台動かした形。2 台が同じ受け箱の行を読んでも、どのイベントもちょうど 1 回、単位の中の順に処理される
func TestHub_HandlesEachEventOnceAcrossHubs(t *testing.T) {
	f := newFixture(t)
	options := testOptions()
	options.FullPollInterval = 20 * time.Millisecond
	recorder := newPolicyRecorder()
	for range 2 {
		hub := f.newHub(t, options)
		require.NoError(t, hub.RegisterProjection(recordingProjection(1, "operators", operatorSubscriptions(), nil)))
		require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", operatorSubscriptions())))
		f.start(t, hub)
	}

	operatorIDs := make([]operator.ID, 0, 10)
	for range 10 {
		operatorIDs = append(operatorIDs, f.registerOperator(t))
	}

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 1) == 0 && f.inboxCount(t, 2) == 0
	}, waitFor, tick)
	time.Sleep(5 * options.FullPollInterval)
	for _, operatorID := range operatorIDs {
		require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorEmailRegisteredEvent"}, recorder.eventTypesOf(operatorID))
		require.Equal(t, []string{"OperatorRegisteredEvent", "OperatorEmailRegisteredEvent"},
			queryStrings(t, f.ctx, `SELECT event_type FROM applied WHERE unit = $1 ORDER BY seq`, unitOf(operatorID).String()))
	}
}

// 処理を終えたら単位のロックを外す（残すと、その単位を誰も処理できなくなる）
func TestHub_ReleasesUnitLockAfterProcessing(t *testing.T) {
	f := newFixture(t)
	hub := f.newHub(t, testOptions())
	require.NoError(t, hub.RegisterPolicy(newPolicyRecorder().policy(2, "recorder", sharedUnitSubscriptions())))
	f.start(t, hub)

	f.registerOperator(t)

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 2) == 0
	}, waitFor, tick)
	require.Eventually(t, func() bool {
		return f.advisoryLockCount(t, eventdriven.UnitLockID(2, sharedUnit)) == 0
	}, waitFor, tick)
}

// ほかの台が処理中（ロックを持っている）の単位は飛ばし、その台が落ちて（接続が切れて）ロックが外れたら続きを処理する
func TestHub_ProcessesUnitAfterHolderConnectionIsLost(t *testing.T) {
	f := newFixture(t)
	holder, err := sql.Open("postgres", f.dsn)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = holder.Close()
	})
	conn, err := holder.Conn(f.ctx)
	require.NoError(t, err)
	var acquired bool
	require.NoError(t, conn.QueryRowContext(f.ctx, `SELECT pg_try_advisory_lock($1)`, eventdriven.UnitLockID(2, sharedUnit)).Scan(&acquired))
	require.True(t, acquired)
	hub := f.newHub(t, testOptions())
	recorder := newPolicyRecorder()
	require.NoError(t, hub.RegisterPolicy(recorder.policy(2, "recorder", sharedUnitSubscriptions())))
	f.start(t, hub)
	f.registerOperator(t)
	// 短い間隔と長い間隔の読み込みを何回か通す間、ロックを持たれた単位を飛ばし続ける
	time.Sleep(5 * testOptions().FullPollInterval)
	require.Empty(t, recorder.all())
	lost := time.Now()

	require.NoError(t, conn.Close())
	require.NoError(t, holder.Close())

	require.Eventually(t, func() bool {
		return f.inboxCount(t, 2) == 0
	}, waitFor, tick)
	received := recorder.all()
	require.Len(t, received, 2)
	require.True(t, received[0].at.After(lost))
}
