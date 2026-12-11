package web

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/c360studio/ateam/internal/state"
)

// fakeFiles serves one change at one head and records the writes.
type fakeFiles struct {
	tree      map[string]state.ForgeFile
	writeErr  error
	dirsErr   error
	calls     int
	writes    []state.ForgeFile
	unchanged []state.ForgeFile
	branch    string
	base      string
	// onLogin runs inside Login, midway through an approval: the moment a slow forge gives a test to flip
	// local state the handler already read.
	onLogin func()
}

func (f *fakeFiles) Head(_ context.Context, branch string) (string, error) {
	f.calls++
	if branch != "claude/alpha" {
		return "", fmt.Errorf("branch %s: %w", branch, state.ErrForgeNotFound)
	}
	return "headsha", nil
}

func (f *fakeFiles) Read(_ context.Context, ref, path string) (state.ForgeFile, error) {
	f.calls++
	if ref != "headsha" {
		return state.ForgeFile{}, fmt.Errorf("read %s at %q, want the head commit", path, ref)
	}
	if file, ok := f.tree[path]; ok {
		return file, nil
	}
	return state.ForgeFile{Path: path, Missing: true}, nil
}

// Dirs lists the directories under dir that the tree's paths imply; dirsErr fails it.
func (f *fakeFiles) Dirs(_ context.Context, ref, dir string) ([]string, error) {
	f.calls++
	if ref != "headsha" {
		return nil, fmt.Errorf("list %s at %q, want the head commit", dir, ref)
	}
	if f.dirsErr != nil {
		return nil, f.dirsErr
	}
	var names []string
	for p := range f.tree {
		rest, ok := strings.CutPrefix(p, dir+"/")
		if name, _, nested := strings.Cut(rest, "/"); ok && nested && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	slices.Sort(names)
	return names, nil
}

func (f *fakeFiles) Write(_ context.Context, branch, base, _ string, files, unchanged []state.ForgeFile) error {
	f.calls++
	f.branch, f.base = branch, base
	f.writes, f.unchanged = files, unchanged
	return f.writeErr
}

func (f *fakeFiles) Login(context.Context) (string, error) {
	f.calls++
	if f.onLogin != nil {
		f.onLogin()
	}
	return "Ann Owner", nil
}

const (
	approveProposal = "# Alpha\n\nApproved-by:\n\n## Why\n\nBecause.\n"
	approveDesign   = "# Design\n\nD1.\n"
	approveTasks    = "## 1. Approval\n\n- [ ] 1.1 Owner approves. Hold: OPEN-Q proposal awaits owner approval\n- [ ] 1.2 Build it.\n"
	// approveDigest is sha256 over "proposal.md <len>\n<proposal without its Approved-by line>design.md <len>\n<design>",
	// the #272 format, computed outside Go for these fixtures.
	approveDigest = "1cb65e42708c"
	// approveBody is the board's request for the fixtures as shown, design.md included.
	approveBody = `{"change":"alpha","branch":"claude/alpha","digest":"` + approveDigest + `"}`
)

func approveTree(tasks string) map[string]state.ForgeFile {
	return map[string]state.ForgeFile{
		"openspec/changes/alpha/proposal.md": {Path: "openspec/changes/alpha/proposal.md", Content: []byte(approveProposal), SHA: "blob-p"},
		"openspec/changes/alpha/design.md":   {Path: "openspec/changes/alpha/design.md", Content: []byte(approveDesign), SHA: "blob-d"},
		"openspec/changes/alpha/tasks.md":    {Path: "openspec/changes/alpha/tasks.md", Content: []byte(tasks), SHA: "blob-t"},
	}
}

func approveServer(t *testing.T, files *fakeFiles) (*Server, http.Handler) {
	t.Helper()
	srv, err := NewServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv.forgeFiles = func(string, state.ForgeConfig) (state.ForgeFiles, error) { return files, nil }
	srv.now = func() time.Time { return time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC) }
	return srv, srv.Handler()
}

