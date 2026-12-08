package main

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"

	"github.com/c360studio/ateam/internal/bootstrap"
	"github.com/c360studio/ateam/internal/review"
	"github.com/c360studio/ateam/internal/review/gatecmd"
	"github.com/c360studio/ateam/internal/state"
)

// Host launch for a cross-agent review (#295): the host-specific part is the
// data file .agents/hosts/<host>.toml, never a host switch in the binary.

// hostManifest is .agents/hosts/<host>.toml. A command is an argument array
// run without a shell. A tool is the text printed instead where the host has no
// one-command form: an MCP tool, or several CLI calls that pass an id along.
type hostManifest struct {
	Launch hostAction `toml:"launch"`
	Notify hostAction `toml:"notify"`
}

type hostAction struct {
	Command []string `toml:"command"`
	Tool    string   `toml:"tool"`
}

// launchRunner runs an argument array without a shell; tests substitute a recorder.
type launchRunner func(ctx context.Context, argv []string) error

func execLaunch(ctx context.Context, argv []string) error {
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Stdout, cmd.Stderr = os.Stderr, os.Stderr
	return cmd.Run()
}

var hostName = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)

// detectHost names the host ateam runs in: ATEAM_HOST first, so a wrong guess
// is one variable away, then the T3 Code marker (only when t3, the t3code
// profile, is on: #7), the herdr CLI, herdr app (hc) and Enjoy markers, else cli. The herdr CLI comes before the app: herdr 0.9.5 keeps the
// outer HC_* in its panes, so a pane inside an hc terminal carries both, and the
// pane is where the agent sits (#558). return_to is the T3 Code thread, the
// herdr pane or the hc terminal; Enjoy puts no conversation id in the
// environment, so its agent passes --return-to.
func detectHost(getenv func(string) string, t3 bool) (host, returnTo string) {
	switch {
	case getenv("ATEAM_HOST") != "":
		host = getenv("ATEAM_HOST")
	case t3 && getenv("T3CODE_THREAD_ID") != "":
		host = "t3code"
	case getenv("HERDR_ENV") == "1" && getenv("HERDR_PANE_ID") != "":
		host = "herdr-cli"
	case getenv("HC_TERMINAL_ID") != "":
		host = "herdr"
	case getenv("ENJOY_MCP_ENDPOINT") != "":
		host = "enjoy"
	default:
		host = "cli"
	}
	switch host {
	case "t3code":
		returnTo = getenv("T3CODE_THREAD_ID")
	case "herdr-cli":
		returnTo = getenv("HERDR_PANE_ID")
	case "herdr":
		returnTo = getenv("HC_TERMINAL_ID")
	}
	return host, returnTo
}

// errManifest is fixed text: a malformed manifest's content never reaches the
// agent's context, as the task lease's errors do not.
var errManifest = errors.New("host manifest is malformed: want [launch] and [notify] tables holding command = [\"arg\", ...] string arrays or tool strings")

// loadHostManifest reads .agents/hosts/<host>.toml; a missing file is nil, nil.
// t3ProfileOn reports whether root's .agents/ateam.json names the t3code profile (#7), which lets
// detectHost select t3code from T3CODE_THREAD_ID. A missing file is the profile off. An unreadable or
// invalid file is an error, never off: treating it as off sent a T3 thread's request or notify to
// another host's markers. With ATEAM_HOST set, detection is explicit and the file is not read.
func t3ProfileOn(root string, getenv func(string) string) (bool, error) {
	if getenv("ATEAM_HOST") != "" {
		return false, nil
	}
	settings, _, err := state.LoadSettings(root)
	if err != nil {
		return false, err
	}
	return settings.HasProfile(state.ProfileT3Code), nil
}

// hostOrExit detects the host for request and notify, or prints why it cannot and returns false.
func hostOrExit(root string, getenv func(string) string) (host, returnTo string, ok bool) {
	t3, err := t3ProfileOn(root, getenv)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam review: cannot detect the host: %v; fix it, or set ATEAM_HOST\n", err)
		return "", "", false
	}
	host, returnTo = detectHost(getenv, t3)
	return host, returnTo, true
}

