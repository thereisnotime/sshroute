package ssh

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestSupervise(t *testing.T) {
	t.Run("reconnects on 255 until a clean exit", func(t *testing.T) {
		codes := []int{SSHConnectFailure, SSHConnectFailure, 0}
		calls := 0
		attempt := func() (int, error) {
			c := codes[calls]
			calls++
			return c, nil
		}
		code, err := Supervise(attempt, ReconnectConfig{Delay: time.Millisecond}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if code != 0 {
			t.Errorf("code = %d, want 0", code)
		}
		if calls != 3 {
			t.Errorf("attempts = %d, want 3", calls)
		}
	})

	t.Run("stops immediately on a non-255 exit", func(t *testing.T) {
		calls := 0
		attempt := func() (int, error) {
			calls++
			return 42, nil
		}
		code, err := Supervise(attempt, ReconnectConfig{Delay: time.Millisecond}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if code != 42 {
			t.Errorf("code = %d, want 42", code)
		}
		if calls != 1 {
			t.Errorf("attempts = %d, want 1", calls)
		}
	})

	t.Run("honours MaxTries", func(t *testing.T) {
		calls := 0
		attempt := func() (int, error) {
			calls++
			return SSHConnectFailure, nil
		}
		code, err := Supervise(attempt, ReconnectConfig{Delay: time.Millisecond, MaxTries: 3}, nil)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if code != SSHConnectFailure {
			t.Errorf("code = %d, want %d", code, SSHConnectFailure)
		}
		if calls != 3 {
			t.Errorf("attempts = %d, want 3", calls)
		}
	})

	t.Run("stop channel breaks the loop", func(t *testing.T) {
		stop := make(chan struct{})
		close(stop)
		calls := 0
		attempt := func() (int, error) {
			calls++
			return SSHConnectFailure, nil
		}
		// Delay is long enough that the timer would never fire on its own; the closed
		// stop channel must be what ends the loop after the first drop.
		code, err := Supervise(attempt, ReconnectConfig{Delay: time.Hour}, stop)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if code != SSHConnectFailure {
			t.Errorf("code = %d, want %d", code, SSHConnectFailure)
		}
		if calls != 1 {
			t.Errorf("attempts = %d, want 1", calls)
		}
	})

	t.Run("propagates attempt error", func(t *testing.T) {
		wantErr := errors.New("boom")
		attempt := func() (int, error) {
			return -1, wantErr
		}
		_, err := Supervise(attempt, ReconnectConfig{Delay: time.Millisecond}, nil)
		if !errors.Is(err, wantErr) {
			t.Errorf("err = %v, want %v", err, wantErr)
		}
	})
}

func TestRunContext(t *testing.T) {
	t.Run("exit 0 on success", func(t *testing.T) {
		code, err := RunContext(context.Background(), []string{"/bin/true"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if code != 0 {
			t.Errorf("code = %d, want 0", code)
		}
	})

	t.Run("non-zero exit code returned", func(t *testing.T) {
		code, err := RunContext(context.Background(), []string{"/bin/false"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if code == 0 {
			t.Error("expected non-zero exit code from /bin/false")
		}
	})

	t.Run("cancelled context kills the child", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		start := time.Now()
		code, err := RunContext(ctx, []string{"/bin/sleep", "5"})
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if elapsed := time.Since(start); elapsed > 3*time.Second {
			t.Errorf("child not cancelled promptly, took %s", elapsed)
		}
		if code == 0 {
			t.Error("expected non-zero exit code after cancellation")
		}
	})

	t.Run("nonexistent binary returns an error", func(t *testing.T) {
		if _, err := RunContext(context.Background(), []string{"/nonexistent/definitely-not-here"}); err == nil {
			t.Error("expected an error for a missing binary")
		}
	})
}

func TestReconnectBackoff(t *testing.T) {
	cfg := ReconnectConfig{Delay: 2 * time.Second, MaxDelay: 10 * time.Second, ResetAfter: time.Minute}
	quick := time.Second
	steps := []struct {
		prev, ran, want time.Duration
	}{
		{0, quick, 2 * time.Second},                // first reconnect after a drop waits Delay
		{2 * time.Second, quick, 4 * time.Second},  // failed again: double
		{4 * time.Second, quick, 8 * time.Second},  // and again
		{8 * time.Second, quick, 10 * time.Second}, // capped at MaxDelay
		{10 * time.Second, quick, 10 * time.Second},
		{10 * time.Second, 5 * time.Minute, 2 * time.Second}, // a session that held resets it
	}
	for i, s := range steps {
		if got := cfg.nextDelay(s.prev, s.ran); got != s.want {
			t.Errorf("step %d: nextDelay(%v, %v) = %v, want %v", i, s.prev, s.ran, got, s.want)
		}
	}

	fixed := ReconnectConfig{Delay: 2 * time.Second}
	if got := fixed.nextDelay(2*time.Second, quick); got != 2*time.Second {
		t.Errorf("without MaxDelay the wait should stay at Delay, got %v", got)
	}
}

func TestSuperviseBacksOff(t *testing.T) {
	// A fake clock: every attempt "takes" one second, so none reaches ResetAfter.
	clock := time.Unix(0, 0)
	cfg := ReconnectConfig{
		Delay:      time.Millisecond,
		MaxDelay:   8 * time.Millisecond,
		ResetAfter: time.Minute,
		MaxTries:   6,
		now:        func() time.Time { return clock },
	}
	var gaps []time.Duration
	last := time.Time{}
	attempt := func() (int, error) {
		n := time.Now()
		if !last.IsZero() {
			gaps = append(gaps, n.Sub(last))
		}
		last = n
		clock = clock.Add(time.Second)
		return SSHConnectFailure, nil
	}
	if _, err := Supervise(attempt, cfg, nil); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(gaps) != 5 {
		t.Fatalf("gaps = %d, want 5", len(gaps))
	}
	// waits should be 1, 2, 4, 8, 8 ms: the last ones must be clearly longer than the first
	if gaps[4] < 6*time.Millisecond {
		t.Errorf("backoff did not grow: gaps %v", gaps)
	}
}

func TestSuperviseKeepGoing(t *testing.T) {
	calls, asked := 0, 0
	attempt := func() (int, error) {
		calls++
		return SSHConnectFailure, nil
	}
	cfg := ReconnectConfig{Delay: time.Millisecond, KeepGoing: func() bool {
		asked++
		return asked < 2 // allow one reconnect, then the terminal is "gone"
	}}
	code, err := Supervise(attempt, cfg, nil)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if code != SSHConnectFailure {
		t.Errorf("code = %d, want %d", code, SSHConnectFailure)
	}
	if calls != 2 {
		t.Errorf("attempts = %d, want 2 (stop once KeepGoing says no)", calls)
	}
}
