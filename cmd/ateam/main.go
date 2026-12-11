// Package main provides the ateam CLI entrypoint.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/c360studio/ateam/internal/bootstrap"
	"github.com/c360studio/ateam/internal/hook"
	"github.com/c360studio/ateam/internal/mcpserver"
	"github.com/c360studio/ateam/internal/mutate"
	"github.com/c360studio/ateam/internal/state"
	"github.com/c360studio/ateam/internal/taskrunner"
	"github.com/c360studio/ateam/internal/testspec"
	"github.com/c360studio/ateam/internal/web"
)

func main() {
	os.Exit(run(os.Args[1:]))
}

func run(args []string) int {
	// A leading -C <dir> runs the command as if started in <dir>, as git -C does, so a caller never needs
	// cd <dir> && before it (#642). Chdir rather than a cwd value: later os.Getwd calls (pickup's and the
	// hook's nested-state notice) must see the same folder.
	if len(args) > 0 && args[0] == "-C" {
		if len(args) < 2 || args[1] == "" {
			fmt.Fprintln(os.Stderr, "ateam: -C needs a directory")
			return 2
		}
		if info, err := os.Stat(args[1]); err != nil || !info.IsDir() {
			fmt.Fprintf(os.Stderr, "ateam: -C %s: not a directory\n", args[1])
			return 2
		}
		if err := os.Chdir(args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "ateam: -C %s: %v\n", args[1], err)
			return 2
		}
		args = args[2:]
	}
	if len(args) == 0 || isHelp(args[0]) {
		printUsage()
		return 0
	}

	cwd, err := os.Getwd()
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam: %v\n", err)
		return 1
	}
	cwd = findRepoRoot(cwd)

	cmd := args[0]
	subArgs := args[1:]

	switch cmd {
	case "review":
		return runReview(cwd, subArgs)
	case "hook":
		return runHook(cwd, subArgs)
	case "mcp":
		if len(subArgs) > 0 && isHelp(subArgs[0]) {
			fmt.Println("Usage: ateam mcp\n  Serve the 2-tool MCP server (ateam_state, ateam_task) over stdio.")
			return 0
		}
		return runMCP(cwd)
	case "state":
		return runState(cwd, subArgs)
	case "task":
		return runTask(cwd, subArgs)
	case "init":
		return runInit(cwd, subArgs)
	case "doctor":
		return runDoctor(cwd, subArgs)
	case "test-spec":
		return runTestSpec(cwd, subArgs)
	case "mutate":
		return runMutate(cwd, subArgs)
	case "serve":
		return runServe(cwd, subArgs)
	case "stats":
		return runStats(cwd, subArgs)
	case "version", "--version", "-v":
		if len(subArgs) > 0 && isHelp(subArgs[0]) {
			fmt.Println("Usage: ateam version [--json]\n  Print the release and build commit; --json prints them as JSON.")
			return 0
		}
		if len(subArgs) == 1 && subArgs[0] == "--json" {
			printJSON(state.ReadVersionInfo())
			return 0
		}
		fmt.Println(state.VersionString())
		return 0
	default:
		fmt.Fprintf(os.Stderr, "ateam: unknown command %q\n", cmd)
		printUsage()
		return 1
	}
}

func printUsage() {
	fmt.Println(`ateam - Universal Agentic Harness CLI, MCP Server & PM Board

Usage:
  ateam [-C <dir>] <command> [flags]

  -C <dir>            Run as if started in <dir> (like git -C), so no cd <dir> && is needed

Commands:
  hook [--event <ev>] [--agent <agent>]
                      Execute <10ms normalized lifecycle hook (session-start, before-prompt, pre-compact, turn-end; agent claude, codex, gemini, agy)
  mcp                 Start the 2-tool stdio MCP server (<300 schema tokens)
  state <subcmd>      Inspect or mutate repo state (status, board, pickup, next, queue-check, handoff, read-handoff, prune, holds, debt, spec-queue, spec-check, sync, mode, writer)
  task [list | [run] <name> [args]]
                      List or execute standardized Taskfile.yml targets
  init [flags]        Bootstrap repo with .agents, .claude, .codex, .gemini, openspec, and optional GitHub/Gitea labels
  review <subcmd>     Independent review: setup, route, check, compare, gate, request, notify, whole
  doctor [--check] [--models]  Verify multi-agent parity, MCP schema token budget, hook latency and the model table; only --check exits 1 on a violation (--models asks providers)
  test-spec [--base <ref>]  Check Go, Vitest, and Rust test-to-spec citations (--base: only tests changed since <ref>)
  mutate [flags]      Run non-destructive Go -overlay mutation check (-pkg, -test, -file, -mutant, -expect/-expect-text)
  serve [flags]       Start embedded SvelteKit PM Board HTTP server (default 127.0.0.1:8420)
  stats               Roll up the engagement cost-accounting record per session as one JSON object (reads metrics/*.jsonl, writes nothing)
  version [--json]    Print the release and build commit (also --version, -v)

Run ateam <command> --help for a command's flags.`)
}

