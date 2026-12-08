package taskrunner

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// spec: openspec/specs/harness/spec.md#Requirement: Task target discovery and validation
func TestListTargetsAndValidation(t *testing.T) {
	t.Setenv("PATH", t.TempDir()) // no task CLI: the root Taskfile.yml scan is the fallback
	dir := t.TempDir()
	tf := `version: '3'
tasks:
  fmt:
    desc: Format Go code
    cmds:
      - gofmt -w .
  verify:
    desc: Run all checks
    cmds:
      - go test ./...
`
	if err := os.WriteFile(filepath.Join(dir, "Taskfile.yml"), []byte(tf), 0o644); err != nil {
		t.Fatal(err)
	}
	targets, err := ListTargets(context.Background(), dir)
	if err != nil {
		t.Fatalf("ListTargets: %v", err)
	}
	if len(targets) != 2 || targets[0].Name != "fmt" || targets[1].Name != "verify" {
		t.Fatalf("unexpected targets: %+v", targets)
	}

	_, err = Run(context.Background(), dir, "nonexistent", nil)
	if err == nil || !strings.Contains(err.Error(), "unknown task target") {
		t.Fatalf("expected unknown task target error, got: %v", err)
	}
}

const includesTaskfile = `version: '3'
includes:
  test: ./taskfiles/test.yml
tasks:
  fmt:
    desc: Format Go code
`

