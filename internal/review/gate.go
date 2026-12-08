package review

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/c360studio/ateam/internal/testspec"
)

// The merge check (openspec spec harness, "Merge gate and CI workflow
// enforcement"), ported from scripts/merge-check.sh, which now only runs
// `ateam review gate`. It reads the forge when it runs, so a re-run sees the
// state of that moment.
//
//  1. The rules in force on main must require the Required check, or each of
//     GateOptions.Checks when set, with the up-to-date setting on (GitHub: an
//     active ruleset with strict_required_status_checks_policy; Gitea: branch
//     protection with the status check CI / Required (pull_request) and
//     block_on_outdated_branch, the latter printed strict=unverified when the
//     token cannot read the rule).
//  2. On a pull-request run, a non-draft code pull request needs one
//     implemented-by: and one reviewed-by: line, a reviewer not weaker than every
//     implementer once .agents/review-policy.json exists, and a review record
//     comment naming one PR commit with no later content commit.
//  3. On a pull-request run, while an issue labelled class:flake is open, fail
//     unless this pull request closes every open one. There is no waiver.
//
// A read that fails, or an answer that is not the shape asked for, exits 2
// naming the read; it is never taken as "no known flake" or "no finding".

// GateOptions carries what the merge check reads outside the forge.
type GateOptions struct {
	// PR is the pull request number exactly as given; Gate validates it.
	PR string
	// Actions is GITHUB_ACTIONS=true (Gitea Actions sets it too); only then is
	// Event read.
	Actions bool
	// Event is GITHUB_EVENT_NAME: pull_request, push, or pull_request_target
	// (GitHub only, #402).
	Event string
	// PolicyPath is .agents/review-policy.json of the checkout being judged from.
	PolicyPath string
	// Checks are the status-check contexts the rules on main must each require
	// (ATEAM_REQUIRED_CHECKS); empty is the forge's one aggregate, Required on
	// GitHub and giteaRequired on Gitea (#255).
	Checks []string
	// Awaiting runs only the awaiting probe (#262) instead of the merge check:
	// it prints awaiting=true when the pull request is a code pull request
	// with no reviewed-by: line and no successful Merge check at its head,
	// else awaiting=false, and exits 0 either way.
	Awaiting bool
	// Head is the head commit of the event that started the run (the
	// workflows pass pull_request.head.sha); empty on a hand run. When set, the
	// pull request is judged only once the forge reports that head (#593).
	Head string
}

const (
	gateLabel     = "class:flake"
	gateLimit     = 100
	gatePolicy    = ".agents/review-policy.json"
	gateHeading   = "### Independent Cross-Agent Review"
	giteaRequired = "CI / Required (pull_request)"
	// The merge-check job's result as each forge names it (merge-check.yml):
	// a GitHub check run, a Gitea commit status context.
	gateMergeCheck    = "Merge check"
	giteaMergeContext = "Merge check / Merge check (pull_request)"
)

// gateExit ends the run with its own status and line (a FAIL or a usage stop).
type gateExit struct {
	code int
	msg  string
}

func (e *gateExit) Error() string { return e.msg }

func gateDie(format string, a ...any) error {
	return &gateExit{code: 1, msg: fmt.Sprintf(format, a...)}
}

// errCommitFilesUnproven is the Gitea answer for a commit after the review
// record: no file list is trusted there until a live run shows it is complete
// (owner ruling 5 on #143), so every such commit needs a new review.
var errCommitFilesUnproven = errors.New("commit file lists are not proven complete on this forge")

type gatePull struct {
	Bot          bool
	Body         string
	Head         string
	ChangedFiles int
	// Base is the branch the pull request targets; Default is the repository's
	// default branch, both from the pull request read (#604, #603).
	Base, Default string
	// Commits is GitHub's count; Gitea reports its count with the commit list.
	Commits int
}

type gateFile struct{ Name, Previous string }

type gateCommit struct {
	SHA     string
	Parents int
	Message string
	Files   []gateFile
}

type gateIssue struct {
	Number int
	URL    string
	Title  string
}

// gateSource is one forge's reads. Every list it returns is complete or an
// error; an error is "unavailable" (exit 2) unless it is a *gateExit.
type gateSource interface {
	// upToDate prints the rule lines and reports whether the up-to-date rule
	// holds on branch with every check in checks required; empty checks is the
	// forge default.
	upToDate(ctx context.Context, out io.Writer, branch string, checks []string) (bool, error)
	pullRequest(ctx context.Context, pr int) (gatePull, error)
	files(ctx context.Context, pr int) ([]gateFile, error)
	// commits returns the PR's commits oldest first and the count the forge reports.
	commits(ctx context.Context, pr int, pull gatePull) ([]gateCommit, int, error)
	comments(ctx context.Context, pr int) ([]string, error)
	commit(ctx context.Context, pr int, sha string) (gateCommit, error)
	labelExists(ctx context.Context, label string) (bool, error)
	openIssues(ctx context.Context, label string) ([]gateIssue, error)
	// closingRefs returns the URLs of the issues the pull request closes; only
	// those among open are needed.
	closingRefs(ctx context.Context, pr int, open []gateIssue) ([]string, error)
	// fileAt returns path's content at ref, or nil when the forge answers 404.
	fileAt(ctx context.Context, path, ref string) ([]byte, error)
	// headPassed reports whether the latest merge-check result at sha, matched
	// by exact name, succeeded; none, pending, or failed is false.
	headPassed(ctx context.Context, sha string) (bool, error)
}

// Gate runs the merge check against cfg's forge and returns the exit status:
// 0 pass, 1 fail, 2 unavailable.
func Gate(ctx context.Context, out io.Writer, cfg ForgeConfig, opts GateOptions) int {
	src, err := gateSourceFor(cfg)
	if err != nil {
		fmt.Fprintf(out, "merge-check: unavailable: %v\n", err)
		return 2
	}
	if opts.PolicyPath == "" {
		opts.PolicyPath = gatePolicy
	}
	actions := "GitHub Actions"
	if cfg.Provider == "gitea" {
		actions = "Gitea Actions"
	}
	g := &gateRun{out: out, src: src, opts: opts, actions: actions}
	err = g.run(ctx)
	var exit *gateExit
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		fmt.Fprintln(out, "merge-check: "+exit.msg)
		return exit.code
	default:
		fmt.Fprintln(out, "merge-check: unavailable: "+err.Error())
		return 2
	}
}