func loadHostManifest(root, host string) (*hostManifest, error) {
	if !hostName.MatchString(host) {
		return nil, fmt.Errorf("host name %q must be lower-case letters, digits and hyphens", host)
	}
	data, err := readReviewFile(filepath.Join(root, ".agents", "hosts", host+".toml"))
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("host manifest .agents/hosts/%s.toml: %w", host, err)
	}
	var m hostManifest
	if err := toml.NewDecoder(bytes.NewReader(data)).DisallowUnknownFields().Decode(&m); err != nil {
		return nil, fmt.Errorf(".agents/hosts/%s.toml: %w", host, errManifest)
	}
	for _, argv := range [][]string{m.Launch.Command, m.Notify.Command} {
		if len(argv) > 0 && strings.TrimSpace(argv[0]) == "" {
			return nil, fmt.Errorf(".agents/hosts/%s.toml: %w", host, errManifest)
		}
	}
	return &m, nil
}

// expandArgs substitutes the placeholders inside each argument in one pass, so
// a value holding "{sha}" is never expanded again and no argument is split.
func expandArgs(argv []string, values map[string]string) []string {
	pairs := make([]string, 0, 2*len(values))
	for _, k := range []string{"pr", "prompt", "sha", "agent", "model", "effort", "return_to", "notify"} {
		pairs = append(pairs, "{"+k+"}", values[k])
	}
	r := strings.NewReplacer(pairs...)
	out := make([]string, len(argv))
	for i, a := range argv {
		out[i] = r.Replace(a)
	}
	return out
}

// launchSpec is the object ateam review request prints (design D2).
type launchSpec struct {
	PR           int                `json:"pr"`
	HeadSHA      string             `json:"head_sha"`
	Prompt       string             `json:"prompt"`
	Implementers []review.Run       `json:"implementers"`
	Eligible     []review.Candidate `json:"eligible"`
	Host         string             `json:"host"`
	ReturnTo     string             `json:"return_to"`
	Launch       string             `json:"launch"`
	Command      []string           `json:"command,omitempty"`
	Tool         string             `json:"tool,omitempty"`
	// Rereview is "same-session" when the round went back to --reviewer-session,
	// else why it fell back to a fresh launch (#372).
	Rereview string `json:"rereview,omitempty"`
}

// readPullBody reads a pull request's description and head; tests substitute it.
var readPullBody = func(ctx context.Context, root string, pr int) (string, string, error) {
	cfg, _, err := gatecmd.Forge(ctx, root, false)
	if err != nil {
		return "", "", err
	}
	return review.ReadPullBody(ctx, cfg, pr)
}

// codexHookTrust asks codex whether it trusts a checkout's hooks (#552); tests substitute it.
var codexHookTrust = bootstrap.CodexHookTrustLive

