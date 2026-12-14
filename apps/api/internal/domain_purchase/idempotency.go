package domain_purchase

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"time"

	"github.com/gofiber/fiber/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/webbuilder/api/internal/auth"
	"github.com/webbuilder/api/internal/httpx"
)

type idemState int

const (
	idemNew    idemState = iota // belum pernah → jalankan
	idemReplay                  // sudah sukses → kirim ulang jawaban pertama
	idemBusy                    // permintaan pertama masih berjalan
)

// idemStale — permintaan "masih diproses" selama ini dianggap mati (proses
// crash) dan boleh diambil alih, supaya key tidak terkunci selamanya.
const idemStale = 5 * time.Minute

// ClaimIdempotency — klaim (user, scope, key) secara atomik.
func (r *Repo) ClaimIdempotency(ctx context.Context, userID uuid.UUID, scope, key string) (idemState, int, []byte, error) {
	// Diulang kalau baris pemilik lama dilepas (jawabannya gagal) tepat di
	// antara INSERT dan SELECT; dibatasi supaya tidak berputar selamanya.
	for attempt := 0; attempt < 3; attempt++ {
		ct, err := r.pool.Exec(ctx, `
			INSERT INTO request_idempotency (user_id, scope, key) VALUES ($1, $2, $3)
			ON CONFLICT DO NOTHING`, userID, scope, key)
		if err != nil {
			return idemNew, 0, nil, err
		}
		if ct.RowsAffected() == 1 {
			return idemNew, 0, nil, nil
		}
		var code *int
		var body []byte
		err = r.pool.QueryRow(ctx, `
			SELECT status_code, response FROM request_idempotency
			 WHERE user_id = $1 AND scope = $2 AND key = $3`, userID, scope, key,
		).Scan(&code, &body)
		if errors.Is(err, pgx.ErrNoRows) {
			continue
		}
		if err != nil {
			return idemNew, 0, nil, err
		}
		if code != nil {
			return idemReplay, *code, body, nil
		}
		// Ambil alih hanya kalau masih macet saat UPDATE dijalankan (atomik).
		ct, err = r.pool.Exec(ctx, `
			UPDATE request_idempotency SET created_at = now()
			 WHERE user_id = $1 AND scope = $2 AND key = $3
			   AND status_code IS NULL AND created_at < now() - make_interval(secs => $4)`,
			userID, scope, key, idemStale.Seconds())
		if err != nil {
			return idemNew, 0, nil, err
		}
		if ct.RowsAffected() == 1 {
			return idemNew, 0, nil, nil
		}
		return idemBusy, 0, nil, nil
	}
	return idemBusy, 0, nil, nil
}

func (r *Repo) FinishIdempotency(ctx context.Context, userID uuid.UUID, scope, key string, code int, body []byte) error {
	_, err := r.pool.Exec(ctx, `
		UPDATE request_idempotency SET status_code = $4, response = $5
		 WHERE user_id = $1 AND scope = $2 AND key = $3`, userID, scope, key, code, body)
	return err
}

func (r *Repo) ReleaseIdempotency(ctx context.Context, userID uuid.UUID, scope, key string) error {
	_, err := r.pool.Exec(ctx, `
		DELETE FROM request_idempotency
		 WHERE user_id = $1 AND scope = $2 AND key = $3 AND status_code IS NULL`, userID, scope, key)
	return err
}

// PruneIdempotency — buang key lama; double-submit hanya terjadi dalam hitungan menit.
func (r *Repo) PruneIdempotency(ctx context.Context, olderThan time.Duration) (int, error) {
	ct, err := r.pool.Exec(ctx,
		`DELETE FROM request_idempotency WHERE created_at < now() - make_interval(secs => $1)`,
		olderThan.Seconds())
	if err != nil {
		return 0, err
	}
	return int(ct.RowsAffected()), nil
}

// withIdempotency — Idempotency-Key mencegah klik ganda / retry browser
// membuat dua invoice atau memotong saldo dua kali. Jawaban 2xx pertama
// disimpan dan diulang apa adanya; jawaban gagal tidak disimpan supaya user
// bisa mencoba lagi dengan key yang sama. Header wajib dicek oleh handler.
func (h *Handler) withIdempotency(c *fiber.Ctx, scope string, next func() error) error {
	cl := auth.ClaimsFrom(c)
	key := strings.TrimSpace(c.Get("Idempotency-Key"))
	if cl == nil || key == "" || len(key) > 128 || h.repo == nil {
		return next()
	}
	ctx := c.Context()
	state, code, body, err := h.repo.ClaimIdempotency(ctx, cl.UserID, scope, key)
	if err != nil {
		slog.Warn("idempotency: klaim gagal, lanjut tanpa dedupe", "scope", scope, "error", err)
		return next()
	}
	switch state {
	case idemReplay:
		c.Set("Idempotent-Replay", "true")
		c.Set(fiber.HeaderContentType, fiber.MIMEApplicationJSON)
		return c.Status(code).Send(body)
	case idemBusy:
		return httpx.Err(c, fiber.StatusConflict, "in_progress",
			"Permintaan yang sama masih diproses. Tunggu sebentar lalu muat ulang halaman.")
	}

	runErr := next()
	status := c.Response().StatusCode()
	if runErr == nil && status >= 200 && status < 300 {
		body := append([]byte(nil), c.Response().Body()...)
		if err := h.repo.FinishIdempotency(ctx, cl.UserID, scope, key, status, body); err != nil {
			slog.Warn("idempotency: simpan jawaban gagal", "scope", scope, "error", err)
		}
	} else if err := h.repo.ReleaseIdempotency(ctx, cl.UserID, scope, key); err != nil {
		slog.Warn("idempotency: lepas key gagal", "scope", scope, "error", err)
	}
	return runErr
}
