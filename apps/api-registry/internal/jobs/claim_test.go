package jobs

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
)

func TestTrackIdempotent_ReplayBusyRetry(t *testing.T) {
	store := NewMemoryStore(10)
	tr := NewTracker(store)
	ctx := context.Background()
	in := CreateInput{Kind: KindRenew, Domain: "a.id", IdempotencyKey: "inv-1"}
	var calls atomic.Int32

	// Percobaan pertama gagal → percobaan kedua boleh jalan lagi.
	_, err := tr.TrackIdempotent(ctx, in, func(ctx context.Context, job *Job) error {
		calls.Add(1)
		return errors.New("timeout")
	})
	if err == nil {
		t.Fatal("mau error dari percobaan pertama")
	}
	replay, err := tr.TrackIdempotent(ctx, in, func(ctx context.Context, job *Job) error {
		calls.Add(1)
		if job.Attempts != 2 {
			t.Errorf("attempts = %d, mau 2", job.Attempts)
		}
		tr.SetResult(ctx, job.ID, map[string]string{"job_id": "epp_x", "status": "active"})
		return nil
	})
	if err != nil || replay != nil {
		t.Fatalf("percobaan kedua: replay=%s err=%v", replay, err)
	}
	// Sudah sukses → tidak dijalankan lagi, hasil lama dikembalikan.
	replay, err = tr.TrackIdempotent(ctx, in, func(ctx context.Context, job *Job) error {
		calls.Add(1)
		return nil
	})
	if err != nil || string(replay) == "" {
		t.Fatalf("replay kosong: %s %v", replay, err)
	}
	if calls.Load() != 2 {
		t.Errorf("fn dijalankan %d kali, mau 2 (replay tidak boleh mengeksekusi)", calls.Load())
	}
}

func TestTrackIdempotent_ConcurrentSameKeyRunsOnce(t *testing.T) {
	tr := NewTracker(NewMemoryStore(10))
	in := CreateInput{Kind: KindRegister, Domain: "b.id", IdempotencyKey: "inv-2"}
	var calls, busy atomic.Int32
	release := make(chan struct{})
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := tr.TrackIdempotent(context.Background(), in, func(ctx context.Context, job *Job) error {
				calls.Add(1)
				<-release
				return nil
			})
			if errors.Is(err, ErrInProgress) {
				busy.Add(1)
			}
		}()
	}
	for busy.Load() < 4 {
		runtime.Gosched() // tunggu empat request lain ditolak selagi yang pertama berjalan
	}
	close(release)
	wg.Wait()
	if calls.Load() != 1 {
		t.Errorf("perintah dijalankan %d kali untuk key yang sama, mau 1", calls.Load())
	}
}