// gateRetryWaits is the pause before each new attempt of a failed forge read:
// four attempts, about a minute in all, inside the jobs' 5-minute timeout. On
// 2026-11-27 GitHub answered the pull request files read with HTTP 500 under
// load, and one such answer made the whole run unavailable (#441). Tests set
// it to zero waits.
var gateRetryWaits = []time.Duration{5 * time.Second, 15 * time.Second, 40 * time.Second}

// gateRetry runs read until it succeeds, transient says its error is an
// answer rather than a fault, the waits run out, or ctx ends, and returns the
// last error. It never turns a failure into a success: the caller still
// reports the last error as unavailable.
func gateRetry(ctx context.Context, read func() error, transient func(error) bool) error {
	err := read()
	for _, wait := range gateRetryWaits {
		if err == nil || !transient(err) {
			return err
		}
		t := time.NewTimer(wait)
		select {
		case <-ctx.Done():
			t.Stop()
			return err
		case <-t.C:
		}
		err = read()
	}
	return err
}

func gateSourceFor(cfg ForgeConfig) (gateSource, error) {
	switch cfg.Provider {
	case "github":
		return ghSource{}, nil
	case "gitea":
		root, err := forgeRoot(cfg)
		if err != nil {
			return nil, err
		}
		return &giteaSource{cfg: cfg, root: root}, nil
	}
	return nil, fmt.Errorf("unsupported forge %q", cfg.Provider)
}

// ReadPullBody reads a pull request's description and head commit through the
// merge check's forge reads (#295).
func ReadPullBody(ctx context.Context, cfg ForgeConfig, pr int) (body, head string, err error) {
	src, err := gateSourceFor(cfg)
	if err != nil {
		return "", "", err
	}
	pull, err := src.pullRequest(ctx, pr)
	if err != nil {
		return "", "", err
	}
	return pull.Body, pull.Head, nil
}

// Implementers reads the implementing runs from every group on a pull request
// description's one implemented-by: line, as the merge check does.
func Implementers(body string) ([]Run, error) {
	var lines []string
	for _, l := range strings.Split(body, "\n") {
		if l = strings.TrimSuffix(l, "\r"); strings.HasPrefix(l, "implemented-by:") {
			lines = append(lines, l)
		}
	}
	if len(lines) != 1 {
		return nil, fmt.Errorf("the description has %d implemented-by: lines; exactly one names the implementing runs", len(lines))
	}
	line := strings.TrimPrefix(lines[0], "implemented-by:")
	specs := gateRuns(line)
	if len(specs) == 0 {
		return nil, fmt.Errorf("the implemented-by: line holds no <agent> (<model>, <effort>) group")
	}
	if missing := gateUngrouped(line); len(missing) > 0 {
		return nil, fmt.Errorf("the implemented-by: line names %s with no (<model>, <effort>) group of its own, or an empty one", strings.Join(missing, " and "))
	}
	runs := make([]Run, 0, len(specs))
	for _, spec := range specs {
		r, err := ParseRunSpec(spec)
		if err != nil {
			return nil, err
		}
		runs = append(runs, r)
	}
	return runs, nil
}

type gateRun struct {
	out      io.Writer
	src      gateSource
	opts     GateOptions
	actions  string // the Actions host named in the run line
	pr       int
	findings int
}

func (g *gateRun) say(format string, a ...any) {
	fmt.Fprintf(g.out, "merge-check: "+format+"\n", a...)
}

func (g *gateRun) finding(what, line string) {
	g.say("review finding: %s; the line to write: %s", what, line)
	g.findings++
}

func (g *gateRun) run(ctx context.Context) error {
	push, err := g.kind()
	if err != nil {
		return err
	}
	if g.opts.Awaiting {
		awaiting := false
		if !push {
			if awaiting, err = g.awaiting(ctx); err != nil {
				return err
			}
		}
		fmt.Fprintf(g.out, "awaiting=%t\n", awaiting)
		return nil
	}
	// shortcut: a push run reads no pull request and judges the branch named main, read the repository's default branch once a push workflow runs the gate.
	branch := "main"
	var pull gatePull
	if !push {
		if pull, err = g.pull(ctx); err != nil {
			return err
		}
		// #604: only the default branch's rules hold the gate, and a pass earned
		// on another base would stand at the head after a retarget.
		if pull.Base != pull.Default {
			return gateDie("pull request #%d targets %s, not the default branch %s; the merge check judges only the default branch", g.pr, pull.Base, pull.Default)
		}
		branch = pull.Default
	}
	failed := false
	ok, err := g.src.upToDate(ctx, g.out, branch, g.opts.Checks)
	if err != nil {
		return err
	}
	if !ok {
		failed = true
	}
	if push {
		return gateFinish(g, failed)
	}
	reviewFailed, err := g.review(ctx, pull)
	if err != nil {
		return err
	}
	return g.flakes(ctx, failed || reviewFailed)
}

func gateFinish(g *gateRun, failed bool) error {
	if failed {
		return gateDie("FAILED")
	}
	g.say("ok")
	return nil
}

// kind reads the run kind and the pull request number, reporting a push run.
func (g *gateRun) kind() (bool, error) {
	how := "outside " + g.actions + "; GITHUB_EVENT_NAME not read"
	if g.opts.Actions {
		switch g.opts.Event {
		case "pull_request":
			how = g.actions + ", pull_request event"
		case "pull_request_target":
			// #402: the base branch's workflow judges the pull request, so a
			// private repository's gate cannot be rewritten by the pull request.
			// Gitea names a status context after the event, and headPassed reads
			// only giteaMergeContext, so the awaiting probe would miss a pass.
			if g.actions == "Gitea Actions" {
				g.say("inside %s on event pull_request_target", g.actions)
				return false, gateDie("pull_request_target is not supported on Gitea: its commit status contexts carry the event, and the merge check reads the (pull_request) contexts; run it on pull_request")
			}
			how = g.actions + ", pull_request_target event"
		case "push":
			g.say("push run (%s, push event); the known-flake check does not apply, the up-to-date rule is checked", g.actions)
			g.say("the review check does not apply to a push run; no pull request is read")
			return true, nil
		case "":
			g.say("inside %s with GITHUB_EVENT_NAME unset", g.actions)
			return false, gateDie("the event is missing")
		default:
			g.say("inside %s on event %s", g.actions, g.opts.Event)
			return false, gateDie("event %s has no rule here; add one before the workflow triggers on it", g.opts.Event)
		}
	}
	pr := g.opts.PR
	shown := pr
	if shown == "" {
		shown = "?"
	}
	g.say("pull-request run for #%s (%s)", shown, how)
	if pr == "" {
		return false, gateDie("a pull request number is required: merge-check.sh <pr-number>")
	}
	n, err := strconv.Atoi(pr)
	if err != nil || pr[0] == '0' || strings.Trim(pr, "0123456789") != "" || n <= 0 {
		return false, gateDie("pull request number '%s' is not a positive integer", pr)
	}
	g.pr = n
	if h := g.opts.Head; h != "" && (len(h) != 40 || strings.Trim(h, "0123456789abcdef") != "") {
		return false, &gateExit{code: 2, msg: fmt.Sprintf("unavailable: the head '%s' is not a full lowercase 40-hex commit sha", h)}
	}
	return false, nil
}