// reviewRequest prints the launch spec for a cross-agent review of a pull
// request and, only under review_launch: agent with a manifest launch command,
// runs it. Exit 0 printed or executed, 1 the launch failed, 2 unusable input.
func reviewRequest(ctx context.Context, root string, args []string, getenv func(string) string, out io.Writer, run launchRunner) int {
	fs := flag.NewFlagSet("review request", flag.ContinueOnError)
	var implementers, reviewers runSpecs
	fs.Var(&implementers, "implementer", "implementing run as agent:model:effort; repeat for several (default: the PR's implemented-by: line)")
	fs.Var(&reviewers, "reviewer", "reviewing run as agent:model:effort for {agent} {model} {effort} (default: the first eligible run)")
	returnTo := fs.String("return-to", "", "session the reviewer notifies (default: the host's thread or pane id)")
	reviewerSession := fs.String("reviewer-session", "", "once the head moves past a REQUEST CHANGES or APPROVE record, send the re-review to this reviewing session (from its notify message)")
	fresh := fs.Bool("fresh", false, "launch a fresh reviewer even when --reviewer-session is given")
	dryRun := fs.Bool("dry-run", false, "print the expanded launch command without running it")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 2)
	}
	pr, err := strconv.Atoi(fs.Arg(0))
	if fs.NArg() != 1 || err != nil || pr <= 0 || len(reviewers) > 1 {
		fmt.Fprintln(os.Stderr, "usage: ateam review request [--implementer AGENT:MODEL:EFFORT]... [--reviewer AGENT:MODEL:EFFORT] [--return-to ID] [--reviewer-session ID] [--fresh] [--dry-run] PR")
		return 2
	}
	if *reviewerSession != "" && !sessionID.MatchString(*reviewerSession) {
		fmt.Fprintln(os.Stderr, "ateam review: --reviewer-session must be "+sessionGrammar)
		return 2
	}
	if why := roundsStop(cachedCard(root, requestForge(ctx, root), pr)); why != "" {
		fmt.Fprintln(os.Stderr, "ateam review: "+why)
		return 2
	}
	var policy review.Policy
	data, _, _, err := readRankingPolicy(root)
	switch {
	case errors.Is(err, os.ErrNotExist):
	case err != nil:
		fmt.Fprintf(os.Stderr, "ateam review: %v\n", err)
		return 2
	default:
		if policy, err = review.ParsePolicy(data); err != nil {
			fmt.Fprintf(os.Stderr, "ateam review: .agents/review-policy.json: %v\n", err)
			return 2
		}
	}
	// The head always comes from the PR: the local checkout may sit on another commit (#313).
	body, head, err := readPullBody(ctx, root, pr)
	if err != nil && len(implementers) > 0 {
		fmt.Fprintf(os.Stderr, "ateam review: request could not read PR #%d's head (%v)\n", pr, err)
		return 2
	}
	if len(implementers) == 0 {
		if err == nil {
			implementers, err = review.Implementers(body)
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "ateam review: request could not read PR #%d's implemented-by: line (%v); pass --implementer agent:model:effort\n", pr, err)
			return 2
		}
	}
	host, envReturn, ok := hostOrExit(root, getenv)
	if !ok {
		return 2
	}
	spec := launchSpec{PR: pr, HeadSHA: head, Implementers: implementers,
		Eligible: policy.EligibleReviewers(implementers), Host: host, ReturnTo: envReturn, Launch: review.LaunchManual}
	spec.Prompt = reviewPrompt(reviewers, spec.Eligible, pr)
	if *returnTo != "" {
		spec.ReturnTo = *returnTo
	}
	// return_to enters launch commands, tool text and the notify instructions a reviewer follows, whether it came
	// from --return-to or the host's environment (T3CODE_THREAD_ID), so it takes the session grammar on every
	// request, not only a re-review (#11).
	if spec.ReturnTo != "" && !sessionID.MatchString(spec.ReturnTo) {
		fmt.Fprintln(os.Stderr, "ateam review: return target (--return-to or the host's session id) must be "+sessionGrammar)
		return 2
	}
	if spec.Eligible == nil {
		spec.Eligible = []review.Candidate{}
	}
	manifest, notify, err := loadReviewHost(root, host)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam review: %v\n", err)
		return 2
	}
	if *reviewerSession != "" {
		spec.Rereview = "fresh"
		if !*fresh {
			spec.Rereview = rereview(ctx, root, &spec, policy, manifest, *reviewerSession, notify, *dryRun, run)
		}
		if spec.Rereview == "same-session" {
			return encodeSpec(out, spec)
		}
	}
	if manifest != nil {
		reviewer, err := chooseReviewer(policy, implementers, reviewers, spec.Eligible)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ateam review: %v\n", err)
			return 2
		}
		if refuseLaunch(launchBlockers(ctx, manifest, host, spec.ReturnTo, reviewer.Provider, root), *dryRun) {
			return 2
		}
		values := map[string]string{"pr": strconv.Itoa(pr), "prompt": spec.Prompt, "sha": head, "return_to": spec.ReturnTo,
			"agent": reviewer.Provider, "model": reviewer.Model, "effort": reviewer.Effort, "notify": notify}
		if len(manifest.Launch.Command) > 0 {
			spec.Command = expandArgs(manifest.Launch.Command, values)
		}
		if manifest.Launch.Tool != "" {
			spec.Tool = expandArgs([]string{manifest.Launch.Tool}, values)[0]
		}
	}
	if policy.ReviewLaunch == review.LaunchAgent {
		spec.Launch = "printed"
		if spec.Command != nil && !*dryRun {
			if err := run(ctx, spec.Command); err != nil {
				fmt.Fprintf(os.Stderr, "ateam review: launch command %q failed: %v\n", spec.Command[0], err)
				return 1
			}
			spec.Launch = "executed"
		}
	}
	return encodeSpec(out, spec)
}

