package memory

import (
	"errors"
	"sync"
	"testing"

	"uspdesk/internal/entity"
)

func TestStreamOrderWrapAndLimit(t *testing.T) {
	s := NewStream[int](3, 8)
	defer func() { _ = s.Close() }()

	for i := 1; i <= 5; i++ {
		if err := s.Push(i); err != nil {
			t.Fatalf("Push(%d): %v", i, err)
		}
	}

	cases := []struct {
		limit int
		want  []int
	}{
		{0, []int{5, 4, 3}},
		{-1, []int{5, 4, 3}},
		{2, []int{5, 4}},
		{10, []int{5, 4, 3}},
	}
	for _, tc := range cases {
		got := s.Snapshot(tc.limit)
		if len(got) != len(tc.want) {
			t.Fatalf("Snapshot(%d) = %v, want %v", tc.limit, got, tc.want)
		}
		for i := range tc.want {
			if got[i] != tc.want[i] {
				t.Fatalf("Snapshot(%d) = %v, want %v", tc.limit, got, tc.want)
			}
		}
	}
}

func TestStreamEmptySnapshotAndZeroCapacity(t *testing.T) {
	s := NewStream[int](0, 0)
	defer func() { _ = s.Close() }()

	got := s.Snapshot(10)
	if got == nil || len(got) != 0 {
		t.Fatalf("empty Snapshot = %#v, want non-nil empty slice", got)
	}

	if err := s.Push(1); err != nil {
		t.Fatalf("Push(1): %v", err)
	}
	if err := s.Push(2); err != nil {
		t.Fatalf("Push(2): %v", err)
	}
	got = s.Snapshot(0)
	if len(got) != 1 || got[0] != 2 {
		t.Fatalf("zero-capacity Snapshot = %v, want [2]", got)
	}
}

func TestStreamReadYourWrite(t *testing.T) {
	s := NewStream[int](2000, 1024)
	defer func() { _ = s.Close() }()

	for i := 1; i <= 500; i++ {
		if err := s.Push(i); err != nil {
			t.Fatalf("Push(%d): %v", i, err)
		}
		got := s.Snapshot(1)
		if len(got) != 1 || got[0] != i {
			t.Fatalf("immediate Snapshot after Push(%d) = %v", i, got)
		}
	}
}

func TestStreamQueueFull(t *testing.T) {
	// Construct a stream without starting its worker so the full queue is
	// deterministic.
	s := &Stream[int]{
		queue:    make(chan int, 1),
		snapshot: make(chan snapReq[int]),
		quit:     make(chan struct{}),
		done:     make(chan struct{}),
		ring:     make([]int, 3),
	}
	if err := s.Push(1); err != nil {
		t.Fatalf("first Push: %v", err)
	}
	if err := s.Push(2); !errors.Is(err, ErrQueueFull) {
		t.Fatalf("second Push err = %v, want ErrQueueFull", err)
	}

	go s.run()
	defer func() { _ = s.Close() }()
	got := s.Snapshot(0)
	if len(got) != 1 || got[0] != 1 {
		t.Fatalf("Snapshot = %v, want [1]", got)
	}
}

func TestStreamCloseDrainsAndRejectsWrites(t *testing.T) {
	s := &Stream[int]{
		queue:    make(chan int, 8),
		snapshot: make(chan snapReq[int]),
		quit:     make(chan struct{}),
		done:     make(chan struct{}),
		ring:     make([]int, 8),
	}
	for i := 1; i <= 3; i++ {
		if err := s.Push(i); err != nil {
			t.Fatalf("Push(%d): %v", i, err)
		}
	}
	go s.run()
	if err := s.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
	if err := s.Close(); err != nil {
		t.Fatalf("second Close: %v", err)
	}
	// The worker has exited, so inspecting its state directly is safe.
	if s.count != 3 {
		t.Fatalf("drained count = %d, want 3", s.count)
	}
	for i, want := range []int{1, 2, 3} {
		if s.ring[i] != want {
			t.Fatalf("ring[%d] = %d, want %d", i, s.ring[i], want)
		}
	}
	if err := s.Push(4); !errors.Is(err, ErrStreamClosed) {
		t.Fatalf("Push after Close err = %v, want ErrStreamClosed", err)
	}
	if got := s.Snapshot(0); got != nil {
		t.Fatalf("Snapshot after Close = %v, want nil", got)
	}
}

func TestStreamConcurrentPushSnapshot(t *testing.T) {
	s := NewStream[int](64, 64)
	defer func() { _ = s.Close() }()

	var wg sync.WaitGroup
	for w := 0; w < 4; w++ {
		wg.Add(1)
		go func(base int) {
			defer wg.Done()
			for i := 0; i < 500; i++ {
				_ = s.Push(base + i)
			}
		}(w * 1000)
	}
	for r := 0; r < 4; r++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 200; i++ {
				got := s.Snapshot(32)
				if len(got) > 32 {
					t.Errorf("Snapshot(32) returned %d entries", len(got))
					return
				}
				for _, v := range got {
					if v < 0 || v >= 4000 {
						t.Errorf("unexpected value %d", v)
						return
					}
				}
			}
		}()
	}
	wg.Wait()
}

func TestHistoryStorePublishesHistoryAndTrace(t *testing.T) {
	s := NewHistoryStore()
	defer func() { _ = s.Close() }()

	if err := s.PublishHistory(entity.HistoryEntry{ID: "h1"}); err != nil {
		t.Fatalf("PublishHistory: %v", err)
	}
	if err := s.PublishTrace(entity.TraceEntry{ID: 7}); err != nil {
		t.Fatalf("PublishTrace: %v", err)
	}
	history := s.ListHistory(0)
	if len(history) != 1 || history[0].ID != "h1" {
		t.Fatalf("ListHistory = %+v", history)
	}
	trace := s.ListTrace(0)
	if len(trace) != 1 || trace[0].ID != 7 {
		t.Fatalf("ListTrace = %+v", trace)
	}
}