// spec: openspec/specs/harness/spec.md#Requirement: Task target discovery and validation
func TestListTargetsResolvesIncludesWithTaskCLI(t *testing.T) {
	// The fake answers --list-all --json as Task 3.51 does for an includes: layout, where a label: makes the display
	// name differ from the task key, and echoes any target it is asked to run. Included and labeled targets must be
	// listed by key and accepted by Run.
	dir := writeTaskfile(t, includesTaskfile)
	writeFakeTask(t, `[ "$1 $2" = "--taskfile Taskfile.yml" ] || { echo "unpinned taskfile: $*" >&2; exit 2; }
if [ "$3" = "--list-all" ]; then
  echo '{"tasks":[{"name":"test:unit","task":"test:unit","desc":"Run unit tests"},{"name":"Format code","task":"fmt","desc":"Format Go code"}]}'
  exit 0
fi
echo "ran $3"
`)
	targets, err := ListTargets(context.Background(), dir)
	if err != nil {
		t.Fatalf("ListTargets: %v", err)
	}
	want := []Target{{Name: "fmt", Desc: "Format Go code"}, {Name: "test:unit", Desc: "Run unit tests"}}
	if len(targets) != len(want) || targets[0] != want[0] || targets[1] != want[1] {
		t.Fatalf("targets = %+v, want %+v", targets, want)
	}
	for _, target := range []string{"test:unit", "fmt"} {
		out, err := Run(context.Background(), dir, target, nil)
		if err != nil || strings.TrimSpace(out) != "ran "+target {
			t.Fatalf("Run(%s) = %q, %v", target, out, err)
		}
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Task target discovery and validation
func TestListTargetsRequiresRootTaskfile(t *testing.T) {
	// Task would find a Taskfile in an ancestor directory; without root's own Taskfile.yml nothing may be invoked.
	parent := writeTaskfile(t, includesTaskfile)
	child := filepath.Join(parent, "child")
	if err := os.Mkdir(child, 0o755); err != nil {
		t.Fatal(err)
	}
	marker := filepath.Join(t.TempDir(), "invoked")
	t.Setenv("FAKE_MARKER", marker) // paths reach the fake through the env so spaces in TMPDIR stay quoted
	writeFakeTask(t, ": > \"$FAKE_MARKER\"\necho '{\"tasks\":[{\"name\":\"fmt\",\"task\":\"fmt\"}]}'\n")
	if _, err := Run(context.Background(), child, "fmt", nil); err == nil || !strings.Contains(err.Error(), "read Taskfile.yml") {
		t.Fatalf("Run in a child without Taskfile.yml: err = %v, want read Taskfile.yml error", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("task was invoked for a root without its own Taskfile.yml")
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Task target discovery and validation
func TestRunSkipsDiscoveryOnCanceledContext(t *testing.T) {
	dir := writeTaskfile(t, includesTaskfile)
	marker := filepath.Join(t.TempDir(), "invoked")
	t.Setenv("FAKE_MARKER", marker)
	writeFakeTask(t, ": > \"$FAKE_MARKER\"\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Run(ctx, dir, "fmt", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("Run on canceled ctx: err = %v, want context.Canceled", err)
	}
	if _, err := os.Stat(marker); err == nil {
		t.Fatal("task was invoked despite a canceled context")
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Task target discovery and validation
func TestListTargetsStopsOnCancelDespiteHeldPipe(t *testing.T) {
	// The fake leaves a descendant holding stdout, signals through a FIFO that listing is in flight, then blocks.
	// Cancellation must end listing with ctx's error (no fallback) without waiting for the descendant.
	dir := writeTaskfile(t, includesTaskfile)
	fifo := filepath.Join(t.TempDir(), "started")
	if err := syscall.Mkfifo(fifo, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("FAKE_FIFO", fifo)
	writeFakeTask(t, "/bin/sleep 30 &\necho started > \"$FAKE_FIFO\"\nwait\n")
	// O_RDWR opens without waiting for a writer, so the handshake below is bounded; closing the file unblocks the read.
	signal, err := os.OpenFile(fifo, os.O_RDWR, 0)
	if err != nil {
		t.Fatal(err)
	}
	defer signal.Close()
	started := make(chan struct{})
	go func() {
		if _, err := signal.Read(make([]byte, 1)); err == nil {
			close(started)
		}
	}()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	type result struct {
		targets []Target
		err     error
	}
	done := make(chan result, 1)
	go func() {
		targets, err := ListTargets(ctx, dir)
		done <- result{targets, err}
	}()
	select {
	case <-started:
	case r := <-done:
		t.Fatalf("listing returned before the fake signaled it started: %+v, %v", r.targets, r.err)
	case <-time.After(20 * time.Second):
		t.Fatal("the fake never signaled that listing started")
	}
	canceled := time.Now()
	cancel()
	select {
	case r := <-done:
		if !errors.Is(r.err, context.Canceled) {
			t.Fatalf("ListTargets after cancel = %+v, %v; want context.Canceled", r.targets, r.err)
		}
		if waited := time.Since(canceled); waited > 10*time.Second {
			t.Fatalf("listing returned %v after cancel; the held pipe was waited on", waited)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("listing still blocked 20s after cancel; the held pipe was waited on")
	}
}

// spec: openspec/specs/harness/spec.md#Requirement: Task target discovery and validation
func TestListTargetsFallsBackWhenTaskCLIFails(t *testing.T) {
	for name, body := range map[string]string{
		// Valid JSON on a failed exit must still be distrusted, so only the exit status triggers the fallback.
		"exit status": "echo '{\"tasks\":[{\"name\":\"stale\"}]}'\nexit 1\n",
		"bad json":    "echo 'not json'\n",
		// Task 3.43.3 (pinned in CI) emits name, a label: when one is set, and no task key (#415).
		"name only": "echo '{\"tasks\":[{\"name\":\"Format code\",\"desc\":\"Format Go code\"}]}'\n",
	} {
		t.Run(name, func(t *testing.T) {
			dir := writeTaskfile(t, includesTaskfile)
			writeFakeTask(t, body)
			targets, err := ListTargets(context.Background(), dir)
			if err != nil {
				t.Fatalf("ListTargets: %v", err)
			}
			if len(targets) != 1 || targets[0] != (Target{Name: "fmt", Desc: "Format Go code"}) {
				t.Fatalf("targets = %+v, want only the scanned fmt target", targets)
			}
		})
	}
}

func writeTaskfile(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "Taskfile.yml"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// writeFakeTask puts a shell fake named task alone on PATH and execs it once outside any deadline: the first exec of
// a new file on macOS can be slow.
func writeFakeTask(t *testing.T, body string) {
	t.Helper()
	bin := t.TempDir()
	path := filepath.Join(bin, "task")
	script := "#!/bin/sh\n[ -n \"$ATEAM_FAKE_PREWARM\" ] && exit 0\n" + body
	if err := os.WriteFile(path, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(path)
	cmd.Env = append(os.Environ(), "ATEAM_FAKE_PREWARM=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("prewarm %s: %v\n%s", path, err, out)
	}
	t.Setenv("PATH", bin)
}

const runFakeListing = `if [ "$3" = "--list-all" ]; then
  echo '{"tasks":[{"name":"fmt","task":"fmt","desc":"Format Go code"}]}'
  exit 0
fi
`

// spec: openspec/specs/harness/spec.md#Requirement: Task target discovery and validation
func TestRunKillsTaskProcessGroupAtDeadline(t *testing.T) {
	// Correct: at the deadline Run kills task and the sleep it started, and returns about a second later.
	// Wrong (#469): only task is killed, so Run waits for sleep's held stdout and sleep outlives the call.
	dir := writeTaskfile(t, includesTaskfile)
	pidFile := filepath.Join(t.TempDir(), "child.pid")
	t.Setenv("FAKE_PID", pidFile)
	writeFakeTask(t, runFakeListing+"/bin/sleep 30 &\necho $! > \"$FAKE_PID\"\nwait\n")
	ctx, cancel := context.WithTimeout(context.Background(), 1500*time.Millisecond)
	defer cancel()
	type result struct {
		out string
		err error
	}
	done := make(chan result, 1)
	start := time.Now()
	go func() {
		out, err := Run(ctx, dir, "fmt", nil)
		done <- result{out, err}
	}()
	var r result
	select {
	case r = <-done:
	case <-time.After(20 * time.Second):
		t.Fatal("Run still blocked 20s after a 1.5s deadline")
	}
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("Run returned after %v under a 1.5s deadline; it waited for the task's child", took)
	}
	if r.err == nil {
		t.Fatalf("Run past its deadline returned no error, output %q", r.out)
	}
	raw, err := os.ReadFile(pidFile)
	if err != nil {
		t.Fatalf("the fake never recorded its child: %v", err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil || pid <= 1 {
		t.Fatalf("child pid %q: %v", raw, err)
	}
	t.Cleanup(func() { _ = syscall.Kill(pid, syscall.SIGKILL) })
	// The orphaned sleep is reaped by init once killed; allow a moment for that. A CI container's PID 1 may never
	// reap (act_runner's is tail -f /dev/null), so a killed child stays a zombie, which counts as gone (#736).
	deadline := time.Now().Add(3 * time.Second)
	for syscall.Kill(pid, 0) == nil && !isZombie(t, pid) {
		if time.Now().After(deadline) {
			t.Fatalf("the task's child %d still runs after Run returned", pid)
		}
		time.Sleep(50 * time.Millisecond)
	}
}

// isZombie reports whether pid has exited but is not yet reaped: its state in /proc/<pid>/stat, the field after the
// parenthesised command name, is Z. Without /proc (macOS, where launchd reaps orphans) it reports false.
func isZombie(t *testing.T, pid int) bool {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "stat"))
	if err != nil {
		return false
	}
	i := strings.LastIndex(string(raw), ") ") // the command name may itself hold ") "
	return i >= 0 && strings.HasPrefix(string(raw)[i+2:], "Z")
}

// spec: openspec/specs/harness/spec.md#Requirement: Task target discovery and validation
func TestRunErrorOmitsTaskOutput(t *testing.T) {
	// Correct: the output is returned once, beside an error naming the target. Wrong: the error repeats the output,
	// which the CLI then prints a second time.
	dir := writeTaskfile(t, includesTaskfile)
	writeFakeTask(t, runFakeListing+"echo boom-output\nexit 1\n")
	out, err := Run(context.Background(), dir, "fmt", nil)
	if err == nil {
		t.Fatalf("Run of a task exiting 1 returned no error, output %q", out)
	}
	if out != "boom-output\n" {
		t.Fatalf("Run output = %q, want %q", out, "boom-output\n")
	}
	if msg := err.Error(); msg != "task fmt failed: exit status 1" {
		t.Fatalf("Run error = %q, want %q", msg, "task fmt failed: exit status 1")
	}
}