// gateStaleHead is a pull request read whose head is not the event's.
type gateStaleHead struct {
	pr         int
	live, want string
}

func (e *gateStaleHead) Error() string {
	return fmt.Sprintf("pull request #%d is at head %s, not %s, the head this check was started for", e.pr, e.live, e.want)
}

// pull reads the pull request. Right after a push the forge can still report
// the previous head, with its file list and changed_files agreeing with each
// other, so a run started for the new head would judge the old one under the
// new head's check (#593). With an event head, a read at another head is read
// again on gateRetryWaits and then ends the run unavailable.
func (g *gateRun) pull(ctx context.Context) (gatePull, error) {
	var pull gatePull
	err := gateRetry(ctx, func() error {
		var err error
		if pull, err = g.src.pullRequest(ctx, g.pr); err != nil {
			return err
		}
		if g.opts.Head != "" && !strings.EqualFold(pull.Head, g.opts.Head) {
			g.say("pull request #%d is at head %s, not the event head %s", g.pr, pull.Head, g.opts.Head)
			return &gateStaleHead{pr: g.pr, live: pull.Head, want: g.opts.Head}
		}
		return nil
	}, func(err error) bool {
		var stale *gateStaleHead
		return errors.As(err, &stale)
	})
	return pull, err
}

// awaiting reports a pull request not yet judgeable (#262, #359): a code pull
// request whose description has no reviewed-by: line and at whose head no
// successful Merge check stands. A review record does not decide: "record
// posted, line not yet written" and "line removed after an approval at the same
// head" are the same pull-request state, and only a standing pass tells them
// apart. A skipped job is renamed and never replaces that pass, so a standing
// pass is judged by the full merge check, which fails on the missing line.
func (g *gateRun) awaiting(ctx context.Context) (bool, error) {
	pull, err := g.pull(ctx)
	if err != nil {
		return false, err
	}
	files, err := g.src.files(ctx, g.pr)
	if err != nil {
		return false, err
	}
	if len(files) != pull.ChangedFiles {
		return false, fmt.Errorf("the file list of pull request #%d is incomplete: it has %d of %d files", g.pr, len(files), pull.ChangedFiles)
	}
	if len(gateCodeNames(files)) == 0 {
		g.say("pull request #%d is documents only; the merge check judges it", g.pr)
		return false, nil
	}
	for _, l := range strings.Split(pull.Body, "\n") {
		if strings.HasPrefix(strings.TrimSuffix(l, "\r"), "reviewed-by:") {
			g.say("the description has a reviewed-by: line; the merge check judges it")
			return false, nil
		}
	}
	passed, err := g.src.headPassed(ctx, pull.Head)
	if err != nil {
		return false, err
	}
	if passed {
		g.say("a successful merge check stands at head %s; the merge check judges it", pull.Head)
		return false, nil
	}
	g.say("code pull request #%d has no reviewed-by: line and no successful merge check at its head; awaiting its review", g.pr)
	return true, nil
}

// review is the review check; it reports whether it fails the run.
func (g *gateRun) review(ctx context.Context, pull gatePull) (bool, error) {
	files, err := g.src.files(ctx, g.pr)
	if err != nil {
		return false, err
	}
	if len(files) != pull.ChangedFiles {
		return false, fmt.Errorf("the file list of pull request #%d is incomplete: it has %d of %d files", g.pr, len(files), pull.ChangedFiles)
	}
	code := gateCodeNames(files)
	if len(code) == 0 {
		g.say("pull request #%d is documents only (%d changed files); the review check passes", g.pr, pull.ChangedFiles)
		return false, nil
	}
	g.say("pull request #%d is a code pull request; its code files (%d, up to ten shown):", g.pr, len(code))
	for _, name := range code[:min(10, len(code))] {
		g.say("code file: %s", name)
	}
	g.approvalNotes(ctx, pull.Head, files)
	lines, err := g.reviewLines(pull)
	if err != nil {
		return false, err
	}
	recSHA := ""
	if g.findings == 0 {
		recSHA, err = g.record(ctx, pull, files, lines.reviewer, lines.run)
		if err != nil {
			return false, err
		}
	}
	// A finding fails even when the live pull request is a draft (#605): the
	// workflows skip drafts from the event, so a draft seen here turned draft
	// after the event, and a pass would stand under the required check's name.
	if g.findings > 0 {
		g.say("FAIL: the review check has %d finding(s); a description edit reruns this check only where it runs on edited (merge-check.yml); elsewhere run the merge-check job again after the edit", g.findings)
		return true, nil
	}
	g.say("the review check passes; reviewing agent: %s (record at %s); the reviewer and models are self-reported, the comment author is not checked", lines.reviewer, recSHA)
	return false, nil
}

// approvalNotes prints a note for each OpenSpec change the pull request touches
// whose proposal.md at head has no filled Approved-by: (#182), naming the judge
// when a Judged-by: line is filled instead (#424). The proposal is
// documentation read from the pull request's tree, and a note never changes
// the verdict, so a failed read is a note too, never unavailable.
func (g *gateRun) approvalNotes(ctx context.Context, head string, files []gateFile) {
	for _, dir := range gateChangeDirs(files) {
		path := dir + "/proposal.md"
		data, err := g.src.fileAt(ctx, path, head)
		if err != nil {
			g.say("note: %s was not read, so its Approved-by is unchecked: %v", path, err)
			continue
		}
		if testspec.ApprovedBy(string(data)) != "" {
			continue
		}
		id := dir[strings.LastIndex(dir, "/")+1:]
		if judge := testspec.JudgedBy(string(data)); judge != "" {
			if f := strings.Fields(judge); len(f) > 1 && strings.HasPrefix(f[len(f)-1], "sha256:") {
				judge = strings.TrimSpace(strings.TrimSuffix(judge, f[len(f)-1]))
			}
			g.say("note: OpenSpec change %s was judged by %s, not owner-reviewed", id, judge)
			continue
		}
		g.say("note: OpenSpec change %s has no Approved-by; the spec was not human-reviewed", id)
	}
}

