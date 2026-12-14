package resilience

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/webbuilder/api-registry/internal/provider"
)

// Kode EPP 2xxx yang deterministik (status domain, billing, policy) tidak
// boleh diulang; dulu semua kode >= 1000 lolos aturan "Status >= 500".
func TestTransientStatus_EPPCodes(t *testing.T) {
	for code, want := range map[int]bool{
		0: true, 502: true, 404: false,
		2104: false, 2304: false, 2305: false, 2308: false, 2306: false,
		2400: true, 2500: true, 2501: true, 2502: true,
	} {
		err := &provider.UpstreamError{Provider: "epp_direct", Status: code}
		if got := IsTransient(errors.Join(provider.ErrUpstream, err)); got != want {
			t.Errorf("kode %d: transient=%v, mau %v", code, got, want)
		}
	}
}

// Timeout pada domain:create/renew ambigu — registry bisa sudah memproses.
// Mengulang otomatis = domain diperpanjang dua kali untuk satu pembayaran.
func TestProvider_MutationsAreNotRetried(t *testing.T) {
	inner := provider.NewFake()
	var reg, ren atomic.Int32
	network := errors.Join(provider.ErrUpstream, &provider.UpstreamError{Status: 0, Code: "network"})
	inner.RegisterFn = func(context.Context, provider.RegisterRequest) (*provider.RegisterResponse, error) {
		reg.Add(1)
		return nil, network
	}
	inner.RenewFn = func(context.Context, string, provider.RenewRequest) (*provider.RegisterResponse, error) {
		ren.Add(1)
		return nil, network
	}
	p := NewProvider(inner, Config{Enabled: true, Retry: RetryConfig{MaxAttempts: 5, InitialDelay: time.Millisecond}})
	ctx := context.Background()
	_, _ = p.RegisterDomain(ctx, provider.RegisterRequest{Domain: "a.id"})
	_, _ = p.RenewDomain(ctx, "a.id", provider.RenewRequest{Years: 1})
	if reg.Load() != 1 || ren.Load() != 1 {
		t.Errorf("register dipanggil %d kali, renew %d kali; mau masing-masing 1", reg.Load(), ren.Load())
	}
}

// Probe half-open yang dijawab error deterministik (registry sehat, request
// ditolak) dulu tidak dicatat sehingga circuit tertahan sampai restart.
func TestProvider_HalfOpenRecoversOnDeterministicError(t *testing.T) {
	inner := provider.NewFake()
	var fail atomic.Bool
	fail.Store(true)
	inner.CheckFn = func(context.Context, provider.CheckRequest) (*provider.CheckResponse, error) {
		if fail.Load() {
			return nil, provider.ErrRateLimit
		}
		return nil, provider.ErrValidation
	}
	p := NewProvider(inner, Config{
		Enabled: true,
		Retry:   RetryConfig{MaxAttempts: 1},
		Breaker: BreakerConfig{FailureThreshold: 1, CooldownPeriod: 10 * time.Millisecond, HalfOpenMaxProbes: 1},
	})
	ctx := context.Background()
	_, _ = p.CheckDomain(ctx, provider.CheckRequest{Domain: "x"}) // buka circuit
	time.Sleep(20 * time.Millisecond)
	fail.Store(false)
	_, _ = p.CheckDomain(ctx, provider.CheckRequest{Domain: "x"}) // probe → 400
	if _, err := p.CheckDomain(ctx, provider.CheckRequest{Domain: "x"}); errors.Is(err, ErrCircuitOpen) {
		t.Fatal("circuit masih tertutup untuk request setelah probe dijawab registry")
	}
}
