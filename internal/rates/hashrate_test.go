// SPDX-License-Identifier: Apache-2.0
// Copyright 2026 Otedama contributors. See NOTICE for details.

package rates

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func hashFetcherWith(t *testing.T, sources []HashrateSource) *HashrateFetcher {
	t.Helper()
	return &HashrateFetcher{
		sources:    sources,
		httpClient: srvClient(),
	}
}

// srvClient borrows the default http client; httptest servers are
// plain HTTP so no TLS config is needed.
func srvClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second}
}

func mempoolBody(h float64) string {
	return fmt.Sprintf(`{"hashrates":[],"currentHashrate":%g}`, h)
}

func TestHashrateFetcher_ZeroBeforeFirstFetch(t *testing.T) {
	f := NewHashrateFetcher()
	if h, fresh := f.CurrentHashrate(); h != 0 || fresh {
		t.Errorf("CurrentHashrate = (%v, %v), want (0, false)", h, fresh)
	}
}

func TestHashrateFetcher_ParsesMempoolJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mempoolBody(9.3e20)))
	}))
	defer srv.Close()

	f := hashFetcherWith(t, []HashrateSource{{
		Name: "fake-mempool", URL: srv.URL,
		extract: defaultHashrateSources[0].extract,
	}})
	if err := f.Fetch(context.Background()); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	h, fresh := f.CurrentHashrate()
	if !fresh {
		t.Fatal("fresh = false after successful fetch")
	}
	if h != 9.3e20 {
		t.Errorf("hashrate = %e, want 9.3e20", h)
	}
}

func TestHashrateFetcher_ParsesPlainTextGHs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("930000000000")) // GH/s → 9.3e20 H/s
	}))
	defer srv.Close()

	f := hashFetcherWith(t, []HashrateSource{{
		Name: "fake-bci", URL: srv.URL,
		extract: defaultHashrateSources[1].extract,
	}})
	if err := f.Fetch(context.Background()); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	h, _ := f.CurrentHashrate()
	if h != 9.3e20 {
		t.Errorf("hashrate = %e, want 9.3e20 (GH/s→H/s conversion)", h)
	}
}

// Two agreeing sources → mean; one implausible outlier is excluded
// from the median entirely.
func TestHashrateFetcher_MedianAndPlausibilityBand(t *testing.T) {
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mempoolBody(9.0e20)))
	}))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mempoolBody(9.6e20)))
	}))
	defer srvB.Close()
	srvBad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mempoolBody(42))) // implausibly low
	}))
	defer srvBad.Close()

	extract := defaultHashrateSources[0].extract
	f := hashFetcherWith(t, []HashrateSource{
		{Name: "a", URL: srvA.URL, extract: extract},
		{Name: "b", URL: srvB.URL, extract: extract},
		{Name: "bad", URL: srvBad.URL, extract: extract},
	})
	if err := f.Fetch(context.Background()); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	h, _ := f.CurrentHashrate()
	if h != 9.3e20 {
		t.Errorf("hashrate = %e, want 9.3e20 (mean of the two in-band sources)", h)
	}
}

// Two wildly divergent in-band readings → the fetch is distrusted and
// the cache is left untouched: an average has no outlier rejection, so
// one manipulated endpoint cannot smuggle a distorted value through.
func TestHashrateFetcher_DivergentSourcesDistrusted(t *testing.T) {
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mempoolBody(9.3e20)))
	}))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mempoolBody(9.3e22))) // 100x, still in-band
	}))
	defer srvB.Close()

	extract := defaultHashrateSources[0].extract
	f := hashFetcherWith(t, []HashrateSource{
		{Name: "a", URL: srvA.URL, extract: extract},
		{Name: "b", URL: srvB.URL, extract: extract},
	})
	if err := f.Fetch(context.Background()); err == nil {
		t.Fatal("Fetch succeeded with wildly divergent sources")
	}
	if h, fresh := f.CurrentHashrate(); h != 0 || fresh {
		t.Errorf("CurrentHashrate = (%v, %v), want (0, false) — divergent feed must not be cached", h, fresh)
	}
}

