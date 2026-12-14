package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
)

// Tracker — high-level helper untuk handler. Wrap 1 operasi jadi:
//  1. Create job (audit request)
//  2. Run provider call
//  3. Update job dengan hasil (success + upstream_job_id) atau error
//  4. Return original result ke handler
//
// Pola pemakaian:
//
//	var resp *provider.RegisterResponse
//	err := tracker.Track(ctx, jobs.CreateInput{
//	    Kind: jobs.KindRegister,
//	    Domain: req.Domain,
//	    ExternalUserID: req.ExternalUserID,
//	    IdempotencyKey: req.IdempotencyKey,
//	    RequestBody: mustJSON(req),
//	}, func(ctx context.Context, job *Job) error {
//	    r, err := provider.RegisterDomain(ctx, req)
//	    if err != nil { return err }
//	    resp = r
//	    tracker.SetUpstreamJobID(ctx, job.ID, r.JobID)
//	    return nil
//	})
//
// Kalau nil store, Track jadi no-op wrapper (backward-compat + testable).
type Tracker struct {
	store Store
}

func NewTracker(s Store) *Tracker {
	return &Tracker{store: s}
}

// Track — execute fn dan tulis hasil ke store. Idempotent via IdempotencyKey.
//
// Track TIDAK mencegah eksekusi ulang untuk key yang sama — hanya audit.
// Untuk perintah yang tidak boleh dobel pakai TrackIdempotent.
//
// Behavior fail-open: kalau tracker error (store down), tetap eksekusi fn +
// log warn. Jangan block operasi domain karena audit gagal.
func (t *Tracker) Track(
	ctx context.Context,
	in CreateInput,
	fn func(ctx context.Context, job *Job) error,
) error {
	if t == nil || t.store == nil {
		return fn(ctx, nil)
	}
	job, err := t.store.Create(ctx, in)
	if err != nil {
		slog.Warn("jobs: create failed, proceeding without tracking", "err", err)
		return fn(ctx, nil)
	}

	runErr := fn(ctx, job)
	t.finish(ctx, job.ID, runErr)
	return runErr
}

// ErrInProgress — request lain dengan idempotency key yang sama masih berjalan.
var ErrInProgress = errors.New("permintaan dengan idempotency key yang sama masih diproses")

// TrackIdempotent — seperti Track, tetapi idempotency key benar-benar mencegah
// eksekusi ulang (wajib untuk domain:create/renew yang tidak idempoten di
// registry): job yang sudah sukses tidak dijalankan lagi dan ResultBody-nya
// dikembalikan sebagai replay; job yang masih berjalan ditolak ErrInProgress;
// job yang gagal boleh dicoba lagi dengan Attempts bertambah.
func (t *Tracker) TrackIdempotent(
	ctx context.Context,
	in CreateInput,
	fn func(ctx context.Context, job *Job) error,
) (replay []byte, err error) {
	if t == nil || t.store == nil {
		return nil, fn(ctx, nil)
	}
	job, res, err := t.store.Claim(ctx, in)
	if err != nil {
		slog.Warn("jobs: claim failed, proceeding without tracking", "err", err)
		return nil, fn(ctx, nil)
	}
	switch res {
	case ClaimReplay:
		if len(job.ResultBody) == 0 {
			return []byte("{}"), nil
		}
		return job.ResultBody, nil
	case ClaimBusy:
		return nil, ErrInProgress
	}
	runErr := fn(ctx, job)
	t.finish(ctx, job.ID, runErr)
	return nil, runErr
}

// SetCheckpoint — simpan keadaan registry sebelum perintah dijalankan.
func (t *Tracker) SetCheckpoint(ctx context.Context, jobID, checkpoint string) {
	if t == nil || t.store == nil || jobID == "" {
		return
	}
	if _, err := t.store.Update(ctx, jobID, UpdateInput{Checkpoint: &checkpoint}); err != nil {
		slog.Warn("jobs: set checkpoint failed", "job_id", jobID, "err", err)
	}
}

func (t *Tracker) finish(ctx context.Context, jobID string, runErr error) {
	// Update terminal state.
	patch := UpdateInput{}
	if runErr != nil {
		s := StatusFailed
		patch.Status = &s
		msg := runErr.Error()
		patch.ErrorMessage = &msg
	} else {
		s := StatusSucceeded
		patch.Status = &s
	}
	if _, upErr := t.store.Update(ctx, jobID, patch); upErr != nil {
		slog.Warn("jobs: update terminal state failed", "job_id", jobID, "err", upErr)
	}
}

// SetUpstreamJobID — dipanggil dari dalam fn callback setelah dapat upstream
// job_id (dari registrar-api atau EPP). Simpan supaya audit trail lengkap.
func (t *Tracker) SetUpstreamJobID(ctx context.Context, jobID, upstreamID string) {
	if t == nil || t.store == nil || jobID == "" || upstreamID == "" {
		return
	}
	patch := UpdateInput{UpstreamJobID: &upstreamID}
	if _, err := t.store.Update(ctx, jobID, patch); err != nil {
		slog.Warn("jobs: set upstream_job_id failed", "job_id", jobID, "err", err)
	}
}

// SetResult — dipanggil setelah provider return sukses; simpan JSON body
// supaya bisa di-inspect lewat GET /jobs/:id.
func (t *Tracker) SetResult(ctx context.Context, jobID string, result any) {
	if t == nil || t.store == nil || jobID == "" || result == nil {
		return
	}
	body, err := json.Marshal(result)
	if err != nil {
		return
	}
	patch := UpdateInput{ResultBody: body}
	if _, err := t.store.Update(ctx, jobID, patch); err != nil {
		slog.Warn("jobs: set result failed", "job_id", jobID, "err", err)
	}
}