// gateChangeDirs lists, sorted and once each, the OpenSpec change directories
// (openspec/changes/<id> or openspec/changes/archive/<dated-id>) holding a
// changed file's current name.
func gateChangeDirs(files []gateFile) []string {
	var dirs []string
	for _, f := range files {
		rest, ok := strings.CutPrefix(f.Name, "openspec/changes/")
		if !ok {
			continue
		}
		prefix := "openspec/changes/"
		if r, ok := strings.CutPrefix(rest, "archive/"); ok {
			rest, prefix = r, prefix+"archive/"
		}
		id, _, ok := strings.Cut(rest, "/")
		if !ok {
			continue
		}
		if dir := prefix + id; !slices.Contains(dirs, dir) {
			dirs = append(dirs, dir)
		}
	}
	slices.Sort(dirs)
	return dirs
}

// gateContent decodes a contents-API answer, which GitHub and Gitea both give
// as base64 (GitHub wrapping it in newlines).
func gateContent(content, encoding *string) ([]byte, bool) {
	if content == nil || encoding == nil || *encoding != "base64" {
		return nil, false
	}
	b, err := base64.StdEncoding.DecodeString(strings.ReplaceAll(*content, "\n", ""))
	return b, err == nil
}

type gateLines struct {
	reviewer string
	// run is the description's reviewed-by: run (agent:model:effort) once the
	// policy exists, "" without one: the run the record must name (#467).
	run string
}

// reviewLines checks the implemented-by: and reviewed-by: lines and, once the
// policy exists, the reviewer's strength. Each line starts in the first column;
// a carriage return before the line feed is dropped.
func (g *gateRun) reviewLines(pull gatePull) (gateLines, error) {
	var impl, rev []string
	for _, l := range strings.Split(pull.Body, "\n") {
		l = strings.TrimSuffix(l, "\r")
		if strings.HasPrefix(l, "implemented-by:") {
			impl = append(impl, l)
		}
		if strings.HasPrefix(l, "reviewed-by:") {
			rev = append(rev, l)
		}
	}
	first := func(ls []string, prefix string) string {
		if len(ls) == 0 {
			return ""
		}
		return strings.TrimPrefix(ls[0], prefix)
	}
	iagents := strings.Join(gateAgents(first(impl, "implemented-by:")), " ")
	implAgents := gateGroupAgents(first(impl, "implemented-by:"))
	ungrouped := gateUngrouped(first(impl, "implemented-by:"))
	ragents := strings.Join(gateAgents(first(rev, "reviewed-by:")), " ")
	imodel := gateModel.MatchString(first(impl, "implemented-by:"))
	rmodel := gateModel.MatchString(first(rev, "reviewed-by:"))

	// ADR 0002: once the policy file exists, both lines carry a native effort
	// after each model and compare decides strength; the different-agent rule
	// applies only when the policy sets cross_provider to true.
	policy, err := os.ReadFile(g.opts.PolicyPath)
	hasPolicy := err == nil
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return gateLines{}, fmt.Errorf("could not read cross_provider from %s: %v", gatePolicy, err)
	}
	cross := false
	effortHint := ""
	if hasPolicy {
		effortHint = ", <effort>"
		var p struct {
			CrossProvider any `json:"cross_provider"`
		}
		if err := json.Unmarshal(policy, &p); err != nil {
			return gateLines{}, fmt.Errorf("could not read cross_provider from %s: %v", gatePolicy, err)
		}
		cross = p.CrossProvider == true
	}
	// A bot author is excused only from carrying an implemented-by: line; a
	// line that is there is judged as for any author (#456, design D1).
	checkImpl := !pull.Bot || len(impl) > 0
	// Under cross_provider the reviewer is an agent no implementing run names
	// (#455, design D3).
	differ := cross && checkImpl && len(impl) == 1 && len(implAgents) > 0
	var others []string
	for _, a := range []string{"claude", "codex", "gemini"} {
		if !slices.Contains(implAgents, a) {
			others = append(others, a)
		}
	}
	wantline := "reviewed-by: <claude, codex, or gemini> (<model>" + effortHint + ")"
	if differ {
		switch len(others) {
		case 0:
			wantline = "reviewed-by: <an agent the implemented-by: line does not name>"
		case 1:
			wantline = "reviewed-by: " + others[0]
		default:
			wantline = "reviewed-by: " + others[0] + " (or reviewed-by: " + others[1] + ")"
		}
	}
	implline := "implemented-by: claude (<model or persona>), implemented-by: codex (<model or persona>), or implemented-by: gemini (<model or persona>)"
	if checkImpl {
		switch {
		case len(impl) == 0:
			g.finding("no line starts implemented-by:, and the implemented-by: line must name claude, codex, or gemini, the agent that wrote the commits", implline)
		case len(impl) > 1:
			g.finding(fmt.Sprintf("%d lines start implemented-by:, and exactly one may", len(impl)), implline)
		case iagents == "":
			g.finding("the implemented-by: line must name claude, codex, or gemini, the agent that wrote the commits", implline)
		case !imodel:
			g.finding("the implemented-by: line must name the implementing model in parentheses after the agent (model, effort pairs once a policy exists)", "implemented-by: "+iagents+" (<model>"+effortHint+")")
		case len(ungrouped) > 0:
			g.finding(fmt.Sprintf("the implemented-by: line names %s with no (<model>%s) group of its own, or an empty one; each implementing agent carries its own group", strings.Join(ungrouped, " and "), effortHint),
				"implemented-by: <agent> (<model>"+effortHint+"), "+ungrouped[0]+" (<model>"+effortHint+")")
		}
	}
	switch {
	case len(rev) == 0:
		g.finding("no line starts reviewed-by:", wantline)
	case len(rev) > 1:
		g.finding(fmt.Sprintf("%d lines start reviewed-by:, and exactly one may", len(rev)), wantline)
	case ragents != "claude" && ragents != "codex" && ragents != "gemini":
		g.finding("the reviewed-by: line must name exactly one of claude, codex, and gemini", wantline)
	case differ && len(others) == 0:
		g.finding(fmt.Sprintf("the implemented-by: line names claude, codex and gemini, so under cross_provider no other agent is left to review, and the reviewed-by: line names %s", ragents), wantline)
	case differ && slices.Contains(implAgents, ragents):
		g.finding(fmt.Sprintf("the reviewed-by: line names %s, which the implemented-by: line names; another agent (%s) reviews", ragents, strings.Join(others, " or ")), wantline)
	case !rmodel:
		g.finding("the reviewed-by: line must name the reviewing model in parentheses after the agent", "reviewed-by: "+ragents+" (<model>"+effortHint+")")
	}
	if g.findings == 0 && hasPolicy {
		if !checkImpl {
			g.say("strength: skipped: pull request by a bot names no implemented-by: line, so no implementer run is compared")
			// The record is still compared with this line's run (#467), so a
			// group that reads as no run (`codex ( , )`) must not skip that check.
			if len(gateRuns(first(rev, "reviewed-by:"))) != 1 {
				g.finding("the reviewed-by: group must hold exactly one model, effort pair, which the review record is compared with", "reviewed-by: "+ragents+" (<model>"+effortHint+")")
			}
		} else if err := g.strength(policy, impl, rev, wantline); err != nil {
			return gateLines{}, err
		}
	}
	lines := gateLines{reviewer: ragents}
	if runs := gateRuns(first(rev, "reviewed-by:")); hasPolicy && len(runs) > 0 {
		lines.run = runs[0]
	}
	return lines, nil
}