// isHelp reports whether arg asks for usage: -h, --help or help (#468).
func isHelp(arg string) bool {
	return arg == "-h" || arg == "--help" || arg == "help"
}

// parseFlags parses args into fs, treating help as the first argument like -h:
// it prints fs's usage and returns flag.ErrHelp (#468).
func parseFlags(fs *flag.FlagSet, args []string) error {
	if len(args) > 0 && args[0] == "help" {
		fs.Usage()
		return flag.ErrHelp
	}
	return fs.Parse(args)
}

// parseExit is the exit code for a parse error: 0 for a help request, code
// otherwise (#468).
func parseExit(err error, code int) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return code
}

func runHook(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("hook", flag.ContinueOnError)
	evFlag := fs.String("event", "", "normalized hook event name")
	agFlag := fs.String("agent", "", "agent name (claude, codex, gemini, agy)")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 1)
	}
	ev := *evFlag
	if ev == "" && fs.NArg() > 0 {
		ev = fs.Arg(0)
	}
	out, err := hook.HandleWithAgent(repoRoot, ev, *agFlag, os.Stdin)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam hook: %v\n", err)
		return 1
	}
	if out.HasPayload() {
		_ = json.NewEncoder(os.Stdout).Encode(out)
	}
	return 0
}

func runMCP(repoRoot string) int {
	if err := mcpserver.Serve(context.Background(), repoRoot, os.Stdin, os.Stdout); err != nil {
		fmt.Fprintf(os.Stderr, "ateam mcp: %v\n", err)
		return 1
	}
	return 0
}

func runState(repoRoot string, args []string) int {
	sub := "status"
	if len(args) > 0 {
		sub = args[0]
	}
	// Subcommands with a flag set print their own flags through parseFlags;
	// the rest print this usage, before any state read (#468).
	if isHelp(sub) || (len(args) > 1 && isHelp(args[1]) && !stateFlagSubcommands[sub]) {
		fmt.Print(stateUsage)
		return 0
	}
	switch sub {
	case "spec-queue", "spec_queue":
		return runSpecQueue(repoRoot)
	case "spec-check", "spec_check":
		return runSpecCheck(repoRoot, args[1:])
	case "holds":
		return runStateHolds(repoRoot)
	case "debt":
		return runStateDebt(repoRoot)
	case "handoff":
		return runStateHandoff(repoRoot, args[1:])
	case "mode":
		return runStateMode(repoRoot, args[1:])
	case "sync":
		return runStateSync(repoRoot, args[1:])
	case "pickup":
		return runStatePickup(repoRoot, args[1:])
	case "next":
		return runStateNext(repoRoot, args[1:])
	case "queue-check", "queue_check":
		return runStateQueueCheck(repoRoot)
	case "read-handoff":
		return runStateReadHandoff(repoRoot, args[1:])
	case "prune":
		return runStatePrune(repoRoot, args[1:])
	case "status":
		return runStateSnapshot(repoRoot, sub)
	case "board":
		return runStateBoard(repoRoot, args[1:])
	case "writer":
		return runStateWriter(repoRoot, args[1:])
	default:
		fmt.Fprintf(os.Stderr, "ateam state: unknown subcommand %q; run 'ateam state --help' for subcommands\n", sub)
		return 1
	}
}

// stateFlagSubcommands are the state subcommands that parse flags.
var stateFlagSubcommands = map[string]bool{"spec-check": true, "spec_check": true, "handoff": true, "sync": true, "pickup": true,
	"next": true, "prune": true, "board": true, "writer": true}

const stateUsage = `Usage:
  ateam state [subcommand] [flags]

Subcommands:
  status       Refresh state and print it as JSON (default)
  board        Refresh state with a forge sync and print the PM board as JSON (--scope open|done|all, --limit, --after)
  pickup       Refresh state and print the pickup summary (--agent, --session)
  next         Sync and print the next issue in milestone order, why earlier ones were skipped, and unplaced issues (--milestone <title>)
  queue-check  Sync and list queue findings: stale blockers and decision labels, unplaced issues, overloaded or finished milestones, After: lines naming no open milestone
  handoff      Record the five-field handoff checkpoint (see ateam state handoff -h)
  read-handoff <agent>@<branch>
               Print another slot's handoff without changing state
  prune        Remove your clean, merged worktrees and their branches (--dry-run, --agent, --force)
  holds        List unticked Hold: items as JSON
  debt         List // shortcut: comments as JSON
  spec-queue   Show in-flight OpenSpec changes with their holds and caveats
  spec-check   Validate OpenSpec changes, fail on a Hold: outside every task, and on a design_paths change without a design.md ([--base <ref>])
  sync         Sync issues and PRs from the configured forges (--forge github|gitea)
  mode [mode]  Show or set the Ponytail mode (on|off)
  writer --json
               Print the writer state (none, live, stale, unknown) and lease as JSON
`