// refuseLaunch prints each blocker and reports whether the request must refuse: --dry-run only warns.
func refuseLaunch(blockers []string, dryRun bool) bool {
	for _, why := range blockers {
		fmt.Fprintln(os.Stderr, "ateam review: request: "+why)
	}
	return len(blockers) > 0 && !dryRun
}

// launchBlockers names each reason the launch would start a reviewer that cannot finish; review request
// refuses on any of them, and --dry-run only prints them.
func launchBlockers(ctx context.Context, m *hostManifest, host, returnTo, provider, root string) []string {
	var why []string
	// A launch that names {return_to} with none known starts a reviewer that can never notify back (#306).
	if returnTo == "" && strings.Contains(m.Launch.Tool+strings.Join(m.Launch.Command, " "), "{return_to}") {
		why = append(why, fmt.Sprintf("host %s needs --return-to <your session id>; the reviewer cannot notify you otherwise", host))
	}
	// codex's hooks-trust dialog holds the first task, so the reviewer sits idle: herdr 0.9.5 (host herdr-cli)
	// lost the prompt behind it (#515), and hc asks for the dialog to be answered before a task is sent (#537).
	// Only a definite untrusted refuses.
	if (host == "herdr" || host == "herdr-cli") && provider == "codex" {
		if status, reasons := codexHookTrust(ctx, root); status == "untrusted" {
			where := root
			if len(reasons) > 0 {
				where += " (" + strings.Join(reasons, "; ") + ")"
			}
			why = append(why, fmt.Sprintf("codex has not trusted the project hooks in %s, so codex's trust dialog would hold the review prompt; run codex there once and approve its hooks, or rerun with a non-codex --reviewer", where))
		}
	}
	// Under hc, gemini -m M cannot pin the effort the gate ranks, and agy can neither run gh nor reach hc's
	// socket inside its sandbox, so no gemini reviewer could finish a review the gate accepts (#539).
	if host == "herdr" && provider == "gemini" {
		why = append(why, "a gemini reviewer cannot be started under herdr (#539): gemini -m M cannot pin the reasoning effort the gate ranks and agy cannot review unattended; rerun with a codex --reviewer, or print the prompt with ATEAM_HOST=cli and start the reviewer yourself")
	}
	return why
}

func encodeSpec(out io.Writer, spec launchSpec) int {
	enc := json.NewEncoder(out)
	enc.SetIndent("", "  ")
	enc.SetEscapeHTML(false)
	if err := enc.Encode(spec); err != nil {
		fmt.Fprintf(os.Stderr, "ateam review: %v\n", err)
		return 1
	}
	return 0
}

// rereview sends the round back to the reviewing session through the host's
// notify action and returns "same-session", or returns why a fresh launch
// follows instead. It goes back only after REQUEST CHANGES or APPROVE at an older
// commit (an approved PR whose catch-up merge touched its files needs a new record, #452),
// to a reviewer run the merge gate still accepts against these implementers.
// The notify command runs, as a launch command does, only under review_launch: agent.
func rereview(ctx context.Context, root string, spec *launchSpec, policy review.Policy, m *hostManifest, session, notify string, dryRun bool, run launchRunner) string {
	rec := cachedRecord(ctx, root, spec.PR)
	switch {
	case rec == nil:
		return "no cached record; run ateam state sync"
	case rec.Verdict != "REQUEST CHANGES" && rec.Verdict != "APPROVE":
		return "record verdict is " + strings.ToLower(cmp.Or(rec.Verdict, "missing"))
	case spec.HeadSHA == "" || strings.HasPrefix(spec.HeadSHA, rec.SHA):
		return "record is at the head"
	case m == nil || (len(m.Notify.Command) == 0 && m.Notify.Tool == ""):
		return "host " + spec.Host + " has no notify"
	case spec.ReturnTo == "":
		return "no return_to for the reviewer to notify"
	}
	prev := review.Run{Provider: rec.Agent, Model: rec.Model, Effort: rec.Effort}
	if _, err := chooseReviewer(policy, spec.Implementers, []review.Run{prev}, spec.Eligible); err != nil {
		return "previous reviewer: " + err.Error()
	}
	msg := rereviewText(spec.PR, rec.Verdict, rec.SHA, spec.HeadSHA, session, spec.ReturnTo, notify)
	if len(m.Notify.Command) > 0 {
		spec.Command = append(expandArgs(m.Notify.Command, map[string]string{"pr": strconv.Itoa(spec.PR), "sha": spec.HeadSHA, "return_to": session}), msg)
		if policy.ReviewLaunch == review.LaunchAgent {
			spec.Launch = "printed"
			if !dryRun {
				if err := run(ctx, spec.Command); err != nil {
					spec.Command, spec.Launch = nil, review.LaunchManual
					return "unreachable"
				}
				spec.Launch = "executed"
			}
		}
	} else {
		spec.Tool = notifyTool(m, spec.PR, spec.HeadSHA, session, msg) + fmt.Sprintf("; if that session is gone, run ateam review request --fresh%s %d", returnFlag(spec.ReturnTo), spec.PR)
		if policy.ReviewLaunch == review.LaunchAgent {
			spec.Launch = "printed"
		}
	}
	return "same-session"
}