// strength reads each line's parenthesised group as model, effort pairs and
// compares them under the policy (ADR 0002 rule 2). A malformed group is a
// finding, not an undecided comparison.
func (g *gateRun) strength(policy []byte, impl, rev []string, wantline string) error {
	var implRuns, revRuns []string
	for _, l := range impl {
		implRuns = append(implRuns, gateRuns(strings.TrimPrefix(l, "implemented-by:"))...)
	}
	for _, l := range rev {
		revRuns = append(revRuns, gateRuns(strings.TrimPrefix(l, "reviewed-by:"))...)
	}
	colon := false
	for _, v := range append(slices.Clone(implRuns), revRuns...) {
		if strings.Count(v, ":") >= 3 {
			colon = true
		}
	}
	if len(implRuns) < 1 || len(revRuns) != 1 || colon {
		g.finding("the implemented-by: group must hold one or more model, effort pairs and the reviewed-by: group exactly one, with no colon in a model or effort", "<agent> (<model>, <effort>) on both lines")
		return nil
	}
	undecided := func(err error) error {
		return fmt.Errorf("ateam review compare exited 2 (the policy or a run could not be read): %v", err)
	}
	p, err := ParsePolicy(policy)
	if err != nil {
		return undecided(fmt.Errorf("%s: %w", gatePolicy, err))
	}
	var implementers []Run
	for _, v := range implRuns {
		r, err := ParseRunSpec(v)
		if err != nil {
			return undecided(err)
		}
		implementers = append(implementers, r)
	}
	reviewer, err := ParseRunSpec(revRuns[0])
	if err != nil {
		return undecided(err)
	}
	findings, notes := p.Compare(implementers, reviewer)
	for _, n := range notes {
		g.say("strength: note: %s", n)
	}
	for _, f := range findings {
		if strings.Contains(f, "names no effort") {
			g.finding(f, "<agent> (<model>, <effort>) for every run on both lines")
			continue
		}
		g.finding(f, wantline+", not weaker by tier, then effort band, than every implementer run in "+gatePolicy)
	}
	if len(findings) == 0 {
		g.say("strength: pass: the reviewer is not weaker than any implementer")
	}
	return nil
}

// record finds the latest review record comment and fails any later content
// commit; it returns the recorded commit. When run is set, the record names
// that run on its reviewed-by: line.
func (g *gateRun) record(ctx context.Context, pull gatePull, files []gateFile, reviewer, run string) (string, error) {
	commits, total, err := g.src.commits(ctx, g.pr, pull)
	if err != nil {
		return "", err
	}
	if len(commits) == 0 {
		return "", fmt.Errorf("pull request #%d has no commits", g.pr)
	}
	if len(commits) != total || !strings.EqualFold(commits[len(commits)-1].SHA, pull.Head) {
		return "", fmt.Errorf("the commit list of pull request #%d is incomplete or does not end at head: it has %d of %d commits", g.pr, len(commits), total)
	}
	bodies, err := g.src.comments(ctx, g.pr)
	if err != nil {
		return "", err
	}
	idx, recBody, recPos := -1, "", -1
	for i, b := range bodies {
		if rec, ok := ParseRecordComment(b); !ok || (rec.Agent != "" && rec.Agent != reviewer) {
			continue
		}
		if idxs := gateDesignated(b, commits); len(idxs) == 1 {
			idx, recBody, recPos = idxs[0], b, i
		}
	}
	if idx < 0 {
		g.finding(fmt.Sprintf("no review record comment names reviewed-by: %s (or ### Independent Cross-Agent Review) and a single designated reviewed commit in pull request #%d", reviewer, g.pr),
			"post a review record comment with reviewed-by: "+reviewer+" and Reviewed at <commit-sha>")
		return "", nil
	}
	recSHA := commits[idx].SHA
	if run != "" {
		g.recordRun(recSHA, recBody, run)
	}
	// A rejecting record is a finding, not "no record" (#201); the freshness
	// check below still runs so every reason to re-review is named at once.
	if what := gateVerdict(recBody); what != "" {
		g.finding(fmt.Sprintf("the latest review record (at %s) %s; it approves only with exactly one Verdict: APPROVE line outside code fences", recSHA, what),
			"post a new review record from "+reviewer+" with Verdict: APPROVE naming the current head commit")
	}
	// A later comment that tries to be a record and fails the grammar would
	// otherwise drop out silently and leave an earlier verdict deciding (#457).
	for i, b := range bodies[recPos+1:] {
		if why := gateFailedRecord(b, reviewer, commits); why != "" {
			g.finding(fmt.Sprintf("comment %d of %d, after the review record at %s, names reviewed-by: %s and a Verdict: line but is not a review record: %s", recPos+i+2, len(bodies), recSHA, reviewer, why),
				"post a new review record from "+reviewer+" naming the current head commit once, with any quoted record on > lines or in a code fence")
		}
	}
	for _, later := range commits[idx+1:] {
		detail, err := g.src.commit(ctx, g.pr, later.SHA)
		if errors.Is(err, errCommitFilesUnproven) {
			g.finding(fmt.Sprintf("review record at %s is older than commit %s, and on Gitea every commit after the review record needs a new review until a live run shows its commit file lists are complete; request re-review", recSHA, later.SHA),
				"post a new review record comment from "+reviewer+" naming the current head commit")
			break
		}
		if err != nil {
			return "", err
		}
		if !gateCommitAllowed(detail, files) {
			g.finding(fmt.Sprintf("review record at %s is older than content commit %s; request re-review", recSHA, later.SHA),
				"post a new review record comment from "+reviewer+" naming the current head commit")
			break
		}
	}
	return recSHA, nil
}