func runSpecQueue(repoRoot string) int {
	changes, err := state.ScanOpenSpecQueue(repoRoot)
	if err != nil {
		fmt.Fprintln(os.Stderr, err.Error())
		return 2
	}
	out, _ := state.FormatOpenSpecQueue(changes)
	fmt.Print(out)
	return 0
}

func runSpecCheck(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("spec-check", flag.ContinueOnError)
	base := fs.String("base", "", "diff design_paths and newly archived tasks.md files against the merge base of this ref and HEAD (default: origin's default branch)")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 2)
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "ateam state spec-check: unexpected argument; usage: ateam state spec-check [--base <ref>]")
		return 2
	}
	out, code, err := state.RunSpecCheck(context.Background(), repoRoot, *base)
	if code == 2 {
		fmt.Fprintln(os.Stderr, err.Error())
		return 2
	}
	if code != 0 || err != nil {
		if out != "" {
			fmt.Fprint(os.Stderr, out)
		} else if err != nil {
			fmt.Fprintln(os.Stderr, err.Error())
		}
		return 1
	}
	fmt.Print(out)
	return 0
}

func runStateHolds(repoRoot string) int {
	holds, err := state.ScanHolds(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state holds: %v\n", err)
		return 1
	}
	printJSON(holds)
	return 0
}

func runStateDebt(repoRoot string) int {
	items, err := state.ScanShortcuts(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state debt: %v\n", err)
		return 1
	}
	printJSON(items)
	for _, it := range items {
		if it.RevisitTrigger == "not specified" {
			fmt.Fprintf(os.Stderr, "ateam state debt: warning: %s:%d: shortcut has no revisit trigger; write \"<the limit>, <when to upgrade>\"\n", it.File, it.Line)
		}
	}
	return 0
}

func runStatePickup(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("state pickup", flag.ContinueOnError)
	agent := fs.String("agent", "", "optional agent identifier (claude, codex, gemini, agy)")
	session := fs.String("session", "", "optional session identifier")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 1)
	}
	st, err := state.RefreshWithBestEffortSync(context.Background(), repoRoot, 30*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state pickup: %v\n", err)
		return 1
	}
	st.CurrentSessionID = state.ResolveActiveSessionID(repoRoot, *session)
	st.CurrentAgent = state.ResolveActiveAgentForSession(repoRoot, *agent, st.CurrentSessionID, st.Git.Branch, st.Writer)
	state.ReconcilePickup(repoRoot, st, *agent, st.CurrentSessionID)
	fmt.Println(state.BuildPickupSummary(st))
	if cwd, err := os.Getwd(); err == nil {
		fmt.Print(state.NestedStateNotice(cwd, repoRoot))
	}
	return 0
}

func runStateWriter(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("state writer", flag.ContinueOnError)
	asJSON := fs.Bool("json", false, "print the writer lease as JSON (required)")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 2)
	}
	if !*asJSON || fs.NArg() > 0 {
		fmt.Fprintln(os.Stderr, "usage: ateam state writer --json")
		return 2
	}
	printJSON(state.ReadWriterStatus(repoRoot))
	return 0
}

// fullSHARe matches a full SHA-1 or SHA-256 commit id, so an --only head cannot match by prefix.
var fullSHARe = regexp.MustCompile(`^(?:[0-9a-fA-F]{40}|[0-9a-fA-F]{64})$`)

// addPruneOnly adds one --only <name>@<full head sha> to only. The name is split at the last @, since a branch
// may contain one, and an abbreviated or missing sha is refused so the bound cannot widen to a later commit.
func addPruneOnly(only map[string]string, v string) (map[string]string, error) {
	at := strings.LastIndex(v, "@")
	if at <= 0 || !fullSHARe.MatchString(v[at+1:]) {
		return only, fmt.Errorf("want <name>@<full head sha>, got %q", v)
	}
	if only == nil {
		only = map[string]string{}
	}
	only[v[:at]] = strings.ToLower(v[at+1:])
	return only, nil
}