// cachedRecord is the newest review record the last ateam state sync cached
// for the pull request, or nil.
func cachedRecord(ctx context.Context, root string, pr int) *review.RecordComment {
	if c := cachedCard(root, requestForge(ctx, root), pr); c != nil {
		return c.Review
	}
	return nil
}

// requestForge is the forge readPullBody reads the PR from, "github" or "gitea", or "" when none resolves; tests
// substitute it.
var requestForge = func(ctx context.Context, root string) string {
	cfg, _, err := gatecmd.Forge(ctx, root, false)
	if err != nil {
		return ""
	}
	return cfg.Provider
}

// cachedCard is the PR's card from forge in the sync cache, or nil. The cache keeps both forges' cards (MergeForgeCards),
// so a number alone could pick the other forge's PR and stop, or let through, the wrong review round (PR #438 review).
func cachedCard(root, forge string, pr int) *state.BoardCard {
	st, err := state.Load(root)
	if err != nil {
		return nil
	}
	for i, c := range st.Cards {
		if c.Type == "pr" && c.Number == pr && c.Forge == forge {
			return &st.Cards[i]
		}
	}
	return nil
}

// roundsStop says why another review round waits for the owner, or returns "": the last sync read three or more
// REQUEST CHANGES records on the PR and no review-rounds-continue: line naming that count (#411), offering an outside
// design read by an architect run before the continue line (#639). It reads the cache,
// so a round requested before the sync that reads the third record still runs; the coordinator's own stop covers it.
func roundsStop(c *state.BoardCard) string {
	if c == nil || len(c.Rejections) < 3 || c.RoundsContinue == len(c.Rejections) {
		return ""
	}
	n := len(c.Rejections)
	var b strings.Builder
	fmt.Fprintf(&b, "PR #%d has %d REQUEST CHANGES records, so the next review round waits for the owner's decision.\n", c.Number, n)
	b.WriteString("When the findings share one mechanism, pick an outside design read first: the coordinator starts a read-only architect run on a different model (.agents/contracts/architect.md) that answers in the change's design.md, and the revised design is approved before code resumes.\n")
	fmt.Fprintf(&b, "To allow one more round, the owner, or a judge the coordinator started, posts this line in a PR comment:\n%s %d\n",
		state.RoundsContinuePrefix, n)
	for i, r := range c.Rejections {
		who := cmp.Or(r.Agent, "unnamed agent")
		if r.Model != "" {
			who += " (" + r.Model + ", " + cmp.Or(r.Effort, "no effort") + ")"
		}
		fmt.Fprintf(&b, "  REQUEST CHANGES %d: at %s by %s %s\n", i+1, r.SHA, who, r.URL)
	}
	fmt.Fprintf(&b, "  PR head at the last sync: %s", cmp.Or(c.HeadSHA, "unknown"))
	return b.String()
}