func postApprove(srv *Server, h http.Handler, body string, mutate func(*http.Request)) *httptest.ResponseRecorder {
	req := httptest.NewRequest(http.MethodPost, "/api/openspec/approve", bytes.NewReader([]byte(body)))
	req.RemoteAddr = "127.0.0.1:1234"
	req.Host = testBoardHost
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-ATeam-Repo", srv.currentRepo())
	if mutate != nil {
		mutate(req)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

// spec: openspec/specs/harness/spec.md#Requirement: Approve an OpenSpec change from the board
func TestApproveWritesBoundHeaderAndDropsHold(t *testing.T) {
	files := &fakeFiles{tree: approveTree(approveTasks)}
	srv, h := approveServer(t, files)
	rec := postApprove(srv, h, approveBody, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
	}
	if files.branch != "claude/alpha" || len(files.writes) != 2 {
		t.Fatalf("writes on %q = %+v, want proposal and tasks on claude/alpha", files.branch, files.writes)
	}
	// The digest covers design.md, so the write is guarded on it and on the head the files were read at.
	if files.base != "headsha" || len(files.unchanged) != 1 || files.unchanged[0].Path != "openspec/changes/alpha/design.md" || files.unchanged[0].SHA != "blob-d" {
		t.Errorf("write guard = base %q, unchanged %+v; want headsha and design.md@blob-d", files.base, files.unchanged)
	}
	p, tk := files.writes[0], files.writes[1]
	if p.Path != "openspec/changes/alpha/proposal.md" || p.SHA != "blob-p" || tk.Path != "openspec/changes/alpha/tasks.md" || tk.SHA != "blob-t" {
		t.Errorf("write order or blob shas = %s@%s, %s@%s; want proposal.md@blob-p then tasks.md@blob-t", p.Path, p.SHA, tk.Path, tk.SHA)
	}
	wantP := strings.Replace(approveProposal, "Approved-by:\n", "Approved-by: Ann Owner (2026-11-10) sha256:"+approveDigest+"\n", 1)
	if string(p.Content) != wantP {
		t.Errorf("proposal =\n%s\nwant\n%s", p.Content, wantP)
	}
	if strings.Contains(string(tk.Content), "Hold: OPEN-Q") || !strings.Contains(string(tk.Content), "- [ ] 1.2 Build it.") {
		t.Errorf("tasks = %q, want the approval hold gone and the other task kept", tk.Content)
	}
	var body map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &body)
	if body["approved_by"] != "Ann Owner" || body["head"] != "headsha" {
		t.Errorf("response = %v", body)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Approve an OpenSpec change from the board
func TestApproveRefusals(t *testing.T) {
	cases := []struct {
		name      string
		body      string
		tasks     string
		writeErr  error
		mutate    func(*http.Request)
		want      int
		forgeUsed bool
		wrote     bool
	}{
		{name: "stale blob", body: approveBody, tasks: approveTasks,
			writeErr: fmt.Errorf("tasks.md: %w", state.ErrForgeConflict), want: http.StatusConflict, forgeUsed: true, wrote: true},
		{name: "no approval hold", body: approveBody, tasks: "- [x] 1.1 Done.\n",
			want: http.StatusBadRequest, forgeUsed: true},
		{name: "default branch", body: `{"change":"alpha","branch":"main","digest":"1cb65e42708c"}`, tasks: approveTasks, want: http.StatusBadRequest},
		{name: "unknown branch", body: `{"change":"alpha","branch":"claude/gone","digest":"1cb65e42708c"}`, tasks: approveTasks,
			want: http.StatusBadRequest, forgeUsed: true},
		{name: "path in change name", body: `{"change":"../alpha","branch":"claude/alpha","digest":"1cb65e42708c"}`, tasks: approveTasks, want: http.StatusBadRequest},
		{name: "cross origin", body: approveBody, tasks: approveTasks,
			mutate: func(r *http.Request) { r.Header.Set("Origin", "https://evil.example") }, want: http.StatusForbidden},
		{name: "no digest", body: `{"change":"alpha","branch":"claude/alpha"}`, tasks: approveTasks, want: http.StatusBadRequest},
		{name: "digest not 12 hex", body: `{"change":"alpha","branch":"claude/alpha","digest":"sha256:1cb65e42708c"}`, tasks: approveTasks,
			want: http.StatusBadRequest},
		{name: "other forge error", body: approveBody, tasks: approveTasks,
			writeErr: errors.New("HTTP 500"), want: http.StatusBadGateway, forgeUsed: true, wrote: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := &fakeFiles{tree: approveTree(tc.tasks), writeErr: tc.writeErr}
			srv, h := approveServer(t, files)
			rec := postApprove(srv, h, tc.body, tc.mutate)
			if rec.Code != tc.want {
				t.Fatalf("approve = %d, want %d: %s", rec.Code, tc.want, rec.Body.String())
			}
			if (files.calls > 0) != tc.forgeUsed {
				t.Errorf("forge calls = %d, want used=%v", files.calls, tc.forgeUsed)
			}
			if (files.writes != nil) != tc.wrote {
				t.Errorf("writes = %+v, want wrote=%v", files.writes, tc.wrote)
			}
		})
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Approve an OpenSpec change from the board
func TestApproveGuardsAnAbsentDesign(t *testing.T) {
	tree := approveTree(approveTasks)
	delete(tree, "openspec/changes/alpha/design.md")
	files := &fakeFiles{tree: tree}
	srv, h := approveServer(t, files)
	// The same hash format without the design.md part, computed outside Go.
	body := `{"change":"alpha","branch":"claude/alpha","digest":"2393090ff242"}`
	if rec := postApprove(srv, h, body, nil); rec.Code != http.StatusOK {
		t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
	}
	if len(files.unchanged) != 1 || !files.unchanged[0].Missing || files.unchanged[0].Path != "openspec/changes/alpha/design.md" {
		t.Errorf("unchanged = %+v, want design.md guarded as absent", files.unchanged)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Approve an OpenSpec change from the board
func TestApproveRefusesTextOtherThanShown(t *testing.T) {
	// The branch holds a pushed proposal edit the worktree has not pulled, so the board showed the fixture text.
	tree := approveTree(approveTasks)
	moved := tree["openspec/changes/alpha/proposal.md"]
	moved.Content = []byte(approveProposal + "\nPushed later.\n")
	tree["openspec/changes/alpha/proposal.md"] = moved
	files := &fakeFiles{tree: tree}
	srv, h := approveServer(t, files)
	rec := postApprove(srv, h, approveBody, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("approve = %d, want 409: %s", rec.Code, rec.Body.String())
	}
	if files.writes != nil {
		t.Errorf("writes = %+v, want none", files.writes)
	}
	if !strings.Contains(rec.Body.String(), "push or pull, refresh, then approve again") {
		t.Errorf("409 body = %s, want it to say push or pull, refresh, then approve again", rec.Body.String())
	}

	// A push between the read and the write gives the same advice: Refresh alone re-reads the disk.
	files = &fakeFiles{tree: approveTree(approveTasks), writeErr: fmt.Errorf("tasks.md: %w", state.ErrForgeConflict)}
	srv, h = approveServer(t, files)
	rec = postApprove(srv, h, approveBody, nil)
	if rec.Code != http.StatusConflict || !strings.Contains(rec.Body.String(), "push or pull, refresh, then approve again") {
		t.Errorf("stale blob = %d %s, want 409 saying push or pull, refresh, then approve again", rec.Code, rec.Body.String())
	}
}

// blockingLogin holds Login until released, standing in for a slow forge.
type blockingLogin struct {
	*fakeFiles
	entered chan struct{}
	release chan struct{}
}

func (b *blockingLogin) Login(ctx context.Context) (string, error) {
	close(b.entered)
	<-b.release
	return b.fakeFiles.Login(ctx)
}

// spec: openspec/specs/harness/spec.md#Requirement: Approve an OpenSpec change from the board
func TestApproveDoesNotHoldBoardLockAcrossForgeCalls(t *testing.T) {
	files := &blockingLogin{fakeFiles: &fakeFiles{tree: approveTree(approveTasks)}, entered: make(chan struct{}), release: make(chan struct{})}
	srv, err := NewServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	srv.forgeFiles = func(string, state.ForgeConfig) (state.ForgeFiles, error) { return files, nil }
	srv.now = func() time.Time { return time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC) }
	h := srv.Handler()

	approved := make(chan *httptest.ResponseRecorder, 1)
	go func() { approved <- postApprove(srv, h, approveBody, nil) }()
	<-files.entered

	read := make(chan int, 1)
	go func() {
		req := httptest.NewRequest(http.MethodGet, testBoardURL+"/api/state", nil)
		req.RemoteAddr = "127.0.0.1:1234"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		read <- rec.Code
	}()
	select {
	case code := <-read:
		if code != http.StatusOK {
			t.Fatalf("GET /api/state during approval = %d, want 200", code)
		}
	case <-time.After(3 * time.Second):
		close(files.release)
		<-approved
		t.Fatal("GET /api/state waited on an approval blocked in the forge")
	}
	close(files.release)
	if rec := <-approved; rec.Code != http.StatusOK {
		t.Fatalf("approve after release = %d: %s", rec.Code, rec.Body.String())
	}
}

// spec: harness / Approval digest covers the change's spec deltas
func TestApproveCoversSpecDeltas(t *testing.T) {
	const delta = "## ADDED Requirements\n"
	// The fixture digest with the delta appended, computed outside Go:
	//   printf 'proposal.md 27\n# Alpha\n\n\n## Why\n\nBecause.\ndesign.md 14\n# Design\n\nD1.\nspecs/harness/spec.md 22\n## ADDED Requirements\n' | shasum -a 256 | cut -c1-12
	const withDelta = "dc7b60ecdea2"
	tree := func() map[string]state.ForgeFile {
		tr := approveTree(approveTasks)
		tr["openspec/changes/alpha/specs/harness/spec.md"] = state.ForgeFile{Path: "openspec/changes/alpha/specs/harness/spec.md", Content: []byte(delta), SHA: "blob-s"}
		// A capability directory without spec.md holds no delta.
		tr["openspec/changes/alpha/specs/notes/README.md"] = state.ForgeFile{Path: "openspec/changes/alpha/specs/notes/README.md", Content: []byte("x\n"), SHA: "blob-n"}
		return tr
	}
	body := `{"change":"alpha","branch":"claude/alpha","digest":"` + withDelta + `"}`

	files := &fakeFiles{tree: tree()}
	srv, h := approveServer(t, files)
	if rec := postApprove(srv, h, body, nil); rec.Code != http.StatusOK {
		t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
	}
	if !strings.Contains(string(files.writes[0].Content), "sha256:"+withDelta+"\n") {
		t.Errorf("proposal = %q, want it bound to %s", files.writes[0].Content, withDelta)
	}
	var guarded []string
	for _, f := range files.unchanged {
		guarded = append(guarded, f.Path+"@"+f.SHA)
	}
	if want := "openspec/changes/alpha/design.md@blob-d,openspec/changes/alpha/specs/harness/spec.md@blob-s"; strings.Join(guarded, ",") != want {
		t.Errorf("write guard = %v, want %s", guarded, want)
	}

	// The board showed the change without its delta, or the delta moved on the branch: 409, nothing written.
	files = &fakeFiles{tree: tree()}
	srv, h = approveServer(t, files)
	if rec := postApprove(srv, h, approveBody, nil); rec.Code != http.StatusConflict || files.writes != nil {
		t.Errorf("digest without the delta = %d, writes %+v; want 409 and none", rec.Code, files.writes)
	}
	// A failed listing is a forge error, never a change without deltas.
	files = &fakeFiles{tree: approveTree(approveTasks), dirsErr: errors.New("HTTP 500")}
	srv, h = approveServer(t, files)
	if rec := postApprove(srv, h, approveBody, nil); rec.Code != http.StatusBadGateway || files.writes != nil {
		t.Errorf("listing error = %d, writes %+v; want 502 and none", rec.Code, files.writes)
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Approve an OpenSpec change from the board
func TestApproveLogsWhetherTheCallerLookedLikeABrowser(t *testing.T) {
	for _, tc := range []struct {
		name, fetchSite, want string
	}{
		{"browser fetch", "same-origin", "browser=true"},
		{"no Sec-Fetch-Site (curl, agent client)", "", "browser=false"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var logged bytes.Buffer
			log.SetOutput(&logged)
			defer log.SetOutput(os.Stderr)
			files := &fakeFiles{tree: approveTree(approveTasks)}
			srv, h := approveServer(t, files)
			rec := postApprove(srv, h, approveBody, func(r *http.Request) {
				if tc.fetchSite != "" {
					r.Header.Set("Sec-Fetch-Site", tc.fetchSite)
				}
			})
			if rec.Code != http.StatusOK {
				t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
			}
			want := "openspec approve alpha on claude/alpha as Ann Owner from 127.0.0.1:1234 " + tc.want + ": <nil>"
			if !strings.Contains(logged.String(), want) {
				t.Fatalf("log = %q, want a line containing %q", logged.String(), want)
			}
		})
	}
}

// spec: harness / Local engagement cost-accounting events
func TestApproveAppendsMetricsEvent(t *testing.T) {
	files := &fakeFiles{tree: approveTree(approveTasks)}
	srv, h := approveServer(t, files)
	rec := postApprove(srv, h, approveBody, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
	}
	events, err := state.ReadEvents(srv.currentRepo())
	if err != nil {
		t.Fatal(err)
	}
	var approval *state.MetricsEvent
	for i := range events {
		if events[i].Event == state.MetricsApproval {
			approval = &events[i]
		}
	}
	if approval == nil {
		t.Fatalf("no approval event appended: %+v", events)
	}
	if approval.Change != "alpha" || approval.Approver != "Ann Owner" || approval.Branch != "claude/alpha" || approval.SHA != "headsha" {
		t.Errorf("approval event = %+v, want change alpha, approver Ann Owner, branch claude/alpha at head headsha", *approval)
	}
}

// seedApproveState writes the cached state and writer lease an approval's attribution reads, with the git branch
// and lease LastSeen the caller names. A zero lastSeen at leaseAge zero means "as of now", inside the TTL. It
// also plants the minimal .git layout the completion-time branch revalidation reads: HEAD pointing at the
// named branch, plus the loose ref file carrying its SHA. ReadFastGitHead needs no git subprocess and no
// forge — just these files.
func seedApproveState(t *testing.T, root, branch string, lease *state.WriterLease) {
	t.Helper()
	if err := os.MkdirAll(filepath.Join(root, ".ateam"), 0o755); err != nil {
		t.Fatal(err)
	}
	data, err := json.Marshal(state.State{Git: state.GitStatus{Branch: branch}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".ateam", "state.json"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	dotGit := filepath.Join(root, ".git")
	refDir := filepath.Join(dotGit, "refs", "heads", filepath.Dir(branch))
	if err := os.MkdirAll(refDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dotGit, "HEAD"), []byte("ref: refs/heads/"+branch+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(refDir, filepath.Base(branch)), []byte("0123456789abcdef0123456789abcdef01234567"), 0o644); err != nil {
		t.Fatal(err)
	}
	if lease != nil {
		data, err := json.Marshal(*lease)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(state.WriterLeasePath(root), data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
}

// spec: harness / Local engagement cost-accounting events
func TestApproveCreditsOnlyTheMatchingCurrentLease(t *testing.T) {
	cases := []struct {
		name      string
		stateBr   string
		lease     *state.WriterLease
		wantSess  string
		wantAgent string
		wantIssue int
	}{
		{
			name: "matching branch and live lease", stateBr: "claude/alpha",
			lease:    &state.WriterLease{Agent: "claude", SessionID: "s-1", LastSeen: time.Now().UTC()},
			wantSess: "s-1", wantAgent: "claude", wantIssue: 42,
		},
		{
			name: "unrelated branch", stateBr: "claude/other",
			lease:    &state.WriterLease{Agent: "claude", SessionID: "s-1", LastSeen: time.Now().UTC()},
			wantSess: "", wantAgent: "",
		},
		{
			name: "stale writer", stateBr: "claude/alpha",
			lease:    &state.WriterLease{Agent: "claude", SessionID: "s-1", LastSeen: time.Now().Add(-11 * time.Minute).UTC()},
			wantSess: "", wantAgent: "",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := &fakeFiles{tree: approveTree(approveTasks)}
			srv, h := approveServer(t, files)
			seedApproveState(t, srv.currentRepo(), tc.stateBr, tc.lease)
			// The task lease rides along in every case: with no matching branch and lease, the approval
			// lands unkeyed and unnamed — issue and all.
			lease := `{"id":"lease-1","issue":42,"holder":"claude","expires_at":"2999-01-01T00:00:00Z","source":"test"}`
			if err := os.WriteFile(filepath.Join(srv.currentRepo(), ".ateam", "task-lease.json"), []byte(lease), 0o600); err != nil {
				t.Fatal(err)
			}
			if rec := postApprove(srv, h, approveBody, nil); rec.Code != http.StatusOK {
				t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
			}
			events, err := state.ReadEvents(srv.currentRepo())
			if err != nil {
				t.Fatal(err)
			}
			var approval *state.MetricsEvent
			for i := range events {
				if events[i].Event == state.MetricsApproval {
					approval = &events[i]
				}
			}
			if approval == nil {
				t.Fatalf("no approval event appended: %+v", events)
			}
			if approval.Session != tc.wantSess || approval.Agent != tc.wantAgent || approval.Issue != tc.wantIssue {
				t.Errorf("approval event = %+v, want session %q agent %q issue %d", *approval, tc.wantSess, tc.wantAgent, tc.wantIssue)
			}
			if approval.Change != "alpha" || approval.Approver != "Ann Owner" {
				t.Errorf("approval event = %+v, want change alpha by Ann Owner regardless of attribution", *approval)
			}
		})
	}
}

// spec: harness / Local engagement cost-accounting events
func TestApproveRevalidatesBranchAndLeaseAtCompletion(t *testing.T) {
	// The forge round-trip can take a minute: the branch or writer lease that the request-time snapshot
	// saw may have changed — or been renewed — while the forge answered. Attribution is bound at both
	// ends: eligibility is captured at request time, then the current records are re-checked at
	// completion, so a lease renewed under the same identity before its expiry keeps its credit while a
	// branch that moved on or off, or a lease gone stale, replaced or released mid-approval, lands the
	// event unkeyed and unnamed — however it would have been credited at either single end alone.
	base := time.Date(2026, 11, 10, 9, 0, 0, 0, time.UTC)
	cases := []struct {
		name      string
		startBr   string
		seedLease *state.WriterLease
		taskLease string
		nowSeq    []time.Time
		flip      func(t *testing.T, root string)
		wantSess  string
		wantAgent string
		wantIssue int
	}{
		{
			name: "branch switched mid-approval",
			flip: func(t *testing.T, root string) {
				seedApproveState(t, root, "claude/other", &state.WriterLease{Agent: "claude", SessionID: "s-2", LastSeen: time.Now().UTC()})
			},
			wantSess: "", wantAgent: "", wantIssue: 0,
		},
		{
			name:    "branch moves onto the approved branch mid-approval",
			startBr: "claude/other",
			flip: func(t *testing.T, root string) {
				seedApproveState(t, root, "claude/alpha", &state.WriterLease{Agent: "claude", SessionID: "s-1", LastSeen: time.Now().UTC()})
			},
			wantSess: "", wantAgent: "", wantIssue: 0,
		},
		{
			name: "writer replaced mid-approval",
			flip: func(t *testing.T, root string) {
				lease := state.WriterLease{Agent: "codex", SessionID: "s-2", LastSeen: time.Now().UTC()}
				data, err := json.Marshal(lease)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(state.WriterLeasePath(root), data, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantSess: "", wantAgent: "", wantIssue: 0,
		},
		{
			name: "writer lease expired mid-approval",
			flip: func(t *testing.T, root string) {
				lease := state.WriterLease{Agent: "claude", SessionID: "s-1", LastSeen: time.Now().Add(-11 * time.Minute).UTC()}
				data, err := json.Marshal(lease)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(state.WriterLeasePath(root), data, 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantSess: "", wantAgent: "", wantIssue: 0,
		},
		{
			name: "task lease released mid-approval",
			flip: func(t *testing.T, root string) {
				if err := os.Remove(filepath.Join(root, ".ateam", "task-lease.json")); err != nil {
					t.Fatal(err)
				}
			},
			wantSess: "s-1", wantAgent: "claude", wantIssue: 0,
		},
		{
			// The snapshot's own expiry passes while the forge answers, and the same writer renews under
			// the same identity. Eligibility is captured at request time and checked against the renewal's
			// current record at completion, so the credit survives: the snapshot's stale copy decides
			// nothing.
			name: "writer lease renewed by the same writer before expiry stays credited",
			seedLease: &state.WriterLease{Agent: "claude", SessionID: "s-1",
				LastSeen: time.Now().Add(-10*time.Minute + time.Second).UTC()},
			flip: func(t *testing.T, root string) {
				lease := state.WriterLease{Agent: "claude", SessionID: "s-1", LastSeen: time.Now().UTC()}
				data, err := json.Marshal(lease)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(state.WriterLeasePath(root), data, 0o600); err != nil {
					t.Fatal(err)
				}
				// Outlast the snapshot's original expiry before completion: with the old completion-time
				// judgment on the snapshot this would have been judged expired and the event unkeyed.
				time.Sleep(2500 * time.Millisecond)
			},
			wantSess: "s-1", wantAgent: "claude", wantIssue: 42,
		},
		{
			// The request-time capture reads the task lease just before its expiry; the same lease id is
			// renewed during the forge round-trip. The issue rides the lease's identity and its current
			// expiry at completion, not the snapshot's: the renewal before expiry keeps the issue.
			name:      "task lease renewed under the same id before expiry keeps the issue",
			taskLease: `{"id":"lease-1","issue":42,"holder":"claude","expires_at":"` + base.Add(30*time.Second).Format(time.RFC3339) + `","source":"test"}`,
			nowSeq:    []time.Time{base, base.Add(time.Minute)},
			flip: func(t *testing.T, root string) {
				renewed := `{"id":"lease-1","issue":42,"holder":"claude","expires_at":"2999-01-01T00:00:00Z","source":"test"}`
				if err := os.WriteFile(filepath.Join(root, ".ateam", "task-lease.json"), []byte(renewed), 0o600); err != nil {
					t.Fatal(err)
				}
			},
			wantSess: "s-1", wantAgent: "claude", wantIssue: 42,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			files := &fakeFiles{tree: approveTree(approveTasks)}
			srv, h := approveServer(t, files)
			root := srv.currentRepo()
			startBr := tc.startBr
			if startBr == "" {
				startBr = "claude/alpha"
			}
			seedLease := tc.seedLease
			if seedLease == nil {
				seedLease = &state.WriterLease{Agent: "claude", SessionID: "s-1", LastSeen: time.Now().UTC()}
			}
			seedApproveState(t, root, startBr, seedLease)
			lease := tc.taskLease
			if lease == "" {
				lease = `{"id":"lease-1","issue":42,"holder":"claude","expires_at":"2999-01-01T00:00:00Z","source":"test"}`
			}
			if err := os.WriteFile(filepath.Join(root, ".ateam", "task-lease.json"), []byte(lease), 0o600); err != nil {
				t.Fatal(err)
			}
			if len(tc.nowSeq) > 0 {
				// An advancing clock: the request-time capture reads the first value, later reads the
				// last, clamped to it — the forge round-trip's other s.now calls must not step past.
				seq := tc.nowSeq
				i := 0
				srv.now = func() time.Time {
					v := seq[i]
					if i < len(seq)-1 {
						i++
					}
					return v
				}
			}
			files.onLogin = func() { tc.flip(t, root) }
			if rec := postApprove(srv, h, approveBody, nil); rec.Code != http.StatusOK {
				t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
			}
			events, err := state.ReadEvents(root)
			if err != nil {
				t.Fatal(err)
			}
			var approval *state.MetricsEvent
			for i := range events {
				if events[i].Event == state.MetricsApproval {
					approval = &events[i]
				}
			}
			if approval == nil {
				t.Fatalf("no approval event appended: %+v", events)
			}
			if approval.Session != tc.wantSess || approval.Agent != tc.wantAgent || approval.Issue != tc.wantIssue {
				t.Errorf("approval event = %+v, want session %q agent %q issue %d", *approval, tc.wantSess, tc.wantAgent, tc.wantIssue)
			}
			if approval.Change != "alpha" || approval.Approver != "Ann Owner" || approval.Branch != "claude/alpha" {
				t.Errorf("approval event = %+v, want the approved change by Ann Owner on claude/alpha regardless of attribution", *approval)
			}
		})
	}
}

// spec: harness / Local engagement cost-accounting events
func TestApproveMetricsOffSwitchFlipDuringApprovalWins(t *testing.T) {
	files := &fakeFiles{tree: approveTree(approveTasks)}
	srv, h := approveServer(t, files)
	if err := os.MkdirAll(filepath.Join(srv.currentRepo(), ".ateam"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The off switch flips while the forge answers Login, after the handler read its state snapshot. The
	// append's own under-lock re-check, not the snapshot, decides: no event lands even though the approval
	// itself succeeded.
	files.onLogin = func() {
		data := `{"metrics_off":true}`
		if err := os.WriteFile(filepath.Join(srv.currentRepo(), ".ateam", "state.json"), []byte(data), 0o644); err != nil {
			t.Error(err)
		}
	}
	if rec := postApprove(srv, h, approveBody, nil); rec.Code != http.StatusOK {
		t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
	}
	events, err := state.ReadEvents(srv.currentRepo())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Errorf("events = %+v, want none: the flip to off during the approval wins", events)
	}
}

// spec: harness / Local engagement cost-accounting events
func TestApprovalRefusalsAppendNoEvent(t *testing.T) {
	files := &fakeFiles{tree: approveTree(approveTasks), writeErr: fmt.Errorf("tasks.md: %w", state.ErrForgeConflict)}
	srv, h := approveServer(t, files)
	rec := postApprove(srv, h, approveBody, nil)
	if rec.Code != http.StatusConflict {
		t.Fatalf("approve = %d: %s", rec.Code, rec.Body.String())
	}
	events, err := state.ReadEvents(srv.currentRepo())
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != 0 {
		t.Errorf("refused approval appended %d events: %+v", len(events), events)
	}
}