// recordRun fails a record whose reviewed-by: run is not the description's:
// strength was compared for the line's run, so the record must be that run's
// (#467, design D2, D3). The record is the one already chosen, so a mismatch
// never lets an older record count.
func (g *gateRun) recordRun(recSHA, body, run string) {
	want, err := ParseRunSpec(run)
	if err != nil {
		// Strength skips a bot's pull request with no implemented-by: line
		// (#456), so nothing else has read the run.
		g.finding(fmt.Sprintf("the description's reviewed-by: run cannot be compared with the review record (at %s): %v", recSHA, err), "reviewed-by: <agent> (<model>, <effort>)")
		return
	}
	rec, _ := ParseRecordComment(body)
	line := "the review record's reviewed-by: " + describe(want) + ", the run the description's reviewed-by: line names"
	if rec.Agent == "" || rec.Model == "" {
		g.finding(fmt.Sprintf("the latest review record (at %s) names no reviewed-by: run, and the description's reviewed-by: line names %s; under %s the record names the run that wrote it", recSHA, describe(want), gatePolicy), line)
		return
	}
	got := Run{Provider: rec.Agent, Model: rec.Model, Effort: rec.Effort}
	if got.Provider != want.Provider || loose(got.Model) != loose(want.Model) || !strings.EqualFold(got.Effort, want.Effort) {
		g.finding(fmt.Sprintf("the latest review record (at %s) names reviewed-by: %s, and the description's reviewed-by: line names %s; strength was compared for the line's run, not the record's", recSHA, describe(got), describe(want)),
			line+", or a description line naming the record's run")
	}
}

// flakes is the known-flake check, the last step of a pull-request run.
func (g *gateRun) flakes(ctx context.Context, failed bool) error {
	exists, err := g.src.labelExists(ctx, gateLabel)
	if err != nil {
		return err
	}
	if !exists {
		return gateDie("FAIL: the label %s is missing; without it an empty issue list would read as no known flake", gateLabel)
	}
	issues, err := g.src.openIssues(ctx, gateLabel)
	if err != nil {
		return err
	}
	if len(issues) == 0 {
		g.say("no open %s issue", gateLabel)
		return gateFinish(g, failed)
	}
	closing, err := g.src.closingRefs(ctx, g.pr, issues)
	if err != nil {
		return err
	}
	// Compared by URL, so the same number in another repository does not count.
	var notClosed []string
	for _, is := range issues {
		if !slices.Contains(closing, is.URL) {
			notClosed = append(notClosed, fmt.Sprintf("  #%d %s %s", is.Number, is.URL, is.Title))
		}
	}
	if len(notClosed) > 0 {
		g.say("FAIL: known flakes are open and not closed by this pull request:")
		fmt.Fprintln(g.out, strings.Join(notClosed, "\n"))
		return gateDie("fix them in this pull request (Closes #n for each), or wait for the pull request that does")
	}
	var exempting []string
	for _, is := range issues {
		exempting = append(exempting, fmt.Sprintf("#%d", is.Number))
		g.say("closing #%d exempts pull request #%d (%s)", is.Number, g.pr, is.URL)
	}
	fmt.Fprintf(g.out, "::warning::pull request #%d is exempt from the known-flake check by closing %s; the reviewer confirms the reproduction before and after the fix\n", g.pr, strings.Join(exempting, ", "))
	return gateFinish(g, failed)
}

// IsDocument reports a document name: it ends in .md, or starts with openspec/
// and ends in .yml, .yaml, or .json, and is not an agent instruction file. An
// instruction file is AGENTS.md or CLAUDE.md at any depth, .agents/protocol.md,
// .agents/rules-index.md, or a name under .claude/agents/, .agents/contracts/,
// .agents/skills/ or .claude/skills/. Every other name is code: the reviewer's
// instructions need a review like the contract does (#325, #467, #606).
// internal/state's review-record status calls it too, so both judge alike.
func IsDocument(name string) bool {
	doc := strings.HasSuffix(name, ".md") ||
		(strings.HasPrefix(name, "openspec/") && (strings.HasSuffix(name, ".yml") || strings.HasSuffix(name, ".yaml") || strings.HasSuffix(name, ".json")))
	if !doc {
		return false
	}
	base := path.Base(name)
	if base == "AGENTS.md" || base == "CLAUDE.md" || name == ".agents/protocol.md" || name == ".agents/rules-index.md" {
		return false
	}
	for _, dir := range []string{".claude/agents/", ".agents/contracts/", ".agents/skills/", ".claude/skills/"} {
		if strings.HasPrefix(name, dir) {
			return false
		}
	}
	return true
}

// gateNames lists every name and previous name once, sorted.
func gateNames(files []gateFile) []string {
	var names []string
	for _, f := range files {
		names = append(names, f.Name)
		if f.Previous != "" {
			names = append(names, f.Previous)
		}
	}
	slices.Sort(names)
	return slices.Compact(names)
}

// gateCodeNames lists the code names among files, a rename's previous name included.
func gateCodeNames(files []gateFile) []string {
	var code []string
	for _, n := range gateNames(files) {
		if !IsDocument(n) {
			code = append(code, n)
		}
	}
	return code
}

var gateMergeMain = regexp.MustCompile(`(?i)^merge\b.*\b(origin/)?main\b`)

// gateCommitAllowed allows a commit after the review record only when it is a
// merge of main touching none of the PR's changed code files, or a non-merge
// commit that changes documents only. A shared document gets the trust a
// documents-only commit already has: a later archive commit makes the spec file
// a merge brought in from main a PR file (#554).
func gateCommitAllowed(c gateCommit, prFiles []gateFile) bool {
	cf := gateNames(c.Files)
	if c.Parents >= 2 {
		subject, _, _ := strings.Cut(c.Message, "\n")
		if !gateMergeMain.MatchString(strings.TrimSuffix(subject, "\r")) {
			return false
		}
		prf := gateNames(prFiles)
		for _, f := range cf {
			if !IsDocument(f) && slices.Contains(prf, f) {
				return false
			}
		}
		return true
	}
	if len(cf) == 0 {
		return false
	}
	for _, f := range cf {
		if !IsDocument(f) {
			return false
		}
	}
	return true
}

