package game_test

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"gitlab.com/aimerzarashi/diecardomain/core/tests/testhelper"
)

// イベントの購読の仕組みを入れ替える前後で性能を比べるための計測（core#198）。ふだんの make test では動かさず、
// CORE_BENCH_MATCHES に対戦の数を入れたときだけ動く。-race を付けると数字が大きくぶれるので、付けずに動かす:
//
//	docker compose exec -e CORE_BENCH_MATCHES=20 core go test ./tests/integration/game -run TestBench -count=1 -v
//
// CORE_BENCH_ROUNDS でラウンドの上限（既定 3）を、CORE_TEST_POLL_INTERVAL_MS で新しいイベントを拾う間隔（既定はテストの 50 ミリ秒。
// 本番と同じにするなら 500）を変えられる。
// 結果はテストのログに出す（テストとしては、対戦がすべて終わることだけを確かめる）
func TestBench_NPCMatchesRunToTheEnd(t *testing.T) {
	matches, _ := strconv.Atoi(os.Getenv("CORE_BENCH_MATCHES"))
	if matches <= 0 {
		t.Skip("CORE_BENCH_MATCHES is not set")
	}
	rounds := 3
	if v, err := strconv.Atoi(os.Getenv("CORE_BENCH_ROUNDS")); err == nil && v > 0 {
		rounds = v
	}

	// 準備（プレイヤーの登録・スターターの配布）の分を数えないよう、先に全員を用意してから記録を始める
	players := make([]roomPlayer, matches)
	var prepare sync.WaitGroup
	for i := range players {
		prepare.Go(func() { players[i] = newRoomPlayer(t) })
	}
	prepare.Wait()

	recorder := &processedRecorder{Handler: slog.Default().Handler()}
	previous := slog.Default()
	slog.SetDefault(slog.New(recorder))
	t.Cleanup(func() { slog.SetDefault(previous) })

	sampleCtx, stopSampling := context.WithCancel(t.Context())
	pendingMax := make(chan int, 1)
	go func() { pendingMax <- samplePendingMax(sampleCtx) }()

	results := make([]benchResult, matches)
	started := time.Now()
	var run sync.WaitGroup
	for i := range matches {
		run.Go(func() {
			p := players[i]
			begin := time.Now()
			matchID, roomID := startMatchWithSeats(t, p, false, 2, func(rules map[string]any) { rules["roundLimit"] = rounds })
			linked := time.Now()
			waitMatch(t, p.token, matchID, func(m map[string]any) bool { return m["phase"] == "ENDED" })
			ended := time.Now()
			testhelper.Eventually(t, func(c *assert.CollectT) {
				result, err := client.TryData(t.Context(), p.token, roomMatchQuery, map[string]any{"id": roomID}, "room")
				if assert.NoError(c, err) {
					assert.Equal(c, "DECIDING_NEXT", result["status"])
				}
			})
			results[i] = benchResult{start: linked.Sub(begin), play: ended.Sub(linked), finish: time.Since(ended)}
		})
	}
	run.Wait()
	total := time.Since(started)
	stopSampling()

	t.Logf("対戦 %d 本（%d ラウンド、NPC 2 人）を同時に流し切った時間: %v", matches, rounds, total.Round(time.Millisecond))
	t.Logf("pending の行数の最大: %d", <-pendingMax)
	t.Logf("1 本ごと（中央値 / 99%% / 最大）")
	logDurations(t, "  部屋の準備〜対戦が結び付く", results, func(r benchResult) time.Duration { return r.start })
	logDurations(t, "  対戦が結び付く〜ENDED", results, func(r benchResult) time.Duration { return r.play })
	logDurations(t, "  ENDED〜部屋が DECIDING_NEXT", results, func(r benchResult) time.Duration { return r.finish })
	t.Logf("処理したイベント（ms。中央値 / 99%% / 最大、件数）")
	for _, kind := range []string{"projection", "policy"} {
		lag, duration := recorder.values(kind)
		require.NotEmpty(t, lag)
		t.Logf("  %-10s lag_ms %s / duration_ms %s（%d 件）", kind, stats(lag), stats(duration), len(lag))
	}
}

type benchResult struct {
	start, play, finish time.Duration
}

// 走っている間の pending の行数を 100ms ごとに見て、最大を返す
func samplePendingMax(ctx context.Context) int {
	maxRows := 0
	ticker := time.NewTicker(100 * time.Millisecond)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return maxRows
		case <-ticker.C:
			var rows int
			if err := gameDB.QueryRowContext(ctx, "SELECT count(*) FROM event_subscriber_pending").Scan(&rows); err == nil {
				maxRows = max(maxRows, rows)
			}
		}
	}
}

func logDurations(t *testing.T, label string, results []benchResult, pick func(benchResult) time.Duration) {
	t.Helper()
	values := make([]int64, len(results))
	for i, r := range results {
		values[i] = pick(r).Milliseconds()
	}
	t.Logf("%s: %s ms", label, stats(values))
}

func stats(values []int64) string {
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	at := func(p float64) int64 { return sorted[min(len(sorted)-1, int(float64(len(sorted))*p))] }
	return fmt.Sprintf("%d / %d / %d", at(0.5), at(0.99), sorted[len(sorted)-1])
}

// Hub が出す「eventdriven: event processed」の lag_ms・duration_ms を種類ごとに貯める。
// 件数が多く標準エラーが埋まるため、このログだけは下に流さない
type processedRecorder struct {
	slog.Handler
	mu       sync.Mutex
	lag      map[string][]int64
	duration map[string][]int64
}

func (h *processedRecorder) Handle(ctx context.Context, r slog.Record) error {
	if r.Message != "eventdriven: event processed" {
		return h.Handler.Handle(ctx, r)
	}
	var kind string
	var lag, duration int64
	r.Attrs(func(a slog.Attr) bool {
		switch a.Key {
		case "subscriber_kind":
			kind = a.Value.String()
		case "lag_ms":
			lag = a.Value.Int64()
		case "duration_ms":
			duration = a.Value.Int64()
		}
		return true
	})
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.lag == nil {
		h.lag, h.duration = map[string][]int64{}, map[string][]int64{}
	}
	h.lag[kind] = append(h.lag[kind], lag)
	h.duration[kind] = append(h.duration[kind], duration)
	return nil
}

func (h *processedRecorder) values(kind string) (lag, duration []int64) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.lag[kind]), slices.Clone(h.duration[kind])
}
