package scheduler

import (
	"slices"
	"strconv"
	"testing"
	"time"

	"peekaping/internal/modules/events"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// withRealPhases gives the monitors their own phases, as New does
func (h *harness) withRealPhases() *harness {
	h.s.phase = phaseOf
	return h
}

// dueInHalfAnInterval makes every monitor fall due half an interval from now, so that a monitor
// with a long interval isn't due during the test, whatever time of day it runs
func (h *harness) dueInHalfAnInterval() *harness {
	now := time.Now().UnixMilli()
	h.s.phase = func(_ string, interval time.Duration) time.Duration {
		ms := interval.Milliseconds()
		return time.Duration((now+ms/2)%ms) * time.Millisecond
	}
	return h
}

func TestScheduler_SpreadsMonitorsWithTheSameIntervalOverIt(t *testing.T) {
	t.Parallel()
	const monitors = 200
	h := newHarness(t).withRealPhases()
	for i := range monitors {
		h.db.put(monitorWith("mon-"+strconv.Itoa(i), withInterval(2)))
	}
	h.start()
	// Some monitors are checked for the second time before others are for the first
	eventually(t, 5*time.Second, func() bool {
		h.exec.mu.Lock()
		defer h.exec.mu.Unlock()
		checked := map[string]bool{}
		for _, call := range h.exec.calls {
			checked[call.monitorID] = true
		}
		return len(checked) == monitors
	}, "the checks at the start")
	from := time.Now()
	until := from.Add(4 * time.Second) // a busy machine can sleep longer than this

	time.Sleep(time.Until(until))

	// The checks in the two intervals after the start, by the tenth of the interval they ran in
	tenths := make([]int, 10)
	h.exec.mu.Lock()
	defer h.exec.mu.Unlock()
	total := 0
	for _, call := range h.exec.calls {
		if call.at.After(from) && call.at.Before(until) {
			tenths[call.at.UnixMilli()%2000/200]++
			total++
		}
	}
	require.InDelta(t, 2*monitors, total, monitors/10, "each monitor is checked once an interval")
	assert.Less(t, slices.Max(tenths), total/4, "no tenth of the interval has a crowd of checks: %v", tenths)
	assert.Positive(t, slices.Min(tenths), "every tenth of the interval has checks: %v", tenths)
}

func TestScheduler_KeepsAMonitorsDueTimesOverARestartAndAnEdit(t *testing.T) {
	t.Parallel()
	const interval = 2 * time.Second
	// scheduledAt is how far into its interval the monitor's latest check ran
	scheduledAt := func(h *harness) time.Duration {
		calls := h.exec.callsFor("mon")
		return time.Duration(calls[len(calls)-1].at.UnixMilli()%interval.Milliseconds()) * time.Millisecond
	}
	apart := func(a, b time.Duration) time.Duration {
		d := (a - b).Abs()
		return min(d, interval-d)
	}
	run := func(edit bool) time.Duration {
		h := newHarness(t).withRealPhases()
		h.db.put(monitorWith("mon", withInterval(2)))
		h.start()
		eventually(t, 2*time.Second, func() bool { return h.exec.countFor("mon") >= 1 }, "the check at the start")
		if edit {
			h.publishMonitor(events.MonitorUpdated, "mon")
			eventually(t, 2*time.Second, func() bool { return h.exec.countFor("mon") >= 2 }, "the check after the edit")
		}
		checked := h.exec.countFor("mon")
		eventually(t, 5*time.Second, func() bool { return h.exec.countFor("mon") >= checked+2 }, "two scheduled checks")
		calls := h.exec.callsFor("mon")
		assert.InDelta(t, float64(interval), float64(calls[len(calls)-1].at.Sub(calls[len(calls)-2].at)), float64(lateness), "an interval apart")
		return scheduledAt(h)
	}

	first := run(false)
	time.Sleep(700 * time.Millisecond) // the second start is at another moment of the interval
	assert.Less(t, apart(first, run(false)), lateness, "a restart keeps the monitor's due times")
	assert.Less(t, apart(first, run(true)), lateness, "and so does an edit")
}

func TestScheduler_StartsTheFirstChecksOneAfterTheOther(t *testing.T) {
	t.Parallel()
	const monitors = 100
	h := newHarness(t).dueInHalfAnInterval()
	for i := range monitors {
		h.db.put(monitorWith("mon-"+strconv.Itoa(i), withInterval(day)))
	}
	startedAt := time.Now()

	h.start()

	eventually(t, 5*time.Second, func() bool { return h.exec.count() == monitors }, "every monitor is checked")
	h.exec.mu.Lock()
	defer h.exec.mu.Unlock()
	early := 0
	for _, call := range h.exec.calls {
		if call.at.Sub(startedAt) < 500*time.Millisecond {
			early++
		}
	}
	assert.Less(t, early, 60, "the first checks take about a second to start, so about 50 in the first half")
	assert.Less(t, h.exec.calls[monitors-1].at.Sub(startedAt), 2*time.Second, "and no longer")
}

func TestScheduler_ChecksAMonitorThatIsEditedBeforeItsFirstCheck(t *testing.T) {
	t.Parallel()
	h := newHarness(t).dueInHalfAnInterval()
	for i := range 200 {
		h.db.put(monitorWith("mon-"+strconv.Itoa(1000+i), withInterval(day)))
	}
	h.start()
	const last = "mon-1199"
	require.Zero(t, h.exec.countFor(last), "its first check is 2 seconds away")

	m := h.db.get(last)
	m.Interval = day / 2
	h.db.put(m)
	require.NoError(t, h.s.reconcile(t.Context()))

	eventually(t, time.Second, func() bool { return h.exec.countFor(last) == 1 }, "the new schedule still gives it its first check")
}

func TestScheduler_StartsTheFirstChecksOfMonitorsCreatedTogetherOneAfterTheOther(t *testing.T) {
	t.Parallel()
	const monitors = 100
	h := newHarness(t).dueInHalfAnInterval()
	h.start()
	ids := make([]string, monitors)
	for i := range ids {
		ids[i] = "mon-" + strconv.Itoa(i)
		h.db.put(monitorWith(ids[i], withInterval(day)))
	}
	startedAt := time.Now()

	for _, id := range ids {
		h.s.onCreated(id) // as a probe's source calls it for each monitor of an assignment
	}

	eventually(t, 5*time.Second, func() bool { return h.exec.count() == monitors }, "every monitor is checked")
	h.exec.mu.Lock()
	defer h.exec.mu.Unlock()
	early := 0
	for _, call := range h.exec.calls {
		if call.at.Sub(startedAt) < 500*time.Millisecond {
			early++
		}
	}
	assert.Less(t, early, 60, "the first checks take about a second to start, so about 50 in the first half")
}

func TestScheduler_KeepsTheFirstChecksApartWhenAReconcileComesBeforeTheSignals(t *testing.T) {
	t.Parallel()
	const monitors = 100
	h := newHarness(t).dueInHalfAnInterval()
	h.start()
	ids := make([]string, monitors)
	for i := range ids {
		ids[i] = "mon-" + strconv.Itoa(i)
		h.db.put(monitorWith(ids[i], withInterval(day)))
	}
	require.NoError(t, h.s.reconcile(t.Context()))

	for _, id := range ids {
		h.s.onCreated(id)
	}

	time.Sleep(200 * time.Millisecond)
	assert.Less(t, h.exec.count(), 60, "the signals don't bring the first checks forward")
	eventually(t, 5*time.Second, func() bool { return h.exec.count() == monitors }, "every monitor is checked")
}

func TestScheduler_AMonitorThatFallsDueBeforeItsTurnLeavesItToTheNext(t *testing.T) {
	t.Parallel()
	h := newHarness(t).dueInHalfAnInterval()
	h.start()
	// The first checks of 1,000 monitors take 10 seconds, but these all fall due within one
	for i := range 1000 {
		id := "mon-" + strconv.Itoa(i)
		h.db.put(monitorWith(id, withInterval(1)))
		h.s.onCreated(id)
	}
	h.db.put(monitorWith("late", withInterval(day)))

	h.s.onCreated("late")

	eventually(t, 3*time.Second, func() bool { return h.exec.countFor("late") == 1 }, "it doesn't wait for turns that nobody takes")
}

func TestScheduler_ChecksAMonitorThatFallsDueBeforeItsTurn(t *testing.T) {
	t.Parallel()
	h := newHarness(t).dueInHalfAnInterval()
	for i := range 200 {
		h.db.put(monitorWith("mon-"+strconv.Itoa(1000+i), withInterval(day)))
	}
	const last = "mon-1199"
	due := time.Now().Add(400 * time.Millisecond)
	others := h.s.phase
	h.s.phase = func(id string, interval time.Duration) time.Duration {
		if id == last {
			return time.Duration(due.UnixMilli()%interval.Milliseconds()) * time.Millisecond
		}
		return others(id, interval)
	}

	h.start()

	eventually(t, 1500*time.Millisecond, func() bool { return h.exec.countFor(last) == 1 }, "it is due before its turn, 2 seconds away")
}

func TestScheduler_DoesNotCheckAPushMonitorThatIsEditedBeforeItsFirstCheck(t *testing.T) {
	t.Parallel()
	h := newHarness(t).dueInHalfAnInterval()
	for i := range 50 {
		h.db.put(monitorWith("mon-"+strconv.Itoa(1000+i), withInterval(day)))
	}
	const last = "mon-9999"
	h.db.put(monitorWith(last, withInterval(day), ofType("push")))
	h.start()
	require.Zero(t, h.exec.countFor(last), "its first check is half a second away")

	h.s.onUpdated(last) // as after a reset of its data

	eventually(t, 5*time.Second, func() bool { return h.exec.count() >= 50 }, "the others are checked")
	time.Sleep(200 * time.Millisecond)
	assert.Zero(t, h.exec.countFor(last), "it waits for a push, or for its due time")
}

func TestScheduler_DoesNotScheduleAnIntervalThatOverflows(t *testing.T) {
	t.Parallel()
	for name, interval := range map[string]int{"to zero": 1 << 55, "to a negative": 1 << 34} {
		mon := monitorWith("mon", withInterval(interval))
		assert.False(t, schedulable(&mon), name)
	}
	mon := monitorWith("mon", withInterval(day))
	assert.True(t, schedulable(&mon))
}

func TestNextDue(t *testing.T) {
	t.Parallel()
	at := func(clock string) time.Time {
		parsed, err := time.Parse(time.RFC3339Nano, "2026-12-25T"+clock+"Z")
		require.NoError(t, err)
		return parsed
	}
	tests := map[string]struct {
		after string
		phase time.Duration
		want  string
	}{
		"before the phase, it is due in this interval":    {"10:00:05", 20 * time.Second, "10:00:20"},
		"past the phase, it is due in the next one":       {"10:00:25", 20 * time.Second, "10:01:20"},
		"at its due time, the next one is a full one on":  {"10:00:20", 20 * time.Second, "10:01:20"},
		"with no phase, it is due when the minute begins": {"10:00:25", 0, "10:01:00"},
		"the last millisecond of the interval":            {"10:00:25", 59999 * time.Millisecond, "10:00:59.999"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, at(tt.want), nextDue(at(tt.after), time.Minute, tt.phase))
		})
	}
}

func TestNextDue_WithAPhaseThatIsStillToCome(t *testing.T) {
	t.Parallel()
	const century = 100 * 365 * 24 * time.Hour
	phase := 80 * 365 * 24 * time.Hour // 2049

	assert.Equal(t, time.UnixMilli(phase.Milliseconds()).UTC(), nextDue(time.Now(), century, phase))
}