// runStatePrune removes the caller's finished worktrees and their branches, listing every other worktree with the reason it was kept (#229).
func runStatePrune(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("state prune", flag.ContinueOnError)
	agent := fs.String("agent", "", "agent whose worktrees to prune (default: the resolved caller)")
	dryRun := fs.Bool("dry-run", false, "print what would be removed without changing anything")
	force := fs.Bool("force", false, "also remove a finished coordinator worktree, or one another session handed off in the last 30m or whose lease's process is proven exited within its TTL")
	var only map[string]string
	fs.Func("only", "remove only this <name>@<full head sha> from an approved dry run (repeatable)", func(v string) error {
		var err error
		only, err = addPruneOnly(only, v)
		return err
	})
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 2)
	}
	ctx := context.Background()
	st, err := state.RefreshWithBestEffortSync(ctx, repoRoot, 30*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state prune: %v\n", err)
		return 1
	}
	st.ReconcileWorktrees()
	// The caller's own lease or handoff in a finished worktree must not keep it (#263).
	st.CurrentSessionID = state.ResolveActiveSessionID(repoRoot, "")
	who := state.ResolveActiveAgentForSession(repoRoot, *agent, st.CurrentSessionID, st.Git.Branch, st.Writer)
	if who == "" {
		fmt.Fprintln(os.Stderr, "ateam state prune: cannot resolve the caller's agent; pass --agent")
		return 2
	}
	failed := state.Prune(ctx, repoRoot, st, who, *dryRun, *force, only, os.Stdout)
	if !*dryRun {
		// Refresh so the cache no longer lists the removed worktrees.
		if _, err := state.Refresh(ctx, repoRoot, false); err != nil {
			fmt.Fprintf(os.Stderr, "ateam state prune: refresh: %v\n", err)
			failed = true
		}
	}
	if failed {
		return 1
	}
	return 0
}

// runStateReadHandoff prints one slot's five fields; it never refreshes, syncs, or writes state (#196).
func runStateReadHandoff(repoRoot string, args []string) int {
	if len(args) != 1 {
		fmt.Fprintln(os.Stderr, "usage: ateam state read-handoff <agent>@<branch>")
		return 2
	}
	out, err := state.ReadHandoff(repoRoot, args[0])
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state read-handoff: %v\n", err)
		return 1
	}
	fmt.Print(out)
	return 0
}

func runStateHandoff(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("state handoff", flag.ContinueOnError)
	goal := fs.String("goal", "", "1-sentence goal")
	addresses := fs.String("addresses", "", "issues/PRs/files in play")
	constraints := fs.String("constraints", "", "constraints or active holds")
	doneWhen := fs.String("done-when", "", "definition of done")
	checks := fs.String("checks", "task verify", "checks to run")
	agent := fs.String("agent", "", "optional agent identifier (claude, codex, gemini, agy)")
	session := fs.String("session", "", "optional session identifier")
	noPost := fs.Bool("no-post", false, "skip posting handoff comment to open PR on forge")
	force := fs.Bool("force", false, "replace a fresh handoff another session holds in this agent@branch slot")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 1)
	}
	if strings.TrimSpace(*goal) == "" {
		fmt.Fprintln(os.Stderr, "ateam state handoff: --goal is required")
		return 1
	}
	st, err := state.Refresh(context.Background(), repoRoot, false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state handoff: %v\n", err)
		return 1
	}
	sessionID := state.ResolveActiveSessionID(repoRoot, *session)
	agentName := state.ResolveActiveAgentForSession(repoRoot, *agent, sessionID, st.Git.Branch, st.Writer)
	ho := state.Handoff{
		Goal:          *goal,
		Addresses:     *addresses,
		Constraints:   *constraints,
		DoneWhen:      *doneWhen,
		ChecksToRun:   *checks,
		Agent:         agentName,
		SessionID:     sessionID,
		Branch:        st.Git.Branch,
		CheckpointSHA: st.Git.HeadSHA,
		Dirty:         st.Git.Dirty,
		UpdatedAt:     time.Now().UTC(),
	}
	if strings.TrimSpace(ho.Addresses) == "" {
		ho.Addresses = fmt.Sprintf("branch %s, SHA %s", st.Git.Branch, st.Git.HeadSHA)
	}
	// A foreign or identity-less writer lease stays in place silently (#265).
	if _, err := state.SaveHandoffReleasingLease(repoRoot, ho, *force, sessionID, func(cur *state.State) {
		cur.CurrentAgent = agentName
	}); err != nil {
		fmt.Fprintf(os.Stderr, "ateam state handoff: %v\n", err)
		var held *state.HandoffSlotHeldError
		if errors.As(err, &held) {
			return 2
		}
		return 1
	}
	if strings.TrimSpace(ho.SessionID) == "" {
		fmt.Fprintf(os.Stderr, "ateam state handoff: warning: %s\n", state.HandoffNoSessionWarning(ho))
	}
	prompt := state.FormatFiveFieldPrompt(ho)
	if !*noPost && st.Forge.Provider != state.ForgeLocal {
		ctx := context.Background()
		post, err := state.PostPRHandoffComment(ctx, repoRoot, st.Forge, ho.Branch, prompt)
		if errors.Is(err, state.ErrPostUncertain) {
			fmt.Fprintf(os.Stderr, "ateam state handoff: forge PR comment uncertain: %v; rerun ateam state handoff to post it once\n", err)
		} else if err != nil {
			fmt.Fprintf(os.Stderr, "ateam state handoff: forge PR comment skipped: %v\n", err)
		} else if post.Existing {
			fmt.Fprintf(os.Stderr, "ateam state handoff: forge PR comment posted (already on PR)\n")
		}
		if err == nil && state.CommitStatusesEnabled(repoRoot) && post.HeadSHA != "" {
			// A status error is one warning line and never changes the exit code (#302).
			if _, err := state.HandoffCommitStatuses(ctx, repoRoot, st, post, ho); err != nil {
				fmt.Fprintf(os.Stderr, "ateam state handoff: warning: commit statuses: %v\n", err)
			}
		}
	}
	fmt.Print(prompt)
	return 0
}