// reviewPrompt is the review-pr skill invocation the reviewer's agent accepts: codex runs
// repository skills as $name and answers /review-pr with "Unrecognized command" (#514).
// The reviewer is the run chooseReviewer launches: --reviewer, else the first eligible run.
func reviewPrompt(override []review.Run, eligible []review.Candidate, pr int) string {
	var agent string
	switch {
	case len(override) == 1:
		agent = override[0].Provider
	case len(eligible) > 0:
		agent = eligible[0].Agent
	}
	if agent == "codex" {
		return fmt.Sprintf("$review-pr %d", pr)
	}
	return fmt.Sprintf("/review-pr %d", pr)
}

// chooseReviewer is the --reviewer run, else the first eligible one, refused
// when the merge gate would reject it, so a launch never spends a review run the
// gate discards or leaves the reviewer to the host's defaults.
func chooseReviewer(p review.Policy, implementers, override []review.Run, eligible []review.Candidate) (review.Run, error) {
	var r review.Run
	switch {
	case len(override) == 1:
		r = override[0]
	case len(eligible) > 0:
		r = review.Run{Provider: eligible[0].Agent, Model: eligible[0].Model, Effort: eligible[0].Effort}
	default:
		return r, errors.New("no reviewer in model_tiers is eligible for these implementers; pass --reviewer agent:model:effort")
	}
	for _, dev := range implementers {
		if p.CrossProvider && dev.Provider == r.Provider {
			return r, fmt.Errorf("cross_provider: reviewer %s:%s is the same agent as an implementer", r.Provider, r.Model)
		}
	}
	if findings, _ := p.Compare(implementers, r); len(findings) > 0 {
		return r, fmt.Errorf("reviewer %s:%s:%s would fail the merge gate: %s", r.Provider, r.Model, r.Effort, strings.Join(findings, "; "))
	}
	return r, nil
}

// notifyText is the whole wake message (design D6): it enters the implementing
// session as a prompt, so nothing from the record body, which is model output,
// is ever part of it. It asks for a sync because each checkout caches in its
// own .ateam/state.json and pickup skips the fetch while that cache is fresh.
// A known reviewer session is named so the next round can come back to it (#372).
// The commands it names carry the implementer's own --return-to, which Enjoy
// cannot read from the environment, so they run as printed.
func notifyText(pr int, sha, session, returnTo string) string {
	msg := fmt.Sprintf("review record for PR #%d landed at %s; run ateam state sync, then ateam state pickup", pr, sha)
	if session != "" {
		msg += fmt.Sprintf("; to re-review after fixes run ateam review request --reviewer-session %s%s %d", session, returnFlag(returnTo), pr)
	}
	return msg
}

// declineText is the reviewer's whole answer to a re-review it will not take (#372 D4).
func declineText(pr int, returnTo string) string {
	return fmt.Sprintf("reviewer declined the re-review of PR #%d; run ateam review request --fresh%s %d", pr, returnFlag(returnTo), pr)
}

// returnFlag is " --return-to <id>" for a known session, else "".
func returnFlag(id string) string {
	if id == "" {
		return ""
	}
	return " --return-to " + id
}

// rereviewText is the whole message a re-review sends the reviewing session
// (#372): fixed text over validated ids and a verdict rereview checked, never anything
// from the record body. An APPROVE record has no blocking finding to close (#452).
// notify is notifyCommand's prefix for both commands it names (#516).
func rereviewText(pr int, verdict, recordSHA, head, session, returnTo, notify string) string {
	confirm := " confirm each finding of your record is closed,"
	if verdict == "APPROVE" {
		confirm = ""
	}
	return fmt.Sprintf("PR #%d moved to %s after your %s at %s; check out %s detached,%s review %s..%s (the full base-to-head diff only when it touches files your last review did not), rerun task verify, post a new record, then run %s --record <record file> --from %s --return-to %s %d; if your context is past your handoff threshold, run %s --decline --return-to %s %d instead",
		pr, head, verdict, recordSHA, head, confirm, recordSHA, head, notify, session, returnTo, pr, notify, returnTo, pr)
}

