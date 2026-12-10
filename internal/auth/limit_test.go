package auth

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// I5: the hash limiter bounds concurrent argon2 operations.
func TestLimiterBoundsConcurrency(t *testing.T) {
	l := NewLimiter(2)
	var cur, peak, done atomic.Int32
	var wg sync.WaitGroup
	for range 12 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := l.Do(context.Background(), func() {
				n := cur.Add(1)
				for {
					p := peak.Load()
					if n <= p || peak.CompareAndSwap(p, n) {
						break
					}
				}
				time.Sleep(10 * time.Millisecond)
				cur.Add(-1)
				done.Add(1)
			})
			if err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if peak.Load() > 2 || done.Load() != 12 {
		t.Fatalf("peak %d done %d", peak.Load(), done.Load())
	}
}

func TestLimiterHonoursContext(t *testing.T) {
	l := NewLimiter(1)
	release := make(chan struct{})
	started := make(chan struct{})
	go l.Do(context.Background(), func() { close(started); <-release })
	<-started
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	ran := false
	if err := l.Do(ctx, func() { ran = true }); !errors.Is(err, context.DeadlineExceeded) || ran {
		t.Fatalf("err %v ran %v", err, ran)
	}
	close(release)
}

func TestThrottle(t *testing.T) {
	now := time.Unix(1000, 0)
	th := NewThrottle(time.Minute, 5, 3)
	th.now = func() time.Time { return now }

	for range 3 {
		if !th.Allow("1.1.1.1", "ws\x00alice") {
			t.Fatal("blocked too early")
		}
		th.Fail("1.1.1.1", "ws\x00alice")
	}
	if th.Allow("2.2.2.2", "ws\x00alice") {
		t.Fatal("account not throttled after 3 failures")
	}
	if !th.Allow("1.1.1.1", "ws\x00bob") {
		t.Fatal("other account throttled")
	}
	th.Fail("1.1.1.1", "ws\x00bob")
	th.Fail("1.1.1.1", "ws\x00carol")
	if th.Allow("1.1.1.1", "ws\x00dave") {
		t.Fatal("ip not throttled after 5 failures")
	}
	now = now.Add(time.Minute)
	if !th.Allow("1.1.1.1", "ws\x00alice") {
		t.Fatal("window did not expire")
	}
	th.Fail("3.3.3.3", "ws\x00erin")
	th.Fail("3.3.3.3", "ws\x00erin")
	th.Success("ws\x00erin")
	th.Fail("3.3.3.3", "ws\x00erin")
	if !th.Allow("4.4.4.4", "ws\x00erin") {
		t.Fatal("success did not reset the account counter")
	}
}