func runStateMode(repoRoot string, args []string) int {
	if len(args) > 0 {
		mode, ok := state.NormalizeMode(args[0])
		if !ok {
			fmt.Fprintf(os.Stderr, "ateam state mode: invalid mode %q\n", args[0])
			return 1
		}
		st, err := state.Update(repoRoot, func(cur *state.State) error {
			cur.Mode = mode
			return nil
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "ateam state mode: %v\n", err)
			return 1
		}
		printJSON(map[string]string{"mode": string(st.Mode)})
		return 0
	}
	st, err := state.Load(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state mode: %v\n", err)
		return 1
	}
	printJSON(map[string]string{"mode": string(st.Mode)})
	return 0
}

func runStateSync(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("state sync", flag.ContinueOnError)
	forge := fs.String("forge", "", "optional forge override (github or gitea)")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 1)
	}
	p := state.ForgeProvider(strings.ToLower(strings.TrimSpace(*forge)))
	// An unknown name would sync nothing, write its own milestone entry and exit 0 (#621).
	if *forge != "" && p != state.ForgeGitHub && p != state.ForgeGitea {
		fmt.Fprintf(os.Stderr, "ateam state sync: unknown --forge %q: want github or gitea\n", *forge)
		return 2
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	res, err := state.Sync(ctx, repoRoot, p)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state sync: %v\n", err)
		return 1
	}
	if res.StatusWarning != "" {
		// A status error is one warning line and never changes the exit code (#302).
		fmt.Fprintf(os.Stderr, "ateam state sync: %s\n", res.StatusWarning)
	}
	printJSON(res)
	return 0
}

func runStateSnapshot(repoRoot, sub string) int {
	st, err := state.Refresh(context.Background(), repoRoot, false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state %s: %v\n", sub, err)
		return 1
	}
	// next and queue are computed, never cached, so the status JSON gains them without a field in .ateam/state.json
	// (#418, #416).
	printJSON(struct {
		*state.State
		Next  state.NextResult  `json:"next"`
		Queue state.QueueResult `json:"queue"`
	}{st, st.ComputeNext(), st.ComputeQueue()})
	return 0
}

// runStateNext exits 1 when there is no synced forge data to compute from, or when --milestone names no open
// milestone ("no such milestone") or several ("ambiguous milestone", #577); any other "none" with a reason is a result.
// An argument it does not define exits 2 before any sync, so a typo never prints the unscoped answer (#543 D2).
func runStateNext(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("state next", flag.ContinueOnError)
	milestone := fs.String("milestone", "", "name the next issue in the milestone with this title (case-insensitive), or the one title starting with it and a space, ignoring After: lines")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 2)
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "ateam state next: unexpected argument %q\n", fs.Arg(0))
		fs.Usage()
		return 2
	}
	st, err := state.RefreshWithBestEffortSync(context.Background(), repoRoot, 30*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state next: %v\n", err)
		return 1
	}
	res := st.ComputeNextIn(*milestone)
	fmt.Print(res.Format())
	if msg := strings.TrimSpace(st.BoardSyncError); msg != "" {
		fmt.Fprintf(os.Stderr, "WARNING: forge sync failed, computed from the cache: %s\n", msg)
	}
	if res.Failed() {
		return 1
	}
	return 0
}