var (
	gateAgent = regexp.MustCompile(`(?i)claude|codex|gemini|agy|antigravity`)
	// The model is the parenthesised group directly after the first agent name
	// (spaces and backticks allowed between), with a character other than a
	// space in it.
	gateModel  = regexp.MustCompile("^[ \\t]*`?(?i:claude|codex|gemini|agy|antigravity)`?[ \\t]*\\([^)]*[^\\s\\p{Z})][^)]*\\)")
	gateRunsRe = regexp.MustCompile("^[ \\t]*`?((?i:claude|codex|gemini|agy|antigravity))`?[ \\t]*\\(([^)]*)\\)")
	// A later group on the line, read after the one at its start (#455).
	gateGroupRe = regexp.MustCompile("`?((?i:claude|codex|gemini|agy|antigravity))`?[ \\t]*\\(([^)]*)\\)")
	gateByRe    = regexp.MustCompile("(?i)reviewed-by:[ \\t]*`?(claude|codex|gemini|agy|antigravity)")
	// The designations of a reviewed commit; the first three start at a word
	// boundary, the last at a line start (scanned with a line feed prepended).
	gateDesignators = []*regexp.Regexp{
		regexp.MustCompile("(?i)(?:re-?)?reviewed[ \\t]+at[ \\t]*:?[ \\t]*`?([0-9a-f]{7,40})"),
		regexp.MustCompile("(?i)(?:(?:re-?)?reviewed[ \\t]+(?:(?:head[ \\t]+)?commit|head)|(?:re-?)?review[ \\t]+of)(?:[ \\t]*\\([^)\\n]*\\))?[ \\t*_]*:?[ \\t*_]*`?([0-9a-f]{7,40})"),
		regexp.MustCompile("(?i)(?:re-?)?reviewed[ \\t]+base[ \\t]+`?[0-9a-f]{7,40}`?[ \\t]+(?:->|→|to)[ \\t]+head[ \\t*_]*:?[ \\t*_]*`?([0-9a-f]{7,40})"),
		regexp.MustCompile("(?i)\\n[ \\t>*_-]*(?:reviewed-commit|head(?:[ \\t]+commit)?)(?:[ \\t]*\\([^)\\n]*\\))?[ \\t*_]*:[ \\t*_]*`?([0-9a-f]{7,40})"),
	}
)

func gateLetterOrDigit(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

func gateWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r) || unicode.Is(unicode.Pc, r)
}

func gateRuneBefore(s string, i int, class func(rune) bool) bool {
	r, n := utf8.DecodeLastRuneInString(s[:i])
	return n > 0 && class(r)
}

func gateRuneAt(s string, i int, class func(rune) bool) bool {
	r, n := utf8.DecodeRuneInString(s[i:])
	return n > 0 && class(r)
}

func gateASCIIAlnum(r rune) bool {
	return r < utf8.RuneSelf && (r >= '0' && r <= '9' || r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z')
}

// gateAgents lists the agent names in s, lower case, sorted and once each; a
// name counts only with no letter or digit directly before or after it.
func gateAgents(s string) []string {
	var found []string
	for _, m := range gateAgent.FindAllStringIndex(s, -1) {
		if gateRuneBefore(s, m[0], gateLetterOrDigit) || gateRuneAt(s, m[1], gateLetterOrDigit) {
			continue
		}
		found = append(found, reviewName(s[m[0]:m[1]]))
	}
	slices.Sort(found)
	return slices.Compact(found)
}

// gateRuns reads a line's groups as agent:model:effort runs (an odd last model
// has an empty effort): the group at the line start, then every later
// <agent> (...) group whose agent name gateAgents would also count (#455). A
// line whose start is no group has none.
func gateRuns(rest string) []string {
	var runs []string
	for _, g := range gateGroups(rest) {
		runs = append(runs, gateGroupRuns(g[0], g[1])...)
	}
	return runs
}

// gateGroups returns each group's lowercase agent and parenthesised text.
func gateGroups(rest string) [][2]string {
	m := gateRunsRe.FindStringSubmatchIndex(rest)
	if m == nil {
		return nil
	}
	groups := [][2]string{{reviewName(rest[m[2]:m[3]]), rest[m[4]:m[5]]}}
	tail := rest[m[1]:]
	for _, g := range gateGroupRe.FindAllStringSubmatchIndex(tail, -1) {
		if !gateRuneBefore(tail, g[2], gateLetterOrDigit) {
			groups = append(groups, [2]string{reviewName(tail[g[2]:g[3]]), tail[g[4]:g[5]]})
		}
	}
	return groups
}

// gateGroupRuns splits one agent's parenthesised group into model, effort pairs.
func gateGroupRuns(agent, group string) []string {
	var v []string
	for _, part := range strings.Split(group, ",") {
		if part = strings.TrimSpace(part); part != "" {
			v = append(v, part)
		}
	}
	var runs []string
	for k := 0; k < len(v); k += 2 {
		effort := ""
		if k+1 < len(v) {
			effort = v[k+1]
		}
		runs = append(runs, agent+":"+v[k]+":"+effort)
	}
	return runs
}

// gateGroupAgents lists the agents of a line's groups, sorted and without repeats.
func gateGroupAgents(line string) []string {
	var agents []string
	for _, g := range gateGroups(line) {
		agents = append(agents, g[0])
	}
	slices.Sort(agents)
	return slices.Compact(agents)
}

// gateUngrouped lists the agents a line names with no group of their own, or
// with a group holding no model (`codex ()`, `codex ( , )`), so a second agent
// cannot drop out of the strength and different-agent checks by naming no run
// (#455, design D2; review round 1).
func gateUngrouped(line string) []string {
	var empty []string
	for _, g := range gateGroups(line) {
		if len(gateGroupRuns(g[0], g[1])) == 0 {
			empty = append(empty, g[0])
		}
	}
	grouped := gateGroupAgents(line)
	var missing []string
	for _, a := range gateAgents(line) {
		if !slices.Contains(grouped, a) || slices.Contains(empty, a) {
			missing = append(missing, a)
		}
	}
	return missing
}

// gateIsRecord reports a review record by reviewer, reading only lines outside
// code fences and > quotations: its reviewed-by: names only reviewer, or it names no
// reviewed-by: agent and has an Independent Cross-Agent Review heading naming
// no agent or only reviewer.
func gateIsRecord(body, reviewer string) bool {
	agent, ok := recordAgent(body)
	return ok && (agent == "" || agent == reviewer)
}

// recordAgent returns the one agent a record body names outside code fences
// and > quotations:
// its reviewed-by: agents when it has any, else the agents on its Independent
// Cross-Agent Review headings, "" for a heading naming none. It is not a record
// when it names several agents or has neither form.
func recordAgent(body string) (string, bool) {
	body = strings.Join(recordLines(body), "\n")
	var by []string
	for _, m := range gateByRe.FindAllStringSubmatchIndex(body, -1) {
		if !gateRuneAt(body, m[3], gateLetterOrDigit) {
			by = append(by, reviewName(body[m[2]:m[3]]))
		}
	}
	slices.Sort(by)
	by = slices.Compact(by)
	if len(by) > 0 {
		return by[0], len(by) == 1
	}
	headings := 0
	var named []string
	for _, l := range strings.Split(body, "\n") {
		l = strings.TrimSuffix(l, "\r")
		t := strings.TrimLeft(l, " \t")
		if !strings.HasPrefix(t, gateHeading) || gateRuneAt(t, len(gateHeading), gateWordRune) {
			continue
		}
		headings++
		named = append(named, gateAgents(l)...)
	}
	slices.Sort(named)
	named = slices.Compact(named)
	switch {
	case headings == 0 || len(named) > 1:
		return "", false
	case len(named) == 1:
		return named[0], true
	}
	return "", true
}

// gateDesignated returns the indices of the commits body designates as
// reviewed outside code fences, or none when any designated SHA does not name
// exactly one commit.
func gateDesignated(body string, commits []gateCommit) []int {
	toks := gateDesignatedTokens(body)
	if len(toks) == 0 {
		return nil
	}
	var idxs []int
	for _, t := range toks {
		var hits []int
		for i, c := range commits {
			if strings.HasPrefix(strings.ToLower(c.SHA), t) {
				hits = append(hits, i)
			}
		}
		if len(hits) != 1 {
			return nil
		}
		idxs = append(idxs, hits[0])
	}
	slices.Sort(idxs)
	return slices.Compact(idxs)
}

// gateDesignatedTokens returns the lower-case SHAs body designates as reviewed
// outside code fences, sorted and once each.
func gateDesignatedTokens(body string) []string {
	body = strings.Join(recordLines(body), "\n")
	var toks []string
	for i, re := range gateDesignators {
		s := body
		if i == len(gateDesignators)-1 {
			s = "\n" + body
		}
		for pos := 0; pos < len(s); {
			loc := re.FindStringSubmatchIndex(s[pos:])
			if loc == nil {
				break
			}
			start, end := pos+loc[0], pos+loc[3]
			// A SHA ends at a character other than a letter or digit; the
			// first three forms start at a word boundary.
			if (i < 3 && gateRuneBefore(s, start, gateWordRune)) || gateRuneAt(s, end, gateASCIIAlnum) {
				_, size := utf8.DecodeRuneInString(s[start:])
				pos = start + size
				continue
			}
			toks = append(toks, strings.ToLower(s[pos+loc[2]:end]))
			pos += loc[1]
		}
	}
	slices.Sort(toks)
	return slices.Compact(toks)
}

// gateVerdict describes why a record body does not approve, or returns "" when
// it carries exactly one unfenced Verdict: line and that line says APPROVE.
func gateVerdict(body string) string {
	verdicts := recordVerdicts(body)
	switch {
	case len(verdicts) == 0:
		return "has no Verdict: line"
	case len(verdicts) > 1:
		return fmt.Sprintf("has %d Verdict: lines", len(verdicts))
	case !strings.EqualFold(verdicts[0], "APPROVE"):
		return "says Verdict: " + verdicts[0]
	}
	return ""
}

// recordVerdicts returns the values of body's Verdict: lines outside code
// fences and quotations. The label is case-sensitive (#677): a tool's lowercase
// verdict: line, such as ateam mutate's, pasted into a record is not a verdict.
func recordVerdicts(body string) []string {
	var verdicts []string
	for _, l := range recordLines(body) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(l), "Verdict:"); ok {
			verdicts = append(verdicts, strings.TrimSpace(v))
		}
	}
	return verdicts
}

