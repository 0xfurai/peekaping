package stats

import (
	"context"
	"sync"
	"time"

	"go.uber.org/zap"
)

// flushInterval is how long a counted heartbeat waits at most before it is saved. A process that is
// killed loses the counts of that long; the heartbeats themselves are saved at once.
const flushInterval = 10 * time.Second

// flushTimeout bounds one save
const flushTimeout = 30 * time.Second

// statKey is the bucket a stat counts for
type statKey struct {
	period    StatPeriod
	monitorID string
	probeID   string
	timestamp int64
}

// pendingStats collects the counts of heartbeats and saves them together. Saved one by one, each
// heartbeat rewrote several pages of the database, and checks of other monitors rewrote the same
// pages a moment later.
type pendingStats struct {
	repo     Repository
	interval time.Duration
	logger   *zap.SugaredLogger

	// flushing is held through a save, so that a reader waits for the counts being saved. Take it
	// before mu, and never in a transaction: on SQLite's one connection the save waits for that
	// transaction to end.
	flushing sync.Mutex

	mu    sync.Mutex
	stats map[statKey]*Stat
	// scheduled is whether a save is due by itself
	scheduled bool
}

func newPendingStats(repo Repository, interval time.Duration, logger *zap.SugaredLogger) *pendingStats {
	return &pendingStats{repo: repo, interval: interval, logger: logger, stats: make(map[statKey]*Stat)}
}

// add counts the stat, which is saved within the interval
func (p *pendingStats) add(period StatPeriod, stat Stat) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.merge(statKey{period, stat.MonitorID, stat.ProbeID, stat.Timestamp.Unix()}, &stat)
	p.schedule()
}

// merge adds the stat to the one waiting for the same bucket. The caller holds mu.
func (p *pendingStats) merge(key statKey, stat *Stat) {
	waiting, ok := p.stats[key]
	if !ok {
		p.stats[key] = stat
		return
	}
	waiting.Up += stat.Up
	waiting.Down += stat.Down
	waiting.Maintenance += stat.Maintenance
	if stat.PingCount == 0 {
		return
	}
	if waiting.PingCount == 0 {
		waiting.PingMin, waiting.PingMax = stat.PingMin, stat.PingMax
	}
	total := waiting.Ping*float64(waiting.PingCount) + stat.Ping*float64(stat.PingCount)
	waiting.PingCount += stat.PingCount
	waiting.Ping = total / float64(waiting.PingCount)
	waiting.PingMin = min(waiting.PingMin, stat.PingMin)
	waiting.PingMax = max(waiting.PingMax, stat.PingMax)
}

// schedule has the waiting stats saved after the interval, unless that is due already. The caller
// holds mu.
func (p *pendingStats) schedule() {
	if p.scheduled {
		return
	}
	p.scheduled = true
	time.AfterFunc(p.interval, func() {
		p.mu.Lock()
		p.scheduled = false
		p.mu.Unlock()
		// flush logs a failure, and has the stats saved later
		_ = p.flush(context.Background())
	})
}

// flush saves the waiting stats. Those it can't save go on waiting.
func (p *pendingStats) flush(ctx context.Context) error {
	p.flushing.Lock()
	defer p.flushing.Unlock()
	return p.save(ctx)
}

// flushMonitor saves the waiting stats if any is the monitor's, for a caller about to read them. A
// failure is logged: the reader gets what was saved before.
func (p *pendingStats) flushMonitor(ctx context.Context, monitorID string) {
	p.flushing.Lock()
	defer p.flushing.Unlock()
	if p.has(monitorID) {
		// A reader that goes away doesn't stop the save, which is every monitor's
		_ = p.save(context.WithoutCancel(ctx))
	}
}

func (p *pendingStats) has(monitorID string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key := range p.stats {
		if key.monitorID == monitorID {
			return true
		}
	}
	return false
}

// save saves the waiting stats. The caller holds flushing.
func (p *pendingStats) save(ctx context.Context) error {
	p.mu.Lock()
	taken := p.stats
	p.stats = make(map[statKey]*Stat)
	p.mu.Unlock()
	if len(taken) == 0 {
		return nil
	}

	byPeriod := make(map[StatPeriod][]*Stat)
	for key, stat := range taken {
		byPeriod[key.period] = append(byPeriod[key.period], stat)
	}
	ctx, cancel := context.WithTimeout(ctx, flushTimeout)
	defer cancel()
	err := p.repo.AddToStats(ctx, byPeriod)
	if err == nil {
		return nil
	}

	p.logger.Errorw("Failed to save the stats of the latest checks, trying again later", "stats", len(taken), "error", err)
	p.mu.Lock()
	defer p.mu.Unlock()
	for key, stat := range taken {
		p.merge(key, stat)
	}
	p.schedule()
	return err
}

// drop forgets the monitor's waiting stats
func (p *pendingStats) drop(monitorID string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	for key := range p.stats {
		if key.monitorID == monitorID {
			delete(p.stats, key)
		}
	}
}