// loadReviewHost is loadHostManifest plus the notify command the manifest hands a reviewer.
// Only a manifest hands one, so only then can a bad .agents/ateam.json fail the request.
func loadReviewHost(root, host string) (*hostManifest, string, error) {
	m, err := loadHostManifest(root, host)
	if err != nil || m == nil {
		return m, "", err
	}
	settings, _, err := state.LoadSettings(root)
	if err != nil {
		return nil, "", err
	}
	return m, notifyCommand(host, settings.Command()), nil
}

// notifyCommand starts every notify command handed to a reviewer (#516): the host by name, because a
// reviewer shell that keeps only core variables (codex's inherit = "core") resolves to cli and sends
// nothing, and the repo's ateam command, because a pinned repo may keep ateam off PATH behind a wrapper.
// host passed loadHostManifest's hostName check and ateam the settings' one-word check.
func notifyCommand(host, ateam string) string {
	return "ATEAM_HOST=" + host + " " + ateam + " review notify"
}

// sessionID bounds a session id that enters another session's prompt or a command's arguments. A leading '-'
// would read as an option there (#11).
var sessionID = regexp.MustCompile(`^[A-Za-z0-9._:][A-Za-z0-9._:-]{0,127}$`)

// sessionGrammar describes sessionID in error messages.
const sessionGrammar = "1 to 128 of A-Z a-z 0-9 . _ : -, not starting with -"

// reviewNotify tells the implementing session that the review record landed,
// through the host manifest's notify command, or prints the host tool to call.
// It reads only the record's sha; on the cli host it sends nothing.
func reviewNotify(ctx context.Context, root string, args []string, getenv func(string) string, out io.Writer, run launchRunner) int {
	fs := flag.NewFlagSet("review notify", flag.ContinueOnError)
	recordPath := fs.String("record", "", "the review record comment file that was posted")
	returnTo := fs.String("return-to", "", "the implementing session from the launch spec's return_to")
	from := fs.String("from", "", "your own session, named so the next round can come back to you (default: the host's thread or pane id)")
	decline := fs.Bool("decline", false, "decline a re-review instead of sending a record")
	if err := parseFlags(fs, args); err != nil {
		return parseExit(err, 2)
	}
	pr, err := strconv.Atoi(fs.Arg(0))
	if fs.NArg() != 1 || err != nil || pr <= 0 || (*recordPath == "") == !*decline {
		fmt.Fprintln(os.Stderr, "usage: ateam review notify (--record FILE [--from ID] | --decline) [--return-to ID] PR")
		return 2
	}
	// The target is --return-to alone: the environment names this reviewer's own pane or
	// thread, and defaulting to it sent the record back to the reviewer with exit 0 (#458).
	host, session, ok := hostOrExit(root, getenv)
	if !ok {
		return 2
	}
	target := *returnTo
	// The target enters the message as the --return-to of the commands it names.
	if target != "" && !sessionID.MatchString(target) {
		fmt.Fprintln(os.Stderr, "ateam review: --return-to must be "+sessionGrammar)
		return 2
	}
	if *from != "" {
		session = *from
	}
	if session != "" && !sessionID.MatchString(session) {
		fmt.Fprintln(os.Stderr, "ateam review: --from must be "+sessionGrammar)
		return 2
	}
	if target != "" && target == session {
		fmt.Fprintln(os.Stderr, "ateam review: --return-to names this reviewer's own session; pass the launch spec's return_to")
		return 2
	}
	var msg, sha string
	if *decline {
		msg = declineText(pr, target)
	} else {
		body, err := readReviewFile(*recordPath)
		if err != nil {
			fmt.Fprintf(os.Stderr, "ateam review: record: %v\n", err)
			return 2
		}
		rec, ok := review.ParseRecordComment(string(body))
		if !ok {
			fmt.Fprintln(os.Stderr, "ateam review: the record names no single reviewing agent and reviewed commit")
			return 2
		}
		sha = rec.SHA
		msg = notifyText(pr, sha, session, target)
		publishRecordStatus(ctx, root, rec)
	}
	if host == "cli" {
		if target == "" {
			return 0
		}
		// A silent exit 0 here read as delivery to reviewers whose shell lacked the host marker (#358).
		fmt.Fprintf(out, "notify: host cli has no notify; send %q to %q\n", msg, target)
		fmt.Fprintf(os.Stderr, "ateam review: notify: the host resolved to cli, so nothing was sent to %s; rerun with ATEAM_HOST set to your host%s\n", target, hostManifestList(root))
		return 1
	}
	manifest, err := loadHostManifest(root, host)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam review: %v\n", err)
		return 2
	}
	// A tool host needs a target too: Enjoy's queue_message with no conversation id queues into the caller's own (#458).
	if manifest != nil && (len(manifest.Notify.Command) > 0 || manifest.Notify.Tool != "") && target == "" {
		fmt.Fprintln(os.Stderr, "ateam review: notify needs --return-to on this host")
		return 2
	}
	switch {
	case manifest != nil && len(manifest.Notify.Command) > 0:
		if err := sendNotify(ctx, manifest, pr, sha, target, msg, run); err != nil {
			fmt.Fprintf(os.Stderr, "ateam review: %v\n", err)
			return 1
		}
	case manifest != nil && manifest.Notify.Tool != "":
		fmt.Fprintln(out, notifyTool(manifest, pr, sha, target, msg))
	default:
		fmt.Fprintf(out, "notify: host %s has no notify in .agents/hosts/%s.toml; send %q to %q\n", host, host, msg, target)
	}
	return 0
}