// recordLines returns the lines of a record comment outside code fences and
// outside > quotations (#457): a quoted reviewed-by:, Head: or Verdict: line is
// the dissent or old record the reviewer quotes, never the record's own.
func recordLines(body string) []string {
	var out []string
	for _, l := range unfencedLines(body) {
		if !strings.HasPrefix(strings.TrimLeft(l, " \t"), ">") {
			out = append(out, l)
		}
	}
	return out
}

// gateFailedRecord says why body is not a review record by reviewer designating
// one commit of commits, or returns "" when it is one or does not try to be
// one. It tries when its unfenced lines, quoted ones included, name reviewer on
// a reviewed-by: line or an Independent Cross-Agent Review heading naming no
// other agent, and carry a Verdict: line.
func gateFailedRecord(body, reviewer string, commits []gateCommit) string {
	verdict, named := false, false
	for _, l := range unfencedLines(body) {
		t := strings.TrimLeft(l, " \t>")
		if strings.HasPrefix(t, "Verdict:") { // case-sensitive, as recordVerdicts (#677)
			verdict = true
		}
		if strings.HasPrefix(t, gateHeading) && !gateRuneAt(t, len(gateHeading), gateWordRune) {
			if a := gateAgents(t); len(a) == 0 || (len(a) == 1 && a[0] == reviewer) {
				named = true
			}
		}
		for _, m := range gateByRe.FindAllStringSubmatchIndex(t, -1) {
			if !gateRuneAt(t, m[3], gateLetterOrDigit) && reviewName(t[m[2]:m[3]]) == reviewer {
				named = true
			}
		}
	}
	if !verdict || !named {
		return ""
	}
	agent, ok := recordAgent(body)
	switch {
	case !ok:
		return "outside quotations and code fences it names more than one reviewing agent, or none"
	case agent != "" && agent != reviewer:
		return "outside quotations and code fences it is a record by " + agent
	case len(gateDesignatedTokens(body)) == 0:
		return "it designates no reviewed commit outside quotations and code fences"
	}
	if _, ok := ParseRecordComment(body); !ok || len(gateDesignated(body, commits)) != 1 {
		return "it designates more than one commit, or one that is not exactly one commit of this pull request"
	}
	return ""
}

// gateBaseJSON is a pull request's base as both forges return it.
type gateBaseJSON struct {
	Ref  *string `json:"ref"`
	Repo struct {
		DefaultBranch *string `json:"default_branch"`
	} `json:"repo"`
}

func (b gateBaseJSON) ok() bool {
	return b.Ref != nil && *b.Ref != "" && b.Repo.DefaultBranch != nil && *b.Repo.DefaultBranch != ""
}
