package reminder

import (
	"context"
	"log"
	"sync"
	"time"

	"todo-calendar/internal/model"
	"todo-calendar/internal/store"
)

const (
	defaultInterval = 30 * time.Second
	purgeInterval   = time.Hour
)

// Scheduler periodically checks the store for due task reminders and invokes onDue.
// It also removes tasks that were finished more than a week ago.
type Scheduler struct {
	store    *store.Store
	onDue    func(model.Task)
	interval time.Duration

	lastPurge time.Time // only touched by the loop goroutine

	mu      sync.Mutex
	running bool
	cancel  context.CancelFunc
	wg      sync.WaitGroup
}

// New creates a reminder scheduler. If interval <= 0, it defaults to 30 seconds.
func New(st *store.Store, onDue func(model.Task), interval time.Duration) *Scheduler {
	if interval <= 0 {
		interval = defaultInterval
	}
	return &Scheduler{
		store:    st,
		onDue:    onDue,
		interval: interval,
	}
}

// Start begins polling for due reminders in a background goroutine.
// Calling Start while already running is a no-op.
func (s *Scheduler) Start(ctx context.Context) {
	s.mu.Lock()
	if s.running {
		s.mu.Unlock()
		return
	}
	runCtx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.running = true
	s.wg.Add(1)
	s.mu.Unlock()

	go s.loop(runCtx)
}

// Stop cancels the scheduler goroutine and waits for it to exit.
func (s *Scheduler) Stop() {
	s.mu.Lock()
	if !s.running {
		s.mu.Unlock()
		return
	}
	cancel := s.cancel
	s.cancel = nil
	s.running = false
	s.mu.Unlock()

	cancel()
	s.wg.Wait()
}

func (s *Scheduler) loop(ctx context.Context) {
	defer s.wg.Done()

	s.checkOnce()

	ticker := time.NewTicker(s.interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			s.checkOnce()
		}
	}
}

func (s *Scheduler) checkOnce() {
	if s.store == nil {
		return
	}
	now := time.Now()
	if now.Sub(s.lastPurge) >= purgeInterval {
		s.lastPurge = now
		if _, err := s.store.PurgeFinished(now); err != nil {
			log.Printf("purge finished tasks: %v", err)
		}
	}
	due, err := s.store.ListDueReminders(now)
	if err != nil {
		return
	}
	for _, task := range due {
		if s.onDue != nil {
			s.onDue(task)
		}
		_ = s.store.MarkReminderSent(task.ID)
	}
}