// runStateQueueCheck exits 0 with or without findings, so a host workflow can tell findings from a missing sync,
// which exits 1.
func runStateQueueCheck(repoRoot string) int {
	st, err := state.RefreshWithBestEffortSync(context.Background(), repoRoot, 30*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state queue-check: %v\n", err)
		return 1
	}
	res := st.ComputeQueue()
	fmt.Print(res.Format())
	if msg := strings.TrimSpace(st.BoardSyncError); msg != "" {
		fmt.Fprintf(os.Stderr, "WARNING: forge sync failed, computed from the cache: %s\n", msg)
	}
	if res.Unavailable == state.NextNotSynced {
		return 1
	}
	return 0
}

func runStateBoard(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("state board", flag.ContinueOnError)
	var q state.BoardQuery
	fs.StringVar(&q.Scope, "scope", state.BoardScopeAll, "cards to return: open, done, or all")
	fs.IntVar(&q.Limit, "limit", 0, "maximum cards per page (0: no limit)")
	fs.StringVar(&q.After, "after", "", "next_after cursor from a previous page")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 1)
	}
	st, err := state.RefreshWithBestEffortSync(context.Background(), repoRoot, 30*time.Second)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state board: %v\n", err)
		return 1
	}
	snap, err := st.BoardView(q)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam state board: %v\n", err)
		return 1
	}
	printJSON(snap)
	return 0
}

func runTask(repoRoot string, args []string) int {
	// Help is the subcommand's first argument, which follows the list or run
	// selector when one is given, so neither lists nor runs a target (#468).
	selected := len(args) > 1 && (args[0] == "list" || args[0] == "run")
	if (len(args) > 0 && isHelp(args[0])) || (selected && isHelp(args[1])) {
		fmt.Println("Usage: ateam task [list | [run] <name> [args...]]\n  With no argument or list, print the Taskfile.yml targets as JSON; otherwise run the named target.")
		return 0
	}
	if len(args) == 0 || args[0] == "list" {
		targets, err := taskrunner.ListTargets(context.Background(), repoRoot)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ateam task list: %v\n", err)
			return 1
		}
		printJSON(targets)
		return 0
	}
	target := args[0]
	extra := args[1:]
	if target == "run" && len(args) > 1 {
		target = args[1]
		extra = args[2:]
	}
	out, err := taskrunner.Run(context.Background(), repoRoot, target, extra)
	fmt.Print(out)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam task run %s: %v\n", target, err)
		return 1
	}
	return 0
}

func runInit(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	dir := fs.String("dir", repoRoot, "target directory to bootstrap")
	force := fs.Bool("force", false, "overwrite harness documents/adapters; preserve existing client configuration")
	ghLabels := fs.Bool("github", false, "bootstrap canonical labels on GitHub via gh")
	giteaLabels := fs.Bool("gitea", false, "bootstrap canonical labels on Gitea")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 1)
	}
	// A positional path would otherwise be ignored and the current directory bootstrapped instead (#679).
	if fs.NArg() > 0 {
		fmt.Fprintf(os.Stderr, "ateam init: unexpected argument %q; to bootstrap another directory use --dir <path>\n", fs.Arg(0))
		fs.Usage()
		return 2
	}
	forgeOverride := ""
	if *ghLabels {
		forgeOverride = "github"
	} else if *giteaLabels {
		forgeOverride = "gitea"
	}
	res, err := bootstrap.InitRepo(context.Background(), *dir, bootstrap.Options{
		Force:          *force,
		BootstrapForge: *ghLabels || *giteaLabels,
		ForgeOverride:  forgeOverride,
	})
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam init: %v\n", err)
		if len(res.BackedUp) > 0 {
			fmt.Fprintf(os.Stderr, "ateam init: backed up before failing: %s\n", strings.Join(res.BackedUp, ", "))
		}
		return 1
	}
	for _, w := range res.Warnings {
		fmt.Fprintf(os.Stderr, "ateam init: warning: %s\n", w)
	}
	printJSON(map[string]any{"dir": *dir, "written": res.Written, "backed_up": res.BackedUp, "next_steps": "Existing client configuration is preserved, even with --force; each replaced file that differed from its template was copied first and is listed under backed_up. Run ateam doctor --check and follow https://github.com/C360Studio/ateam/blob/main/docs/mcp.md to merge missing registration and verify client discovery. Codex runs project hooks only after you run codex in the main checkout and approve them, which covers its worktrees; each separate clone needs its own approval, and ateam doctor warns until you do."})
	return 0
}

const (
	hookLatencyBudgetUs = 10000
	hookLatencyMaxUs    = 100000
)