// Divergence under the 4x guard still averages — legitimate estimates
// of the same metric may differ by method without being distrusted.
func TestHashrateFetcher_AgreeingSourcesAveraged(t *testing.T) {
	srvA := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mempoolBody(9.0e20)))
	}))
	defer srvA.Close()
	srvB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mempoolBody(9.6e20)))
	}))
	defer srvB.Close()

	extract := defaultHashrateSources[0].extract
	f := hashFetcherWith(t, []HashrateSource{
		{Name: "a", URL: srvA.URL, extract: extract},
		{Name: "b", URL: srvB.URL, extract: extract},
	})
	if err := f.Fetch(context.Background()); err != nil {
		t.Fatalf("Fetch: %v", err)
	}
	if h, _ := f.CurrentHashrate(); h != 9.3e20 {
		t.Errorf("hashrate = %e, want 9.3e20", h)
	}
}

func TestHashrateFetcher_AllSourcesFail(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv.Close()

	f := hashFetcherWith(t, []HashrateSource{{
		Name: "down", URL: srv.URL,
		extract: defaultHashrateSources[0].extract,
	}})
	if err := f.Fetch(context.Background()); err == nil {
		t.Fatal("Fetch succeeded with all sources down")
	}
	if h, fresh := f.CurrentHashrate(); h != 0 || fresh {
		t.Errorf("CurrentHashrate = (%v, %v), want (0, false) after total failure", h, fresh)
	}
}

func TestHashrateFetcher_RedirectRefused(t *testing.T) {
	// A hashrate source answering with a redirect (even to a
	// valid-looking URL) must fail rather than follow it — the sources
	// are hardcoded HTTPS endpoints, so a redirect can only be an
	// https→http downgrade injecting a manipulated hashrate.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "http://evil.example/hashrate", http.StatusFound)
	}))
	defer srv.Close()

	f := NewHashrateFetcher()
	f.sources = []HashrateSource{{
		Name: "redirecting",
		URL:  srv.URL,
		extract: func(b []byte) (float64, error) {
			t.Error("extract must not be reached on a redirect")
			return 0, nil
		},
	}}

	if err := f.Fetch(context.Background()); err == nil {
		t.Fatal("Fetch should refuse to follow a redirect")
	}
}

func TestHashrateFetcher_RejectsNonFinitePlainText(t *testing.T) {
	for _, body := range []string{"NaN", "Inf", "-Inf"} {
		t.Run(body, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_, _ = w.Write([]byte(body))
			}))
			defer srv.Close()

			f := hashFetcherWith(t, []HashrateSource{{
				Name: "fake-bci", URL: srv.URL,
				extract: defaultHashrateSources[1].extract,
			}})
			if err := f.Fetch(context.Background()); err == nil {
				t.Fatalf("Fetch with body %q succeeded; non-finite hashrate must be rejected", body)
			}
			if h, fresh := f.CurrentHashrate(); h != 0 || fresh {
				t.Errorf("CurrentHashrate = (%v, %v); rejected response must not update cache", h, fresh)
			}
		})
	}
}

// TestHashrateFetcher_NaNSourceCannotPoisonMedian reproduces the production
// two-source shape: one valid in-band reading plus one plaintext NaN. Before
// non-finite rejection, NaN sorted into the two-source median and poisoned
// the cache even though the other endpoint was healthy.
func TestHashrateFetcher_NaNSourceCannotPoisonMedian(t *testing.T) {
	validSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(mempoolBody(9.3e20)))
	}))
	defer validSrv.Close()
	nanSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("NaN"))
	}))
	defer nanSrv.Close()

	f := hashFetcherWith(t, []HashrateSource{
		{Name: "fake-mempool", URL: validSrv.URL, extract: defaultHashrateSources[0].extract},
		{Name: "fake-bci", URL: nanSrv.URL, extract: defaultHashrateSources[1].extract},
	})
	if err := f.Fetch(context.Background()); err != nil {
		t.Fatalf("Fetch with one valid source should succeed: %v", err)
	}
	h, fresh := f.CurrentHashrate()
	if !fresh {
		t.Fatal("fresh = false after caching the valid source")
	}
	if math.IsNaN(h) {
		t.Fatal("hashrate is NaN: malformed source poisoned the two-source median")
	}
	if h != 9.3e20 {
		t.Errorf("hashrate = %e, want the surviving valid reading 9.3e20", h)
	}
}