// recordCommitStatus is state.RecordCommitStatus. Notify's tests replace it so they run no fake gh: a freshly written
// one can outlast the status call timeout on a loaded machine (#414 review). Its own tests live in internal/state.
var recordCommitStatus = state.RecordCommitStatus

// publishRecordStatus sets ateam/review-record on the reviewed commit (#414), so the PR shows the verdict even when
// auto-merge lands before the author's next sync. It is informational: a failure is one warning, and the notify still
// goes out with its usual exit code.
func publishRecordStatus(ctx context.Context, root string, rec review.RecordComment) {
	if !state.CommitStatusesEnabled(root) {
		return
	}
	st, err := state.Refresh(ctx, root, false)
	if err != nil {
		fmt.Fprintf(os.Stderr, "ateam review: notify: warning: commit status: %v\n", err)
		return
	}
	if st.Forge.Provider != state.ForgeGitHub && st.Forge.Provider != state.ForgeGitea {
		return
	}
	if res, err := recordCommitStatus(ctx, root, st.Forge, rec); err != nil {
		fmt.Fprintf(os.Stderr, "ateam review: notify: warning: commit status: %v (%s)\n", err, res)
	}
}

// hostManifestList is " (one of: a, b)" naming the hosts with a manifest in
// .agents/hosts/, or "" when there are none.
func hostManifestList(root string) string {
	entries, _ := os.ReadDir(filepath.Join(root, ".agents", "hosts"))
	var hosts []string
	for _, e := range entries {
		if name, ok := strings.CutSuffix(e.Name(), ".toml"); ok && hostName.MatchString(name) {
			hosts = append(hosts, name)
		}
	}
	if len(hosts) == 0 {
		return ""
	}
	return " (one of: " + strings.Join(hosts, ", ") + ")"
}

// sendNotify runs the manifest's notify command for target; the message is
// appended as its own argument, never substituted into one.
func sendNotify(ctx context.Context, m *hostManifest, pr int, sha, target, msg string, run launchRunner) error {
	argv := expandArgs(m.Notify.Command, map[string]string{"pr": strconv.Itoa(pr), "sha": sha, "return_to": target})
	if err := run(ctx, append(argv, msg)); err != nil {
		return fmt.Errorf("notify command %q failed: %w", argv[0], err)
	}
	return nil
}

// notifyTool is the line naming the manifest's notify tool for target and the message.
func notifyTool(m *hostManifest, pr int, sha, target, msg string) string {
	tool := expandArgs([]string{m.Notify.Tool}, map[string]string{"pr": strconv.Itoa(pr), "sha": sha, "return_to": target})[0]
	return fmt.Sprintf("notify: %s; message: %s", tool, msg)
}

// reviewLaunchContext bounds a launch or notify command: a host's launch
// returns once the reviewer is started, and a synchronous cli reviewer is not
// started through a manifest.
func reviewLaunchContext() (context.Context, context.CancelFunc) {
	return context.WithTimeout(context.Background(), 2*time.Minute)
}