// hookLatencyFindings maps a measured hook latency to a doctor warning (above the target budget) and a --check
// violation (above the hard ceiling); empty strings mean no finding.
func hookLatencyFindings(hookUs int64) (warning, violation string) {
	if hookUs > hookLatencyBudgetUs {
		warning = fmt.Sprintf("hook latency %d us exceeds <%dms (%d us) target budget", hookUs, hookLatencyBudgetUs/1000, hookLatencyBudgetUs)
	}
	if hookUs > hookLatencyMaxUs {
		violation = fmt.Sprintf("hook latency %d us exceeded %d us hard ceiling (target budget <%d us)", hookUs, hookLatencyMaxUs, hookLatencyBudgetUs)
	}
	return warning, violation
}

func runDoctor(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	check := fs.Bool("check", false, "exit 1 if any parity check fails; without it doctor reports and exits 0")
	models := fs.Bool("models", false, "also ask each provider with a key in the environment which models it serves (cached 24h) and read recent merged PRs' model lines")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 1)
	}
	violations := bootstrap.CheckParity(repoRoot)
	violations = append(violations, bootstrap.CheckVerifyTarget(context.Background(), repoRoot)...)
	tokens, bytesLen, _ := mcpserver.EstimateSchemaTokens()
	if tokens >= mcpserver.MaxSchemaTokens {
		violations = append(violations, fmt.Sprintf("MCP schema budget exceeded: %d tokens >= %d", tokens, mcpserver.MaxSchemaTokens))
	}
	_, _ = hook.Probe(repoRoot, "session-start")
	var hookUs int64
	for i := 0; i < 3; i++ {
		t0 := time.Now()
		_, _ = hook.Probe(repoRoot, "session-start")
		d := time.Since(t0).Microseconds()
		if i == 0 || d < hookUs {
			hookUs = d
		}
	}
	_, fullRev, _ := state.BuildRevision()
	_, headSHA := state.ReadFastGitHead(repoRoot)
	buildProvenance, warnings := bootstrap.BuildProvenanceStatus(context.Background(), repoRoot, fullRev, headSHA, bootstrap.RunningBinaryPath())
	warnings = append(warnings, bootstrap.CheckUnarchivedOpenSpecChanges(repoRoot)...)
	warnings = append(warnings, bootstrap.CheckMergeMethodDocs(repoRoot)...)
	warnings = append(warnings, bootstrap.CheckReferenceTiers(repoRoot)...)
	warnings = append(warnings, bootstrap.CheckHostConfigModels(repoRoot)...)
	warnings = append(warnings, bootstrap.CheckRelativeCommandPaths(repoRoot)...)
	warnings = append(warnings, checkHostManifests(repoRoot)...)
	latencyWarning, latencyViolation := hookLatencyFindings(hookUs)
	if latencyWarning != "" {
		warnings = append(warnings, latencyWarning)
	}
	if latencyViolation != "" {
		violations = append(violations, latencyViolation)
	}
	servePIDs, procWarnings := bootstrap.InspectRunningServeProcesses(context.Background())
	warnings = append(warnings, procWarnings...)
	mcpProcs, mcpWarnings := bootstrap.InspectRunningMCPProcesses(context.Background(), repoRoot, headSHA)
	warnings = append(warnings, mcpWarnings...)
	diskBuild, diskWarnings := bootstrap.DiskBuildStatus(context.Background(), repoRoot)
	warnings = append(warnings, diskWarnings...)
	hookBinary, hookBinaryWarnings := bootstrap.HookBinaryStatus(context.Background(), repoRoot, diskBuild)
	warnings = append(warnings, hookBinaryWarnings...)
	pin, pinViolations, pinWarnings := bootstrap.PinStatus(repoRoot, state.ReleaseVersion(), hookBinary)
	violations = append(violations, pinViolations...)
	warnings = append(warnings, pinWarnings...)
	warnings = append(warnings, forgeTokenWarnings()...)
	warnings = append(warnings, statusWriteWarnings(repoRoot)...)
	codexTrust, codexTrustWarnings := bootstrap.CodexHookTrust(repoRoot)
	warnings = append(warnings, codexTrustWarnings...)
	// The queue line is advice from the cache only: doctor runs in task verify on CI, so it makes no forge call and
	// never turns a finding into a violation (#416 design D5).
	queueLine := ""
	if cached, err := state.Load(repoRoot); err == nil {
		queueLine = cached.ComputeQueue().DoctorLine()
	}

	adopterSkills, skillAliases := bootstrap.SkillInventory(repoRoot)

	passed := len(violations) == 0
	if violations == nil {
		violations = []string{} // a passing report prints "violations": [], not null (#621)
	}
	report := map[string]any{
		"passed":                 passed,
		"build_commit":           state.BuildLabel(),
		"build_provenance":       buildProvenance,
		"disk_build":             diskBuild,
		"hook_binary":            hookBinary,
		"head_commit":            headSHA,
		"running_serve_pids":     servePIDs,
		"running_mcp_processes":  mcpProcs,
		"adopter_skills":         adopterSkills,
		"skill_aliases":          skillAliases,
		"hook_sources":           bootstrap.HookSources(repoRoot),
		"codex_hook_trust":       codexTrust,
		"warnings":               warnings,
		"mcp_schema_tokens":      tokens,
		"mcp_connection_checked": false,
		"mcp_schema_bytes":       bytesLen,
		"hook_latency_us":        hookUs,
		"hook_latency_budget_us": hookLatencyBudgetUs,
		"violations":             violations,
	}
	if pin != "" {
		report["pin"] = pin
	}
	if queueLine != "" {
		report["queue"] = queueLine
	}
	if *models {
		status, modelWarnings := doctorModels(repoRoot)
		report["models"] = status
		report["warnings"] = append(warnings, modelWarnings...)
	}
	printJSON(report)
	return doctorExit(passed, *check)
}

