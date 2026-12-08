package web

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math/rand"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/c360studio/ateam/internal/state"
)

const replaySecret = "replay-secret"

func replayServer(t *testing.T, dir string, size int) http.Handler {
	t.Helper()
	srv, err := NewServer(dir)
	if err != nil {
		t.Fatal(err)
	}
	srv.webhookSecret = replaySecret
	srv.limiter = newWebhookLimiter(1<<30, time.Minute)
	if size > 0 {
		srv.replays = newReplayMemory(size)
	}
	return srv.Handler()
}

// prBody is a pull_request delivery for PR n with the given title; distinct titles make distinct bodies.
func prBody(n int, title string) []byte {
	return []byte(fmt.Sprintf(`{"action":"opened","pull_request":{"number":%d,"title":%q,"state":"open","head":{"ref":"claude/x"}}}`, n, title))
}

type delivery struct {
	code      int
	duplicate bool
	applied   bool // 200, not a duplicate, and a card was written
}

func deliver(t *testing.T, h http.Handler, body []byte, sig string, deliveryID string) delivery {
	t.Helper()
	if sig == "" {
		mac := hmac.New(sha256.New, []byte(replaySecret))
		mac.Write(body)
		sig = "sha256=" + hex.EncodeToString(mac.Sum(nil))
	}
	req := httptest.NewRequest(http.MethodPost, "/api/webhooks/github", bytes.NewReader(body))
	req.RemoteAddr = "10.0.0.1:1"
	req.Header.Set("X-Hub-Signature-256", sig)
	req.Header.Set("X-GitHub-Event", "pull_request")
	req.Header.Set("X-GitHub-Delivery", deliveryID)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	var resp map[string]any
	_ = json.Unmarshal(rec.Body.Bytes(), &resp)
	d := delivery{code: rec.Code, duplicate: resp["duplicate"] == true}
	d.applied = rec.Code == http.StatusOK && !d.duplicate && resp["card"] != nil
	return d
}

// breakStateWrites makes the state cache unusable until the returned func repairs it: a directory stands where
// state.json belongs, so reading it fails and renaming a new copy onto it fails. A read-only .ateam did this before
// #736, but root ignores file modes, so under a root CI container every write succeeded.
func breakStateWrites(t *testing.T, dir string) func() {
	t.Helper()
	cache := state.CacheFilePath(dir)
	aside := cache + ".aside"
	moved := os.Rename(cache, aside) == nil
	if err := os.MkdirAll(filepath.Join(cache, "blocker"), 0o755); err != nil {
		t.Fatal(err)
	}
	repaired := false
	repair := func() {
		if repaired {
			return
		}
		repaired = true
		if err := os.RemoveAll(cache); err != nil {
			t.Fatal(err)
		}
		if moved {
			if err := os.Rename(aside, cache); err != nil {
				t.Fatal(err)
			}
		}
	}
	t.Cleanup(repair)
	return repair
}

func cardTitle(t *testing.T, dir, id string) string {
	t.Helper()
	st, err := state.Load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range st.Cards {
		if c.ID == id {
			return c.Title
		}
	}
	return ""
}

