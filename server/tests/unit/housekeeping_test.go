package unit

import (
	"context"
	"errors"
	"testing"
	"time"

	"project.com/conf"
	masterdata "project.com/data/default"
	"project.com/pkg/messaging"
	"project.com/pkg/observability"
	"project.com/services/worker/purge"
	"project.com/services/worker/relay"
)

type stubRelayStore struct {
	rec  relay.Record
	sent bool
	dead bool
}

func (s *stubRelayStore) ClaimAndProcess(ctx context.Context, _ int, fn func(context.Context, relay.Record) (bool, time.Time, bool, string)) (int, error) {
	sent, _, dead, _ := fn(ctx, s.rec)
	s.sent = sent
	s.dead = dead
	return 1, nil
}

type stubRawPub struct{ err error }

func (s *stubRawPub) PublishRawConfirmed(context.Context, messaging.RawMessage) error {
	return s.err
}

type stubPurgeStore struct {
	lockOK  bool
	batches []int64
	calls   int
}

func (s *stubPurgeStore) WithPurgeLock(ctx context.Context, _ string, fn func(context.Context) error) (bool, error) {
	if !s.lockOK {
		return false, nil
	}
	return true, fn(ctx)
}

func (s *stubPurgeStore) PurgeSentBatch(context.Context, time.Time, int) (int64, error) {
	if s.calls >= len(s.batches) {
		return 0, nil
	}
	v := s.batches[s.calls]
	s.calls++
	return v, nil
}

type stubExtraPurgeTask struct {
	name    string
	deleted int64
	err     error
	order   *[]string
}

func (s *stubExtraPurgeTask) Name() string { return s.name }

func (s *stubExtraPurgeTask) Clean(context.Context) (int64, error) {
	if s.order != nil {
		*s.order = append(*s.order, s.name)
	}
	return s.deleted, s.err
}

func TestRelayAndHousekeepingScheduler(t *testing.T) {
	store := &stubRelayStore{rec: relay.Record{ID: 1, MessageID: "m1", Attempts: 1}}
	r := relay.NewRelay(conf.Outbox{MaxAttempts: 2}, store, &stubRawPub{err: errors.New("still down")}, nil, observability.NewMetrics())
	if _, err := r.ProcessBatch(context.Background()); err != nil {
		t.Fatalf("ProcessBatch error: %v", err)
	}
	if !store.dead {
		t.Fatal("expected outbox record to be marked dead at max attempts")
	}

	loc := (conf.Analytics{Timezone: "Asia/Shanghai"}).Location()
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, loc)
	next, err := purge.NextRunTime(now, 1, "03:00")
	if err != nil || next.Weekday() != time.Monday || next.Hour() != 3 {
		t.Fatalf("unexpected next weekly run time: %v err=%v", next, err)
	}
	nextDaily, err := purge.NextDailyRunTime(now, "03:00")
	if err != nil || nextDaily.Day() != 17 || nextDaily.Hour() != 3 {
		t.Fatalf("unexpected next daily run time: %v err=%v", nextDaily, err)
	}

	ps := &stubPurgeStore{lockOK: true, batches: []int64{1000, 250}}
	enabled := true
	sched := purge.NewHousekeepingScheduler(conf.Housekeeping{
		Enabled:   &enabled,
		Daily:     true,
		Time:      "03:00",
		BatchSize: 1000,
	}, loc, ps, nil, observability.NewMetrics())
	var order []string
	sched.AddTask(&stubExtraPurgeTask{name: "source_analytics", deleted: 120, order: &order})
	sched.AddTask(&stubExtraPurgeTask{name: "admin_audit_logs", deleted: 30, order: &order})
	deleted, err := sched.PurgeOnce(context.Background())
	if err != nil || deleted != 1400 || ps.calls != 2 {
		t.Fatalf("unexpected purge result: deleted=%d calls=%d err=%v", deleted, ps.calls, err)
	}
	if len(order) != 2 || order[0] != "source_analytics" || order[1] != "admin_audit_logs" {
		t.Fatalf("expected serial task execution order, got %v", order)
	}

	// 验证单任务指定执行与多任务错误统一 errors.Join 返回
	disabled := false
	errSched := purge.NewHousekeepingScheduler(conf.Housekeeping{
		Enabled: &enabled,
		Tasks: conf.HousekeepingTasks{
			OutboxSent: conf.HousekeepingTaskToggle{Enabled: &disabled},
		},
	}, loc, &stubPurgeStore{lockOK: true}, nil, observability.NewMetrics())
	errSched.AddTask(&stubExtraPurgeTask{name: "task_fail", err: errors.New("boom")})
	errSched.AddTask(&stubExtraPurgeTask{name: "task_ok", deleted: 5})
	gotDeleted, gotErr := errSched.PurgeOnce(context.Background())
	if gotDeleted != 5 || gotErr == nil {
		t.Fatalf("expected partial success deleted=5 with joined error, got deleted=%d err=%v", gotDeleted, gotErr)
	}
	if d, e := errSched.PurgeTask(context.Background(), "task_ok"); e != nil || d != 5 {
		t.Fatalf("expected PurgeTask(task_ok)=5, got %d err=%v", d, e)
	}
}

func TestOutboxCalculateLeaseBounds(t *testing.T) {
	if got := masterdata.CalculateOutboxLease(0); got != 60*time.Second {
		t.Fatalf("expected min lease 60s for limit 0, got %v", got)
	}
	if got := masterdata.CalculateOutboxLease(10); got != 60*time.Second {
		t.Fatalf("expected min lease 60s for limit 10, got %v", got)
	}
	if got := masterdata.CalculateOutboxLease(100); got != 200*time.Second {
		t.Fatalf("expected 200s lease for limit 100, got %v", got)
	}
	if got := masterdata.CalculateOutboxLease(500); got != 5*time.Minute {
		t.Fatalf("expected max lease 5m for limit 500, got %v", got)
	}
}