// doctorExit is doctor's exit code: plain doctor only reports, and --check
// fails on a violation (#468 D1).
func doctorExit(passed, check bool) int {
	if check && !passed {
		return 1
	}
	return 0
}

func runMutate(repoRoot string, args []string) int {
	opts, err := mutate.ParseArgs(args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam mutate: %v\n", err)
		return 2
	}
	_, code := mutate.Run(context.Background(), repoRoot, opts, os.Stdout, os.Stderr)
	return code
}

func runServe(repoRoot string, args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", "127.0.0.1:8420", "HTTP listen address (default loopback)")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 1)
	}
	srv, err := web.NewServer(repoRoot)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam serve: %v\n", err)
		return 1
	}
	ln, err := net.Listen("tcp", *addr)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam serve: %v\n", err)
		return 1
	}
	announceListen(os.Stdout, os.Stderr, ln.Addr())
	if err := newBoardHTTPServer(srv.Handler()).Serve(ln); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "ateam serve: %v\n", err)
		return 1
	}
	return 0
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

// findRepoRoot returns the nearest ancestor holding .git (a directory, or a file in a linked worktree), so a
// nested AGENTS.md does not give a subdirectory its own state (#621). With no .git above, the nearest AGENTS.md
// directory is the root, else start.
func findRepoRoot(start string) string {
	for _, marker := range []string{".git", "AGENTS.md"} {
		if dir, ok := findAncestorWith(start, marker); ok {
			return dir
		}
	}
	return start
}

func findAncestorWith(start, name string) (string, bool) {
	dir := start
	for {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return dir, true
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return "", false
		}
		dir = parent
	}
}

func runTestSpec(root string, args []string) int {
	fs := flag.NewFlagSet("test-spec", flag.ContinueOnError)
	base := fs.String("base", "", "report missing or malformed citations only for tests changed since the merge base of this ref and HEAD (uncommitted and untracked included)")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 2)
	}
	if fs.NArg() != 0 {
		fmt.Fprintln(os.Stderr, "ateam test-spec: unexpected argument; usage: ateam test-spec [--base <ref>]")
		return 2
	}
	ds, err := testspec.Check(context.Background(), root, *base)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam test-spec: %v\n", err)
		return 2
	}
	if len(ds) > 0 {
		fmt.Fprint(os.Stderr, testspec.Format(ds))
		return 1
	}
	fmt.Println("test-spec: all discovered supported tests have valid citations")
	return 0
}

// runStats prints the engagement cost-accounting rollup: one JSON object with per-session turn counts,
// durations, approvals and handoffs plus totals, read from the repository's tracked metrics/*.jsonl files. It
// writes no file and contacts no forge; a repository with no metrics prints the empty rollup and exits 0.
func runStats(root string, args []string) int {
	fs := flag.NewFlagSet("stats", flag.ContinueOnError)
	fs.Usage = func() {
		fmt.Println(`Usage: ateam stats

Reads the engagement cost-accounting record (the tracked metrics/*.jsonl files under the repository)
and prints one JSON object rolling it up per session: turn counts, durations, approvals and handoffs,
plus totals. Writes no file and contacts no forge; a repository with no metrics prints an empty
rollup and exits 0.

Flags:`)
		fs.PrintDefaults()
	}
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 2)
	}
	if fs.NArg() != 0 {
		fmt.Fprintf(os.Stderr, "ateam stats: unexpected argument %q\n", fs.Arg(0))
		fs.Usage()
		return 2
	}
	events, err := state.ReadEvents(root)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam stats: %v\n", err)
		return 1
	}
	printJSON(state.RollupMetrics(events))
	return 0
}