// spec: openspec/specs/harness/spec.md#Requirement: Constant-time forge webhook verification and rate limiting
func TestWebhookReplayHistories(t *testing.T) {
	dir := t.TempDir()
	h := replayServer(t, dir, 3)
	a, b := prBody(1, "a"), prBody(1, "b")

	// Accept, change, replay: the replay is acknowledged and the card keeps the later body's title.
	if d := deliver(t, h, a, "", "d1"); !d.applied {
		t.Fatalf("first delivery of a = %+v, want applied", d)
	}
	if d := deliver(t, h, b, "", "d2"); !d.applied {
		t.Fatalf("delivery of b = %+v, want applied", d)
	}
	if d := deliver(t, h, a, "", "a-new-delivery-id"); d.code != http.StatusOK || !d.duplicate {
		t.Fatalf("replay of a under a new delivery ID = %+v, want 200 duplicate", d)
	}
	if got := cardTitle(t, dir, "GH-PR-1"); got != "b" {
		t.Fatalf("card title after the replay = %q, want b", got)
	}
	// A copy of a remembered body that fails authentication is refused, not acknowledged.
	if d := deliver(t, h, a, "sha256=00", "d3"); d.code != http.StatusUnauthorized {
		t.Fatalf("badly signed copy of a = %+v, want 401", d)
	}

	// Rejected copies are not remembered: a bad signature first, then the signed body applies.
	c := prBody(2, "c")
	if d := deliver(t, h, c, "sha256=00", "d4"); d.code != http.StatusUnauthorized {
		t.Fatalf("badly signed c = %+v, want 401", d)
	}
	if d := deliver(t, h, c, "", "d5"); !d.applied {
		t.Fatalf("signed c after a rejected copy = %+v, want applied", d)
	}

	// A failed write is not remembered, so the retry applies.
	e := prBody(3, "e")
	repair := breakStateWrites(t, dir)
	if d := deliver(t, h, e, "", "d6"); d.code != http.StatusInternalServerError {
		t.Fatalf("e with the cache unwritable = %+v, want 500", d)
	}
	repair()
	if d := deliver(t, h, e, "", "d6"); !d.applied {
		t.Fatalf("retry of e after repair = %+v, want applied", d)
	}

	// Remembered so far, oldest first, size 3: b, c, e (a was evicted when e arrived). The first replay of a
	// applies again; e is still remembered.
	if d := deliver(t, h, a, "", "d7"); !d.applied {
		t.Fatalf("a after eviction = %+v, want applied", d)
	}
	if d := deliver(t, h, e, "", "d8"); !d.duplicate {
		t.Fatalf("e while remembered = %+v, want duplicate", d)
	}

	// A restart forgets everything.
	h2 := replayServer(t, dir, 3)
	if d := deliver(t, h2, e, "", "d9"); !d.applied {
		t.Fatalf("e after restart = %+v, want applied", d)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Constant-time forge webhook verification and rate limiting
func TestReplayMemoryKeepsLast1024(t *testing.T) {
	srv, err := NewServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	digest := func(i int) [sha256.Size]byte { return sha256.Sum256([]byte(fmt.Sprint(i))) }
	for i := 1; i <= 1025; i++ {
		srv.replays.record(digest(i))
	}
	// 1025 recorded into a memory of 1024 (the approved size, written out here): only the first is gone.
	if srv.replays.has(digest(1)) || !srv.replays.has(digest(2)) || !srv.replays.has(digest(1025)) {
		t.Fatalf("after 1025 records: has(1)=%v has(2)=%v has(1025)=%v, want false true true",
			srv.replays.has(digest(1)), srv.replays.has(digest(2)), srv.replays.has(digest(1025)))
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Constant-time forge webhook verification and rate limiting
func TestWebhookReplayRandomHistoryMatchesModel(t *testing.T) {
	const seed, steps, size, pool = 474, 160, 3, 5
	dir := t.TempDir()
	h := replayServer(t, dir, size)
	rng := rand.New(rand.NewSource(seed))

	// Reference model from the requirement: an ordered list of remembered bodies, at most size long. A successful
	// delivery of an absent body applies and is appended (evicting the oldest); a present one is a duplicate; a failed
	// one changes neither.
	var model []int
	var evictions, duplicates, failures int
	for step := 0; step < steps; step++ {
		i := rng.Intn(pool)
		fail := rng.Intn(5) == 0
		body := prBody(100+i, fmt.Sprintf("body-%d", i))
		at := -1
		for k, v := range model {
			if v == i {
				at = k
			}
		}
		var repair func()
		if fail && at < 0 {
			repair = breakStateWrites(t, dir)
		}
		d := deliver(t, h, body, "", fmt.Sprint(step))
		if repair != nil {
			repair()
		}
		switch {
		case at >= 0:
			// A duplicate answers before any write, so a broken cache would not show; failures are drawn only for
			// absent bodies.
			duplicates++
			if !d.duplicate || d.code != http.StatusOK {
				t.Fatalf("seed %d step %d body %d: got %+v, model says duplicate (model %v)", seed, step, i, d, model)
			}
		case fail:
			failures++
			if d.code != http.StatusInternalServerError {
				t.Fatalf("seed %d step %d body %d: got %+v, model says 500 (model %v)", seed, step, i, d, model)
			}
		default:
			if !d.applied {
				t.Fatalf("seed %d step %d body %d: got %+v, model says applied (model %v)", seed, step, i, d, model)
			}
			model = append(model, i)
			if len(model) > size {
				model = model[1:]
				evictions++
			}
		}
	}
	// Assertion activation: every branch of the model was reached.
	if evictions == 0 || duplicates == 0 || failures == 0 {
		t.Fatalf("seed %d reached evictions=%d duplicates=%d failures=%d; each must be > 0", seed, evictions, duplicates, failures)
	}
	t.Logf("seed %d: %d steps, %d evictions, %d duplicates, %d failures", seed, steps, evictions, duplicates, failures)
}

// spec: openspec/specs/harness/spec.md#Requirement: Constant-time forge webhook verification and rate limiting
func TestWebhookConcurrentDuplicatesApplyOnce(t *testing.T) {
	dir := t.TempDir()
	h := replayServer(t, dir, 0)
	body := prBody(9, "together")
	results := make([]delivery, 16)
	var wg sync.WaitGroup
	for k := range results {
		wg.Add(1)
		go func(k int) {
			defer wg.Done()
			results[k] = deliver(t, h, body, "", fmt.Sprint(k))
		}(k)
	}
	wg.Wait()
	applied, dups := 0, 0
	for _, d := range results {
		switch {
		case d.applied:
			applied++
		case d.duplicate && d.code == http.StatusOK:
			dups++
		}
	}
	if applied != 1 || dups != 15 {
		t.Fatalf("16 identical deliveries: %d applied, %d duplicate; want 1 and 15", applied, dups)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Constant-time forge webhook verification and rate limiting
func TestWebhookLimiterLazySweep(t *testing.T) {
	l := newWebhookLimiter(60, time.Minute)
	t0 := time.Date(2026, 12, 6, 12, 0, 0, 0, time.UTC)
	l.allow("A", t0)
	l.allow("C", t0.Add(30*time.Second))
	later := t0.Add(61 * time.Second)
	if _, ok := l.hits["A"]; !ok {
		t.Fatal("A's entry was dropped before any due sweep; the sweep must be lazy")
	}
	l.allow("B", later) // a different client's call runs the due sweep
	if _, ok := l.hits["A"]; ok {
		t.Fatal("idle client A still has an entry after a due sweep")
	}
	if _, ok := l.hits["C"]; !ok {
		t.Fatal("client C, with a hit inside the window, lost its entry")
	}
}
