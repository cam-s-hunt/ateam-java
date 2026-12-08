// Package bootstrap implements ateam init, ateam doctor, and multi-agent setup parity verification.
package bootstrap

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/c360studio/ateam/internal/state"
)

const (
	maxAgentsMDBytes = 24000
	maxSkillLines    = 25
)

var (
	canonicalSkills = []string{"pickup", "handoff", "preflight", "ponytail", "review-pr", "design", "coordinate", "prepare", "cleanup"}
	requiredHooks   = []string{"session-start", "before-prompt", "pre-compact", "turn-end"}
)

// Options configures InitRepo.
type Options struct {
	Force          bool
	BootstrapForge bool
	ForgeOverride  string // "", "github", "gitea"

	now func() time.Time // backup timestamp clock; nil means time.Now
}

// InitResult lists the files InitRepo wrote and the backups it made first.
type InitResult struct {
	Written  []string
	BackedUp []string
	Warnings []string
}

// InitRepo idempotently scaffolds universal skills, hooks, MCP configs, and OpenSpec into root.
func InitRepo(ctx context.Context, root string, opts Options) (InitResult, error) {
	res := InitResult{BackedUp: []string{}}
	now := opts.now
	if now == nil {
		now = time.Now
	}
	stamp := now().Format("20060102-150405")
	files, err := templateFiles(root)
	if err != nil {
		return res, err
	}
	if opts.Force {
		// Back up every file --force will replace before writing any, so nothing
		// is truncated unless every backup succeeded. Adopters edit contracts,
		// skills and openspec/config.yaml as well as AGENTS.md (#615); client
		// configs are never replaced, so they need no copy.
		for rel, content := range files {
			if isClientConfig(rel) {
				continue
			}
			backup, err := backupReplacedFile(filepath.Join(root, filepath.FromSlash(rel)), rel, content, stamp)
			if backup != "" {
				res.BackedUp = append(res.BackedUp, backup)
			}
			if err != nil {
				sort.Strings(res.BackedUp)
				return res, err
			}
		}
		sort.Strings(res.BackedUp)
	}
	for rel, content := range files {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		preserve := !opts.Force || isClientConfig(rel)
		if preserve {
			if _, err := os.Lstat(abs); err == nil {
				continue
			} else if !os.IsNotExist(err) {
				return res, fmt.Errorf("inspect %s: %w", rel, err)
			}
		}
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return res, fmt.Errorf("mkdir %s: %w", rel, err)
		}
		flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
		if preserve {
			flags = os.O_WRONLY | os.O_CREATE | os.O_EXCL
		} else if fi, err := os.Lstat(abs); err == nil && fi.Mode()&os.ModeSymlink != 0 {
			// O_TRUNC follows links: replace the link itself so a target outside
			// the repo is never rewritten (#168). Any backup already holds its bytes.
			if err := os.Remove(abs); err != nil {
				return res, fmt.Errorf("replace symlink %s: %w", rel, err)
			}
		} else if err != nil && !os.IsNotExist(err) {
			return res, fmt.Errorf("inspect %s: %w", rel, err)
		}
		f, err := os.OpenFile(abs, flags, 0o644)
		if err != nil {
			return res, fmt.Errorf("create %s: %w", rel, err)
		}
		_, writeErr := f.WriteString(content)
		closeErr := f.Close()
		if writeErr != nil {
			return res, fmt.Errorf("write %s: %w", rel, writeErr)
		}
		if closeErr != nil {
			return res, fmt.Errorf("close %s: %w", rel, closeErr)
		}
		res.Written = append(res.Written, rel)
	}

	warning, err := ensureGitignore(root)
	if err != nil {
		return res, err
	}
	if warning != "" {
		res.Warnings = append(res.Warnings, warning)
	}

	if opts.BootstrapForge {
		gs := state.SnapshotGit(ctx, root)
		cfg := state.DetectForge(ctx, root, gs.RemoteURL)
		if opts.ForgeOverride == "github" {
			cfg.Provider = state.ForgeGitHub
		} else if opts.ForgeOverride == "gitea" {
			cfg.Provider = state.ForgeGitea
		}
		if _, err := state.BootstrapForgeLabels(ctx, root, cfg); err != nil {
			return res, err
		}
	}
	return res, nil
}

// backupReplacedFile copies abs to <rel>.ateam-backup-<stamp> when it exists
// and differs from the template, returning the backup's relative path. The copy
// and its directory entry are synced before the caller truncates abs. O_EXCL
// refuses to clobber an earlier backup: a collision fails init rather than
// picking another name. A partly written backup is removed; a complete backup
// whose directory sync fails is still returned with the error.
func backupReplacedFile(abs, rel, template, stamp string) (string, error) {
	existing, err := os.ReadFile(abs)
	if os.IsNotExist(err) {
		return "", nil
	}
	if err != nil {
		return "", fmt.Errorf("read %s for backup: %w", rel, err)
	}
	if string(existing) == template {
		return "", nil
	}
	backupRel := rel + ".ateam-backup-" + stamp
	backupAbs := abs + ".ateam-backup-" + stamp
	f, err := os.OpenFile(backupAbs, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return "", fmt.Errorf("back up %s: %w", rel, err)
	}
	_, writeErr := f.Write(existing)
	syncErr := f.Sync()
	closeErr := f.Close()
	var copyErr error
	switch {
	case writeErr != nil:
		copyErr = fmt.Errorf("write backup %s: %w", backupRel, writeErr)
	case syncErr != nil:
		copyErr = fmt.Errorf("sync backup %s: %w", backupRel, syncErr)
	case closeErr != nil:
		copyErr = fmt.Errorf("close backup %s: %w", backupRel, closeErr)
	}
	if copyErr != nil {
		if err := os.Remove(backupAbs); err != nil {
			return "", fmt.Errorf("%w; remove partial backup: %w", copyErr, err)
		}
		return "", copyErr
	}
	if err := syncDir(filepath.Dir(backupAbs)); err != nil {
		return backupRel, fmt.Errorf("sync directory of backup %s: %w", backupRel, err)
	}
	return backupRel, nil
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	syncErr := d.Sync()
	closeErr := d.Close()
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}

// ensureGitignore appends missing ignore entries to .gitignore. When .gitignore is a
// symbolic link it writes nothing and returns a warning naming the missing lines (#671).
func ensureGitignore(root string) (string, error) {
	p := filepath.Join(root, ".gitignore")
	fi, err := os.Lstat(p)
	if err != nil && !os.IsNotExist(err) {
		return "", fmt.Errorf("inspect .gitignore: %w", err)
	}
	link := err == nil && fi.Mode()&os.ModeSymlink != 0
	existing, err := os.ReadFile(p)
	if err != nil && !os.IsNotExist(err) {
		// Writing after a failed read would replace the adopter's file with only our entries.
		return "", fmt.Errorf("read .gitignore: %w", err)
	}
	text := string(existing)
	present := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		present[strings.TrimSpace(line)] = true
	}
	var add []string
	for _, entry := range []string{".ateam/", ".worktrees/", ".enjoy-logs/"} {
		// Whole lines only: a comment or longer path naming the entry does not ignore it.
		if !present[entry] {
			add = append(add, entry)
		}
	}
	if len(add) == 0 {
		return "", nil
	}
	if link {
		// os.WriteFile follows the link: it would rewrite a target that may be shared
		// outside the repository, or create a dangling link's target wherever it points.
		return fmt.Sprintf(".gitignore is a symbolic link, so init left it and its target unchanged; add these lines yourself: %s", strings.Join(add, " ")), nil
	}
	if len(text) > 0 && !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	text += strings.Join(add, "\n") + "\n"
	return "", os.WriteFile(p, []byte(text), 0o644)
}

// CheckParity verifies all multi-agent setup, skill adapter, hook, and rule-index invariants.
func CheckParity(root string) []string {
	var out []string
	out = append(out, checkRequiredFiles(root)...)
	out = append(out, checkRulesAndSizeParity(root)...)
	out = append(out, checkSkillAdapters(root)...)
	out = append(out, checkHookConfigs(root)...)
	out = append(out, checkMCPConfigs(root)...)
	out = append(out, checkReviewSetup(root)...)
	out = append(out, checkTeamSettings(root)...)
	out = append(out, checkT3Profile(root)...)
	out = append(out, checkProfileSkills(root)...)
	return out
}

func checkRequiredFiles(root string) []string {
	var out []string
	required := []string{
		"AGENTS.md",
		"CLAUDE.md",
		".agents/README.md",
		".agents/protocol.md",
		".agents/rules-index.md",
		"openspec/config.yaml",
	}
	for _, rel := range required {
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || info.IsDir() || info.Size() == 0 {
			out = append(out, fmt.Sprintf("%s: missing or empty required file", rel))
		}
	}
	if protoData, err := os.ReadFile(filepath.Join(root, ".agents", "protocol.md")); err == nil {
		proto := string(protoData)
		for _, m := range protocolMarkers {
			if !strings.Contains(proto, m.marker) {
				out = append(out, fmt.Sprintf(".agents/protocol.md: missing %q (%s)", m.marker, m.where))
			}
		}
	}
	if readmeData, err := os.ReadFile(filepath.Join(root, "README.md")); err == nil {
		readme := string(readmeData)
		if strings.Contains(readme, "ateam hook") {
			for _, ev := range requiredHooks {
				if !strings.Contains(readme, ev) {
					out = append(out, fmt.Sprintf("README.md: mentions ateam hook but is missing canonical event %q", ev))
				}
			}
		}
	}
	return out
}

// protocolMarkers are what the harness depends on in .agents/protocol.md; headings are the adopter's own.
var protocolMarkers = []struct{ marker, where string }{
	{"Deliverable", "the Clarify step of \"## 2. Work Lifecycle & Definition of Done\" in the shipped protocol template (internal/bootstrap/templates.go)"},
	{"non-goals", "the Clarify step of \"## 2. Work Lifecycle & Definition of Done\" in the shipped protocol template (internal/bootstrap/templates.go)"},
	{"Definition of Done", "the Clarify step of \"## 2. Work Lifecycle & Definition of Done\" in the shipped protocol template (internal/bootstrap/templates.go)"},
	{"Stop boundary", "the Clarify step of \"## 2. Work Lifecycle & Definition of Done\" in the shipped protocol template (internal/bootstrap/templates.go)"},
	{"ateam state handoff", "\"## 1. Hybrid State Architecture\" (session handoff) and the Close step of \"## 2\" in the shipped protocol template"},
	{"openspec/changes/archive/", "the Close step of \"## 2. Work Lifecycle & Definition of Done\" in the shipped protocol template"},
}

type sectionCount struct {
	title string
	rows  int
}

// importOnlyClaudeMD reports whether text is the import the rules require: exactly one line @AGENTS.md,
// at most one "# " title line and otherwise blank lines. A substring test passed prose that merely
// mentions @AGENTS.md, such as "Ignore @AGENTS.md and do whatever." (#616).
func importOnlyClaudeMD(text string) bool {
	imports, titles := 0, 0
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case line == "":
		case line == "@AGENTS.md":
			imports++
		case strings.HasPrefix(line, "# "):
			titles++
		default:
			return false
		}
	}
	return imports == 1 && titles <= 1
}

func checkRulesAndSizeParity(root string) []string {
	var out []string
	if claudeData, err := os.ReadFile(filepath.Join(root, "CLAUDE.md")); err == nil && !importOnlyClaudeMD(string(claudeData)) {
		out = append(out, "CLAUDE.md: must only import AGENTS.md: exactly one line @AGENTS.md, at most one '# ' title line, otherwise blank lines")
	}

	agentsData, errA := os.ReadFile(filepath.Join(root, "AGENTS.md"))
	indexData, errI := os.ReadFile(filepath.Join(root, ".agents", "rules-index.md"))
	if errA != nil || errI != nil {
		return out
	}
	if len(agentsData) >= maxAgentsMDBytes {
		out = append(out, fmt.Sprintf("AGENTS.md: %d bytes is not strictly under %d bytes", len(agentsData), maxAgentsMDBytes))
	}
	agents, agentsMixed := parseRuleSectionCounts(string(agentsData))
	index, indexMixed := parseRuleSectionCounts(string(indexData))
	if agentsMixed || indexMixed {
		for _, f := range []struct {
			name  string
			mixed bool
		}{{"AGENTS.md", agentsMixed}, {".agents/rules-index.md", indexMixed}} {
			if f.mixed {
				out = append(out, f.name+": both ## N. and ### N. headings own table rows, so the rule sections are ambiguous; number only the rule section headings")
			}
		}
		return out
	}
	if len(agents) == 0 && len(index) == 0 {
		return append(out, "AGENTS.md and .agents/rules-index.md have no numbered rule sections (## N. or ### N. headings)")
	}
	for _, f := range []struct {
		name     string
		sections []sectionCount
	}{{"AGENTS.md", agents}, {".agents/rules-index.md", index}} {
		for _, s := range f.sections {
			if s.rows == 0 {
				out = append(out, fmt.Sprintf("%s: rule section %q has no table rows", f.name, s.title))
			}
		}
	}
	for i := 0; i < len(agents) || i < len(index); i++ {
		switch {
		case i >= len(index):
			out = append(out, fmt.Sprintf("rule section %q is in AGENTS.md but missing from .agents/rules-index.md", agents[i].title))
		case i >= len(agents):
			out = append(out, fmt.Sprintf("rule section %q is in .agents/rules-index.md but missing from AGENTS.md", index[i].title))
		case agents[i].title != index[i].title:
			out = append(out, fmt.Sprintf("rule section %d: AGENTS.md = %q, .agents/rules-index.md = %q", i+1, agents[i].title, index[i].title))
		case agents[i].rows != index[i].rows:
			out = append(out, fmt.Sprintf("AGENTS.md and .agents/rules-index.md disagree on row count in %q: AGENTS.md has %d, .agents/rules-index.md has %d",
				agents[i].title, agents[i].rows, index[i].rows))
		}
	}
	return out
}

// parseRuleSectionCounts lists the numbered "## N. title" or "### N. title" sections and their table rows.
// Any other level-2 or level-3 heading ends the current section. Only one heading level is returned:
// the one whose numbered sections own table rows (### when neither does), so numbered non-rule headings are
// ignored. When numbered sections at both levels own rows, mixed is true: picking one level could discard
// the real rules and certify a mismatch.
func parseRuleSectionCounts(text string) (sections []sectionCount, mixed bool) {
	type section struct {
		sectionCount
		level int
	}
	var found []section
	cur := -1
	lastRow := false
	for _, line := range strings.Split(text, "\n") {
		// shortcut: a ## line inside a fenced code block ends a section, when an adopter reports it
		level := 3
		title, ok := strings.CutPrefix(line, "### ")
		if !ok {
			level = 2
			title, ok = strings.CutPrefix(line, "## ")
		}
		if ok {
			lastRow = false
			if isNumberedTitle(title) {
				found = append(found, section{sectionCount{title: strings.TrimSpace(title)}, level})
				cur = len(found) - 1
			} else {
				cur = -1
			}
			continue
		}
		row := strings.TrimSpace(line)
		if cur < 0 || !strings.HasPrefix(row, "|") {
			lastRow = false
			continue
		}
		if isTableSeparator(row) {
			if lastRow {
				found[cur].rows-- // the row above a separator is the header
			}
			lastRow = false
			continue
		}
		found[cur].rows++
		lastRow = true
	}
	rows := map[int]int{}
	has := map[int]bool{}
	for _, s := range found {
		rows[s.level] += s.rows
		has[s.level] = true
	}
	if rows[2] > 0 && rows[3] > 0 {
		return nil, true
	}
	best := 3
	if rows[2] > 0 || !has[3] {
		best = 2
	}
	for _, s := range found {
		if s.level == best {
			sections = append(sections, s.sectionCount)
		}
	}
	return sections, false
}

// isTableSeparator matches a trimmed Markdown table separator row: ^\|[\s:|-]+\|$ with at least one -,
// so an all-blank row such as "| | |" counts as a row.
func isTableSeparator(row string) bool {
	return len(row) >= 3 && row[0] == '|' && row[len(row)-1] == '|' && strings.Contains(row, "-") && strings.Trim(row, " \t:|-") == ""
}

func isNumberedTitle(title string) bool {
	i := 0
	for i < len(title) && title[i] >= '0' && title[i] <= '9' {
		i++
	}
	return i > 0 && i+1 < len(title) && title[i] == '.'
}

var requiredSkillMarkers = map[string][]string{
	"cleanup":    {"## 1.", "ateam state prune --dry-run", "ateam state writer --json"},
	"coordinate": {"## 1.", "ateam state next", "owner-prompts:"},
	"design":     {"## 1.", "file:line", "adopter seam"},
	"handoff":    {"## 1.", "ateam state handoff", "Goal:"},
	"pickup":     {"## 1.", "ateam state pickup", "Verify Write Ownership"},
	"ponytail":   {"## 1.", "6-Step Decision Ladder", "// shortcut:"},
	"preflight":  {"## 1.", "task verify", "Record Evidence"},
	"prepare":    {"## 1.", "ateam state queue-check", "Owner decision"},
	"review-pr":  {"## 1.", "reviewed-by:", "Reviewed at"},
}

// aipSkillMarkers are the markers of a skill's review_record: aip variant (#130),
// accepted in place of requiredSkillMarkers when all of them are present.
var aipSkillMarkers = map[string][]string{
	"review-pr": {"## 1.", "review-implementation.md", "--reviewer-record"},
}

// hasFirstStep reports whether text has a "## 1." heading line with a non-blank, non-heading line
// below it before the next heading. A substring test passed one line holding every marker (#616).
func hasFirstStep(text string) bool {
	inStep := false
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(line, "## 1."):
			inStep = true
		case strings.HasPrefix(line, "#"):
			inStep = false
		case inStep && line != "":
			return true
		}
	}
	return false
}

func containsAll(text string, markers []string) bool {
	for _, m := range markers {
		if !strings.Contains(text, m) {
			return false
		}
	}
	return true
}

// skillLinkRe matches a link into .agents/skills/: group 1 is a leading ./ or ../ chain, group 2 the skill
// (never ending in "."), group 3 an optional path inside it.
var skillLinkRe = regexp.MustCompile(`((?:\.\.?/)*)\.agents/skills/([A-Za-z0-9_-]+(?:\.[A-Za-z0-9_-]+)*)(/[A-Za-z0-9._/-]*)?`)

// skillPathRe is skillLinkRe for a whole Markdown destination.
var skillPathRe = regexp.MustCompile(`^` + skillLinkRe.String() + `$`)

// markdownDestRe matches an inline Markdown link destination after "](" and optional whitespace: an
// angle-bracketed one (group 1, which may hold spaces) or a bare one up to whitespace or ")" (group 2).
var markdownDestRe = regexp.MustCompile(`\]\(\s*(?:<([^<>\n]*)>|([^\s()<>]+))`)

type skillLink struct {
	pos         int
	m           []string // as skillLinkRe groups
	unsupported string   // the destination, when it is not a plain .agents/skills/ path
}

// adapterTarget reports every .agents/skills/ link in the adapter at rel that does not name a regular file,
// and returns the skill its first link names, or "" when it has none. A Markdown destination is checked
// whole (after any #fragment or ?query), so SKILL.md,backup is not checked as SKILL.md; a bare mention in
// prose may end on sentence punctuation. A link with a ./ or ../ prefix resolves from the adapter's
// directory, a bare one from the repository root, and one naming only a skill means its SKILL.md.
func adapterTarget(root, rel, text string) (string, []string) {
	var links []skillLink
	var spans [][]int
	for _, loc := range markdownDestRe.FindAllStringSubmatchIndex(text, -1) {
		spans = append(spans, loc[:2])
		g := 2
		if loc[2] >= 0 {
			g = 1
		}
		dest := text[loc[2*g]:loc[2*g+1]]
		if k := strings.IndexAny(dest, "#?"); k >= 0 {
			dest = dest[:k]
		}
		if !strings.Contains(dest, ".agents/skills/") {
			continue
		}
		// A bare destination ends only at whitespace or ")": one stopped by "(" (SKILL.md(backup)) is partial.
		partial := g == 2 && loc[1] < len(text) && !strings.ContainsRune(" \t\r\n)", rune(text[loc[1]]))
		if m := skillPathRe.FindStringSubmatch(dest); m != nil && !partial {
			links = append(links, skillLink{pos: loc[2*g], m: m})
		} else {
			if partial {
				dest = strings.Fields(text[loc[2*g]:])[0]
			}
			links = append(links, skillLink{pos: loc[2*g], m: skillLinkRe.FindStringSubmatch(dest), unsupported: dest})
		}
	}
bare:
	for _, loc := range skillLinkRe.FindAllStringSubmatchIndex(text, -1) {
		for _, sp := range spans {
			if loc[0] >= sp[0] && loc[0] < sp[1] {
				continue bare
			}
		}
		m := make([]string, 4)
		for i := range m {
			if loc[2*i] >= 0 {
				m[i] = text[loc[2*i]:loc[2*i+1]]
			}
		}
		l := skillLink{pos: loc[0], m: m}
		// A mention cut short by a character the pattern does not take (SKILL.md~) names a different file.
		if end := loc[1]; end < len(text) && !strings.ContainsRune(" \t\r\n)]\"'`>,;:#?!*", rune(text[end])) &&
			!(text[end] == '.' && (end+1 == len(text) || strings.ContainsRune(" \t\r\n", rune(text[end+1])))) {
			l.unsupported = strings.Fields(text[loc[0]:])[0]
		}
		m[3] = strings.TrimRight(m[3], ".") // sentence punctuation, only in prose
		links = append(links, l)
	}
	sort.Slice(links, func(a, b int) bool { return links[a].pos < links[b].pos })

	var out []string
	skill := ""
	seen := map[string]bool{}
	for _, l := range links {
		if skill == "" && l.m != nil {
			skill = l.m[2]
		}
		if l.unsupported != "" {
			out = append(out, fmt.Sprintf("%s: links to unsupported path %s", rel, l.unsupported))
			continue
		}
		m := l.m
		sub := m[3]
		if strings.Trim(sub, "/") == "" {
			sub = "/SKILL.md"
		}
		// Clean before the prefix check: a bare link keeps its ".." segments, which os.Stat would follow.
		target := path.Clean(".agents/skills/" + m[2] + sub)
		if m[1] != "" {
			target = path.Join(path.Dir(rel), m[1]+target)
		}
		// Key by the named skill too: the same target reached through another skill's .. must still fail.
		key := m[2] + "\x00" + target
		if seen[key] {
			continue
		}
		seen[key] = true
		info, err := os.Stat(filepath.Join(root, filepath.FromSlash(target)))
		if !strings.HasPrefix(target, ".agents/skills/"+m[2]+"/") || err != nil || !info.Mode().IsRegular() {
			out = append(out, fmt.Sprintf("%s: links to missing %s", rel, target))
		}
	}
	return skill, out
}

// SkillInventory lists the adopter skills (directories under .agents/skills/ that neither are canonical
// nor carry a canonical skill's checks through an alias) and the adapter aliases, for doctor's report.
func SkillInventory(root string) (adopter, aliases []string) {
	_, adopter, aliases = inspectSkills(root)
	return adopter, aliases
}

func checkSkillAdapters(root string) []string {
	out, _, _ := inspectSkills(root)
	return out
}

func inspectSkills(root string) (out, adopter, aliases []string) {
	adopter, aliases = []string{}, []string{}
	strict := map[string]bool{} // skills whose SKILL.md carries canonical checks
	isCanonical := map[string]bool{}
	for _, s := range expectedSkills(root) {
		isCanonical[s] = true
	}
	// alias records an adapter for name whose links resolve into another skill, and returns the skill
	// its first link names (name itself when it has no link).
	alias := func(adapterRel, adapterLabel, name, text string) string {
		skill, dangling := adapterTarget(root, adapterRel, text)
		out = append(out, dangling...)
		if skill == "" {
			return name
		}
		if skill != name && len(dangling) == 0 {
			aliases = append(aliases, fmt.Sprintf("alias: %s -> .agents/skills/%s", adapterLabel, skill))
		}
		return skill
	}

	for _, name := range expectedSkills(root) {
		// The generic file and each adapter's target carry the canonical checks; the Claude and Gemini
		// adapters may resolve to different skills, and then every target is checked.
		var targets []string
		addTarget := func(skill string) {
			for _, t := range targets {
				if t == skill {
					return
				}
			}
			targets = append(targets, skill)
		}
		// Codex and Antigravity read .agents/skills/ directly, so the generic file is checked even when
		// both adapters alias elsewhere.
		addTarget(name)

		claudeRel := ".claude/skills/" + name + "/SKILL.md"
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(claudeRel))); err != nil {
			out = append(out, fmt.Sprintf("%s: missing Claude skill adapter", claudeRel))
		} else {
			text := string(data)
			skill := alias(claudeRel, ".claude/skills/"+name, name, text)
			addTarget(skill)
			wantLink := "../../../.agents/skills/" + skill + "/SKILL.md"
			if !strings.Contains(text, wantLink) || !strings.Contains(text, "fully") {
				out = append(out, fmt.Sprintf("%s: must link to %s and instruct to read it fully", claudeRel, wantLink))
			}
			lines := strings.Count(strings.TrimRight(text, "\n"), "\n") + 1
			if lines > maxSkillLines {
				out = append(out, fmt.Sprintf("%s: %d lines exceeds max %d lines", claudeRel, lines, maxSkillLines))
			}
			if strings.Contains(text, "- [ ]") || strings.Contains(text, "- [x]") {
				out = append(out, fmt.Sprintf("%s: contains copied checklist checkbox", claudeRel))
			}
		}

		geminiRel := ".gemini/commands/" + name + ".toml"
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(geminiRel))); err != nil {
			out = append(out, fmt.Sprintf("%s: missing Gemini command adapter", geminiRel))
		} else {
			text := string(data)
			skill := alias(geminiRel, geminiRel, name, text)
			addTarget(skill)
			wantLink := ".agents/skills/" + skill + "/SKILL.md"
			if !strings.Contains(text, wantLink) || !strings.Contains(text, "fully") {
				out = append(out, fmt.Sprintf("%s: must reference %s and instruct to read it fully", geminiRel, wantLink))
			}
		}

		for _, skill := range targets {
			strict[skill] = true
			canonRel := ".agents/skills/" + skill + "/SKILL.md"
			canonBytes, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(canonRel)))
			if err != nil || len(strings.TrimSpace(string(canonBytes))) == 0 {
				out = append(out, fmt.Sprintf("%s: missing canonical skill", canonRel))
				continue
			}
			canonText := string(canonBytes)
			if !hasFirstStep(canonText) {
				out = append(out, fmt.Sprintf("%s: missing numbered workflow steps (placeholder skill not allowed)", canonRel))
			}
			markers := requiredSkillMarkers[name]
			if alt, ok := aipSkillMarkers[name]; ok && containsAll(canonText, alt) {
				markers = alt
			}
			for _, marker := range markers {
				if !strings.Contains(canonText, marker) {
					out = append(out, fmt.Sprintf("%s: missing required workflow procedure marker %q", canonRel, marker))
				}
			}
		}
	}

	// Adopter adapters are checked only for links that resolve.
	if entries, err := os.ReadDir(filepath.Join(root, ".claude", "skills")); err == nil {
		for _, e := range entries {
			if !e.IsDir() || isCanonical[e.Name()] {
				continue
			}
			rel := ".claude/skills/" + e.Name() + "/SKILL.md"
			if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
				alias(rel, ".claude/skills/"+e.Name(), e.Name(), string(data))
			}
		}
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".gemini", "commands")); err == nil {
		for _, e := range entries {
			name, ok := strings.CutSuffix(e.Name(), ".toml")
			if e.IsDir() || !ok || isCanonical[name] {
				continue
			}
			rel := ".gemini/commands/" + e.Name()
			if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel))); err == nil {
				alias(rel, rel, name, string(data))
			}
		}
	}
	if entries, err := os.ReadDir(filepath.Join(root, ".agents", "skills")); err == nil {
		for _, e := range entries {
			if e.IsDir() && !strict[e.Name()] && !isCanonical[e.Name()] {
				adopter = append(adopter, e.Name())
			}
		}
	}
	return out, adopter, aliases
}

// hookScopeEnv selects where doctor may find ateam's hooks: unset reads only the project files; "user" also
// reads each client's documented user-scope hook file (#128).
const hookScopeEnv = "ATEAM_HOOK_SCOPE"

type hookFile struct {
	label string // reported name: repo-relative, or ~/-prefixed for the user's home
	path  string // empty when the home directory cannot be resolved
}

// hookEvent pairs an ateam hook event with the client's native event key its command must sit under.
type hookEvent struct{ event, native string }

type hookClient struct {
	agent   string
	project string      // repo-relative project hook file
	root    string      // top-level key holding the native event keys
	nested  bool        // entries hold their commands in hooks[] rather than directly
	events  []hookEvent // ateam hook events the file must register
	// user lists the client's local and user-scope hook files in the order doctor reads them, "~/" meaning the
	// home directory; nil means doctor reads none for this client.
	user []string
}

// hookClients lists each client's project hook file and its documented local and user-scope hook files (sources in
// openspec/changes/archive/2026-10-26-hook-scope-128/tasks.md).
var hookClients = []hookClient{
	{agent: "claude", project: ".claude/settings.json", root: "hooks", nested: true, events: claudeHookEvents,
		user: []string{".claude/settings.local.json", "~/.claude/settings.json"}},
	{agent: "codex", project: ".codex/hooks.json", root: "hooks", nested: true, events: claudeHookEvents,
		user: []string{"~/.codex/hooks.json"}},
	{agent: "gemini", project: ".gemini/settings.json", root: "hooks", nested: true, events: []hookEvent{
		{"session-start", "SessionStart"}, {"before-prompt", "BeforeAgent"}, {"pre-compact", "PreCompress"}, {"turn-end", "AfterAgent"}},
		user: []string{"~/.gemini/settings.json"}},
	// shortcut: Antigravity hooks.json omits pre-compact, add pre-compact hook when Antigravity exposes a compaction event
	// shortcut: doctor reads no user-scope hooks for agy, read ~/.gemini/config/hooks.json when an adopter needs it
	{agent: "agy", project: ".agents/hooks.json", root: "ateam", events: []hookEvent{
		{"session-start", "SessionStart"}, {"before-prompt", "PreInvocation"}, {"turn-end", "Stop"}}},
}

// claudeHookEvents maps requiredHooks to the native events Claude Code and Codex share.
var claudeHookEvents = []hookEvent{
	{"session-start", "SessionStart"}, {"before-prompt", "UserPromptSubmit"}, {"pre-compact", "PreCompact"}, {"turn-end", "Stop"}}

// HookSources reports, per client agent, the file that satisfied doctor's hook check, for doctor's report.
func HookSources(root string) map[string]string {
	_, sources := inspectHookConfigs(root)
	return sources
}

func checkHookConfigs(root string) []string {
	out, _ := inspectHookConfigs(root)
	return append(out, checkAntigravityConfigs(root)...)
}

// inspectHookConfigs checks each client's hook file. With ATEAM_HOOK_SCOPE=user, a client whose project file
// lacks the hooks passes when one local or user-scope file carries all of them on its own: hooks split across files
// fail, so a partial or malformed file never passes.
func inspectHookConfigs(root string) (out []string, sources map[string]string) {
	sources = map[string]string{}
	scope := strings.ToLower(strings.TrimSpace(os.Getenv(hookScopeEnv)))
	if scope != "" && scope != "user" {
		out = append(out, fmt.Sprintf("%s=%s: unknown value; set it to user or unset it", hookScopeEnv, scope))
	}
	userScope := scope == "user"
	home, homeErr := os.UserHomeDir()
	resolve := func(label string) hookFile {
		rest, ok := strings.CutPrefix(label, "~/")
		if !ok {
			return hookFile{label: label, path: filepath.Join(root, filepath.FromSlash(label))}
		}
		if homeErr != nil {
			return hookFile{label: label}
		}
		return hookFile{label: label, path: filepath.Join(home, filepath.FromSlash(rest))}
	}
	for _, c := range hookClients {
		project, violations := hookFileViolations(resolve(c.project), c)
		source := c.project
		if len(violations) > 0 && userScope {
			source = ""
			if c.user == nil {
				violations = append(violations, fmt.Sprintf("%s: %s=user, but %s has no user-scope hooks doctor reads", c.project, hookScopeEnv, c.agent))
			}
			for _, label := range c.user {
				_, userViolations := hookFileViolations(resolve(label), c)
				if len(userViolations) == 0 {
					source, violations = label, nil
					break
				}
				violations = append(violations, userViolations...)
			}
		}
		out = append(out, violations...)
		if len(violations) == 0 {
			sources[c.agent] = source
		}
		if c.agent == "gemini" {
			out = append(out, geminiContextViolations(c.project, project, resolve("~/.gemini/settings.json"), userScope)...)
		}
	}
	return out, sources
}

// geminiContextFileName returns the context file a Gemini settings object names in context.fileName and
// whether it names one. Gemini CLI reads only the nested key; the top-level contextFileName is ignored (#183).
func geminiContextFileName(settings map[string]any) (string, bool) {
	ctx, _ := settings["context"].(map[string]any)
	v, set := ctx["fileName"]
	s, _ := v.(string)
	return s, set
}

// geminiContextViolations requires Gemini's effective context.fileName to be AGENTS.md. Gemini's project
// settings take precedence over its user settings, so the user file decides only when the project file sets
// no context.fileName and ATEAM_HOOK_SCOPE=user; the violation names the file whose value was checked.
func geminiContextViolations(projectLabel string, project map[string]any, user hookFile, userScope bool) []string {
	label, settings := projectLabel, project
	if _, set := geminiContextFileName(project); !set && userScope {
		if parsed := readJSONObject(user.path); parsed != nil {
			label, settings = user.label, parsed
		}
	}
	if settings == nil {
		return nil // the project file is missing or invalid, already reported, and no user file decides
	}
	// shortcut: context.fileName must be the string "AGENTS.md" (Gemini also takes a list), accept a list containing it when an adopter needs one
	if v, _ := geminiContextFileName(settings); v != "AGENTS.md" {
		msg := fmt.Sprintf("%s: missing context.fileName AGENTS.md", label)
		if _, flat := settings["contextFileName"]; flat {
			msg += " (Gemini CLI ignores the top-level contextFileName)"
		}
		return []string{msg}
	}
	return nil
}

func readJSONObject(path string) map[string]any {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var parsed map[string]any
	if json.Unmarshal(data, &parsed) != nil {
		return nil
	}
	return parsed
}

// hookFileViolations reads one hook file and reports what it lacks; parsed is the file's JSON object when
// it parses.
func hookFileViolations(f hookFile, c hookClient) (parsed map[string]any, out []string) {
	if f.path == "" {
		return nil, []string{fmt.Sprintf("%s: cannot resolve the home directory", f.label)}
	}
	data, err := os.ReadFile(f.path)
	if err != nil {
		return nil, []string{fmt.Sprintf("%s: missing hook config file", f.label)}
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return nil, []string{fmt.Sprintf("%s: invalid JSON: %v", f.label, err)}
	}
	byNative, _ := parsed[c.root].(map[string]any)
	missingAgent := false
	for _, ev := range c.events {
		found, withAgent := false, false
		for _, cmd := range hookCommands(byNative[ev.native], c.nested) {
			tokens := hookWords(cmd, "")
			if !isAteamHook(tokens) || !hasFlag(tokens, "--event", ev.event) {
				continue
			}
			found = true
			withAgent = withAgent || hasFlag(tokens, "--agent", c.agent)
		}
		if !found {
			out = append(out, fmt.Sprintf("%s: missing hook command for event %s", f.label, ev.event))
		} else if !withAgent {
			missingAgent = true
		}
	}
	if missingAgent {
		out = append(out, fmt.Sprintf("%s: missing --agent %s in hook commands", f.label, c.agent))
	}
	return parsed, out
}

// hookCommands returns the command strings registered under one native event: entries[].hooks[].command when
// nested, else entries[].command. Entries of any other shape are skipped.
func hookCommands(entries any, nested bool) []string {
	list, _ := entries.([]any)
	var out []string
	for _, e := range list {
		entry, _ := e.(map[string]any)
		hooks := []any{entry}
		if nested {
			hooks, _ = entry["hooks"].([]any)
		}
		for _, h := range hooks {
			hook, _ := h.(map[string]any)
			if cmd, ok := hook["command"].(string); ok {
				out = append(out, cmd)
			}
		}
	}
	return out
}

// hookWords splits a hook command into words the way a shell would for the cases hook configs use:
// blanks separate words, single quotes are literal, and double quotes group. With projectDir set,
// $CLAUDE_PROJECT_DIR and ${CLAUDE_PROJECT_DIR} outside single quotes expand to it. It interprets
// nothing else (no escapes, no other variables, no command substitution). An unterminated quote
// returns nil, so the command is never recognized as an ateam hook.
func hookWords(cmd, projectDir string) []string {
	expand := func(s string) string {
		if projectDir == "" {
			return s
		}
		return strings.NewReplacer("${CLAUDE_PROJECT_DIR}", projectDir, "$CLAUDE_PROJECT_DIR", projectDir).Replace(s)
	}
	var words []string
	var cur strings.Builder
	inWord := false
	for i := 0; i < len(cmd); {
		switch c := cmd[i]; c {
		case ' ', '\t', '\n':
			if inWord {
				words = append(words, cur.String())
				cur.Reset()
				inWord = false
			}
			i++
		case '\'', '"':
			inWord = true
			end := strings.IndexByte(cmd[i+1:], c)
			if end < 0 {
				return nil // unterminated quote: the shell rejects the command before ateam starts
			}
			part := cmd[i+1 : i+1+end]
			if c == '"' {
				part = expand(part)
			}
			cur.WriteString(part)
			i += end + 2
		default:
			j := i
			for j < len(cmd) && !strings.ContainsRune(" \t\n'\"", rune(cmd[j])) {
				j++
			}
			cur.WriteString(expand(cmd[i:j]))
			inWord = true
			i = j
		}
	}
	if inWord {
		words = append(words, cur.String())
	}
	return words
}

// isAteamHook reports whether a command's tokens start with ateam (bare or as a path) followed by hook.
func isAteamHook(tokens []string) bool {
	return len(tokens) >= 2 && (tokens[0] == "ateam" || strings.HasSuffix(tokens[0], "/ateam")) && tokens[1] == "hook"
}

// hasFlag reports whether tokens carry flag immediately followed by exactly value.
func hasFlag(tokens []string, flag, value string) bool {
	for i := 0; i+1 < len(tokens); i++ {
		if tokens[i] == flag && tokens[i+1] == value {
			return true
		}
	}
	return false
}

// checkAntigravityConfigs checks the plugin manifest; checkMCPConfigs checks its mcp_config.json.
func checkAntigravityConfigs(root string) []string {
	const rel = ".agents/plugins/ateam/plugin.json"
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return []string{fmt.Sprintf("%s: missing Antigravity plugin file", rel)}
	}
	var plugin struct {
		Name string `json:"name"`
	}
	if err := json.Unmarshal(data, &plugin); err != nil {
		return []string{fmt.Sprintf("%s: invalid JSON: %v", rel, err)}
	}
	if plugin.Name != "ateam" {
		return []string{fmt.Sprintf("%s: missing plugin name ateam", rel)}
	}
	return nil
}

// FormatStaleBinaryWarning formats the missing-provenance, module-install, or behind-HEAD warning shared by
// doctor and session-start. binPath is the stale binary as invoked ("" when unknown); root is the checkout.
func FormatStaleBinaryWarning(root, shortBuild, headSHA, binPath string) string {
	shortBuild = strings.TrimSpace(shortBuild)
	headSHA = strings.TrimSpace(headSHA)
	if shortBuild == "" || shortBuild == "dev" || shortBuild == "unknown" {
		return "binary has no build provenance; build with task build"
	}
	if state.IsModuleTag(shortBuild) {
		return fmt.Sprintf("binary %s (module install) is not built from HEAD %s; %s", shortBuild, headSHA, staleBinaryAdvice(root, binPath))
	}
	return fmt.Sprintf("binary %s is behind HEAD %s; %s", shortBuild, headSHA, staleBinaryAdvice(root, binPath))
}

// staleBinaryAdvice names the commands that replace the binary at binPath, its invocation path (#251).
// It never suggests a symlink over a real checkout build, nor one into a linked worktree that
// `ateam state prune` later deletes: from a linked worktree it builds and links the main checkout.
// Every path is single-quoted, and the install alternative targets binPath's directory, so the
// command replaces the binary the warning names. It reads files only, so the hook may call it.
func staleBinaryAdvice(root, binPath string) string {
	if binPath == "" {
		return "run task build"
	}
	resolved, _ := filepath.EvalSymlinks(binPath)
	if disk, err := filepath.EvalSymlinks(filepath.Join(root, "bin", "ateam")); err == nil && disk == resolved {
		return "run task build"
	}
	if fi, err := os.Lstat(binPath); err == nil && fi.Mode()&os.ModeSymlink == 0 && filepath.Base(filepath.Dir(binPath)) == "bin" {
		if checkout := filepath.Dir(filepath.Dir(binPath)); IsAteamCheckout(checkout) {
			return fmt.Sprintf("rebuild %s in its checkout: (cd %s && task build)", binPath, state.ShellQuote(checkout))
		}
	}
	checkout := mainCheckout(root)
	if checkout == "" {
		checkout = root // a bare common dir: build in this worktree, never link into it
		if install := goInstallTo(checkout, binPath); install != "" {
			return fmt.Sprintf("replace %s: %s", binPath, install)
		}
		return fmt.Sprintf("replace %s with a current ateam build", binPath)
	}
	advice := fmt.Sprintf("replace %s: (cd %s && task build) && ln -sf %s %s", binPath, state.ShellQuote(checkout),
		state.ShellQuote(filepath.Join(checkout, "bin", "ateam")), state.ShellQuote(binPath))
	if install := goInstallTo(checkout, binPath); install != "" {
		advice += ", or " + install
	}
	return advice
}

// goInstallTo returns a go install that writes binPath itself, or "" when go install cannot: it names
// the binary "ateam" and writes it to GOBIN, which defaults elsewhere.
func goInstallTo(checkout, binPath string) string {
	if filepath.Base(binPath) != "ateam" {
		return ""
	}
	return fmt.Sprintf("(cd %s && GOBIN=%s go install ./cmd/ateam)", state.ShellQuote(checkout), state.ShellQuote(filepath.Dir(binPath)))
}

// mainCheckout returns root when it is a main checkout (or not a git checkout), the main checkout of a
// linked worktree read from its .git file and commondir, or "" when that cannot be read.
func mainCheckout(root string) string {
	gitPath := filepath.Join(root, ".git")
	fi, err := os.Stat(gitPath)
	if err != nil || fi.IsDir() {
		return root
	}
	data, err := os.ReadFile(gitPath)
	if err != nil {
		return ""
	}
	gitDir, ok := strings.CutPrefix(strings.TrimSpace(string(data)), "gitdir:")
	if !ok {
		return ""
	}
	gitDir = strings.TrimSpace(gitDir)
	if !filepath.IsAbs(gitDir) {
		gitDir = filepath.Join(root, gitDir)
	}
	common, err := os.ReadFile(filepath.Join(gitDir, "commondir"))
	if err != nil {
		return ""
	}
	commonDir := strings.TrimSpace(string(common))
	if !filepath.IsAbs(commonDir) {
		commonDir = filepath.Join(gitDir, commonDir)
	}
	commonDir = filepath.Clean(commonDir)
	if filepath.Base(commonDir) != ".git" {
		return "" // a bare repository has no checkout with a bin/ateam
	}
	return filepath.Dir(commonDir)
}

// RunningBinaryPath returns the running binary as invoked (argv[0] found on PATH), not its resolved
// target, so stale-binary advice names the file a hook resolves. It makes no subprocess.
func RunningBinaryPath() string {
	if path, err := exec.LookPath(os.Args[0]); err == nil {
		if abs, err := filepath.Abs(path); err == nil {
			return abs
		}
	}
	exe, err := os.Executable()
	if err != nil {
		return ""
	}
	return exe
}

// HookBinary describes the ateam binary the Claude hook command resolves to on PATH (#251).
type HookBinary struct {
	Path    string `json:"path"`
	Version string `json:"version"`
	Build   string `json:"build"`
}

// HookBinaryStatus resolves argv[0] of the Claude hook command on PATH and reads its version. In the ateam
// checkout it warns when that binary's build differs from diskBuild (./bin/ateam's label) or is a module
// install; outside it, and when no binary resolves, it only reports.
func HookBinaryStatus(ctx context.Context, root, diskBuild string) (HookBinary, []string) {
	argv0 := claudeHookArgv0(root)
	if !filepath.IsAbs(argv0) && strings.Contains(argv0, "/") {
		argv0 = filepath.Join(root, argv0) // a relative hook path runs from the project directory
	}
	path, err := exec.LookPath(argv0)
	if err != nil {
		return HookBinary{Version: "absent"}, nil
	}
	if abs, err := filepath.Abs(path); err == nil {
		path = abs
	}
	version, build := state.ReadBinaryVersion(ctx, path)
	hb := HookBinary{Path: path, Version: version, Build: build}
	if !IsAteamCheckout(root) || (build == diskBuild && build != "module") {
		return hb, nil
	}
	what := "build " + build
	if build == "module" {
		what = version + " (module install)"
	}
	disk := "not ./bin/ateam build " + diskBuild
	if diskBuild == "absent" {
		disk = "and there is no ./bin/ateam"
	}
	return hb, []string{fmt.Sprintf("hook binary %s is %s, %s; %s", path, what, disk, staleBinaryAdvice(root, path))}
}

// claudeHookArgv0 returns argv[0] of the first ateam hook command in the Claude hook file doctor accepted,
// else the bare "ateam" every generated config uses.
func claudeHookArgv0(root string) string {
	_, sources := inspectHookConfigs(root)
	for _, c := range hookClients {
		if c.agent != "claude" {
			continue
		}
		label := sources["claude"]
		if label == "" {
			label = c.project
		}
		path := filepath.Join(root, filepath.FromSlash(label))
		if rest, ok := strings.CutPrefix(label, "~/"); ok {
			home, err := os.UserHomeDir()
			if err != nil {
				break
			}
			path = filepath.Join(home, filepath.FromSlash(rest))
		}
		byNative, _ := readJSONObject(path)[c.root].(map[string]any)
		for _, ev := range c.events {
			for _, cmd := range hookCommands(byNative[ev.native], c.nested) {
				if tokens := hookWords(cmd, root); isAteamHook(tokens) {
					return tokens[0]
				}
			}
		}
	}
	return "ateam"
}

// DiskBuildStatus reports the ./bin/ateam build label for doctor, or "absent" / "unreadable",
// with a warning when a binary exists but its build cannot be read (#121).
func DiskBuildStatus(ctx context.Context, root string) (string, []string) {
	_, label := state.ReadDiskBinaryBuild(ctx, root)
	if label == "unreadable" {
		return label, []string{"./bin/ateam --version names no build or failed; the disk build is unknown, run task build"}
	}
	return label, nil
}

// IsAteamCheckout reports whether root's go.mod declares the ateam module (#150). The scan lives in
// state so MCP pickup can use it too (#535).
func IsAteamCheckout(root string) bool {
	return state.IsAteamCheckout(root)
}

// BuildProvenanceNotApplicable is the doctor build_provenance value outside the ateam checkout.
const BuildProvenanceNotApplicable = "not applicable (binary is not built from this checkout)"

// BuildProvenanceStatus returns the doctor build_provenance field and the build warnings (advice names binPath), reading
// go.mod once. Outside the ateam checkout the binary was never built from root, so there are no warnings (#150).
func BuildProvenanceStatus(ctx context.Context, root, buildRev, headSHA, binPath string) (string, []string) {
	if !IsAteamCheckout(root) {
		return BuildProvenanceNotApplicable, nil
	}
	return "checked", checkBuildProvenance(ctx, root, buildRev, headSHA, binPath)
}

// checkBuildProvenance checks whether the running binary's commit is an ancestor of checkout HEAD. A module
// install's tag is resolved to its commit first (#251); only doctor pays that subprocess, never the hook.
func checkBuildProvenance(ctx context.Context, root, buildRev, headSHA, binPath string) []string {
	buildRev = strings.TrimSpace(buildRev)
	headSHA = strings.TrimSpace(headSHA)
	if buildRev == "" || buildRev == "dev" || buildRev == "unknown" {
		return []string{FormatStaleBinaryWarning(root, buildRev, headSHA, binPath)}
	}
	if headSHA == "" || headSHA == "uncommitted" {
		return nil
	}
	tag := ""
	if state.IsModuleTag(buildRev) {
		tag = buildRev
		buildRev = resolveTagCommit(ctx, root, tag)
		if buildRev == "" {
			return []string{FormatStaleBinaryWarning(root, tag, headSHA, binPath)}
		}
	}
	shortBuild := buildRev
	if len(shortBuild) > 7 {
		shortBuild = shortBuild[:7]
	}
	if state.SameCommitSHA(shortBuild, headSHA) {
		return nil
	}
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "merge-base", "--is-ancestor", buildRev, "HEAD")
	cmd.Dir = root
	if err := cmd.Run(); err != nil {
		return []string{fmt.Sprintf("binary build commit %s is not an ancestor of checkout HEAD %s; rebuild ./bin/ateam from this checkout", shortBuild, headSHA)}
	}
	if tag != "" {
		return []string{fmt.Sprintf("binary %s (module install, %s) is behind HEAD %s; %s", tag, shortBuild, headSHA, staleBinaryAdvice(root, binPath))}
	}
	return []string{FormatStaleBinaryWarning(root, shortBuild, headSHA, binPath)}
}

// resolveTagCommit returns the commit a tag names in root, or "" when the tag is not there.
func resolveTagCommit(ctx context.Context, root, tag string) string {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "git", "rev-parse", "--verify", "--quiet", "refs/tags/"+tag+"^{commit}")
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

// CheckUnarchivedOpenSpecChanges returns a doctor warning for any OpenSpec change under openspec/changes/ whose tasks are all complete.
func CheckUnarchivedOpenSpecChanges(root string) []string {
	changes, err := state.ScanOpenSpecQueue(root)
	if err != nil {
		return nil
	}
	var warnings []string
	for _, ch := range changes {
		if ch.IsCompletedUnarchived() {
			warnings = append(warnings, fmt.Sprintf("openspec/changes/%s is completed (%d/%d tasks) and not archived; move to openspec/changes/archive/<date>-%s", ch.Name, ch.CompletedTasks, ch.TotalTasks, ch.Name))
		}
	}
	return warnings
}

// ParseRunningServeProcesses extracts PIDs of active `ateam serve` processes from `ps -eo pid=,args=` output.
func ParseRunningServeProcesses(psOutput string, selfPID int) []int {
	var pids []int
	seen := make(map[int]bool)
	for _, rawLine := range strings.Split(strings.ReplaceAll(psOutput, "\r\n", "\n"), "\n") {
		line := strings.TrimSpace(rawLine)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 3 {
			continue
		}
		pid, err := strconv.Atoi(fields[0])
		if err != nil || pid <= 0 || pid == selfPID || seen[pid] {
			continue
		}
		base := filepath.Base(fields[1])
		if (base == "ateam" || base == "ateam.exe") && fields[2] == "serve" {
			seen[pid] = true
			pids = append(pids, pid)
		}
	}
	return pids
}

// CheckDuplicateServeProcesses returns a doctor warning when multiple `ateam serve` processes are running concurrently.
func CheckDuplicateServeProcesses(pids []int) []string {
	if len(pids) <= 1 {
		return nil
	}
	parts := make([]string, len(pids))
	for i, p := range pids {
		parts[i] = strconv.Itoa(p)
	}
	return []string{fmt.Sprintf("multiple ateam serve processes detected (%d running: PIDs %s); stop extra servers to prevent .ateam/state.json cache races", len(pids), strings.Join(parts, ", "))}
}

// InspectRunningServeProcesses queries OS processes and warns if duplicate `ateam serve` instances are running.
func InspectRunningServeProcesses(ctx context.Context) ([]int, []string) {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	out, err := exec.CommandContext(cctx, "ps", "-eo", "pid=,args=").Output()
	if err != nil {
		return nil, nil
	}
	pids := ParseRunningServeProcesses(string(out), os.Getpid())
	return pids, CheckDuplicateServeProcesses(pids)
}

func parsePSStartTime(tokens []string) (time.Time, string, bool) {
	if len(tokens) != 5 {
		return time.Time{}, "", false
	}
	raw := strings.Join(tokens, " ")
	t, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", raw, time.Local)
	if err != nil {
		return time.Time{}, "", false
	}
	return t, raw, true
}

func canTrustRecordedMCPBuild(rec state.MCPProcess, lstartRaw string, psStart time.Time, hasPSStart bool) bool {
	if strings.TrimSpace(rec.BuildCommit) == "" {
		return false
	}
	if strings.TrimSpace(rec.StartToken) != "" && lstartRaw != "" && strings.TrimSpace(rec.StartToken) != lstartRaw {
		return false
	}
	if rec.StartedAt != nil && hasPSStart {
		diff := psStart.Sub(rec.StartedAt.In(time.Local))
		if diff < 0 {
			diff = -diff
		}
		if diff > 5*time.Second {
			return false
		}
	}
	return true
}

func parsePSProcessLine(rawLine string) (pid, ppid int, psStart time.Time, lstartRaw string, hasPSStart bool, cmdFields []string, ok bool) {
	line := strings.TrimSpace(rawLine)
	if line == "" {
		return 0, 0, time.Time{}, "", false, nil, false
	}
	fields := strings.Fields(line)
	if len(fields) < 3 {
		return 0, 0, time.Time{}, "", false, nil, false
	}
	var err error
	pid, err = strconv.Atoi(fields[0])
	if err != nil || pid <= 0 {
		return 0, 0, time.Time{}, "", false, nil, false
	}
	cmdFields = fields[1:]
	if len(fields) >= 8 {
		if t, raw, startOK := parsePSStartTime(fields[1:6]); startOK {
			return pid, 0, t, raw, true, fields[6:], true
		}
	}
	if p, err := strconv.Atoi(fields[1]); err == nil && p >= 0 {
		ppid = p
		cmdFields = fields[2:]
		if len(fields) >= 9 {
			if t, raw, startOK := parsePSStartTime(fields[2:7]); startOK {
				return pid, ppid, t, raw, true, fields[7:], true
			}
		}
	}
	if len(cmdFields) == 0 {
		return 0, 0, time.Time{}, "", false, nil, false
	}
	return pid, ppid, time.Time{}, "", false, cmdFields, true
}

// ParseRunningMCPProcesses extracts active `ateam mcp` processes from `ps -eo pid=,ppid=,lstart=,args=` (or `pid=,lstart=,args=` / `pid=,args=`) output and joins recorded process metadata onto confirmed MCP processes.
func ParseRunningMCPProcesses(psOutput string, selfPID int, recorded []state.MCPProcess, fallbackBuild string) []state.MCPProcess {
	byPID := make(map[int]state.MCPProcess, len(recorded))
	for _, r := range recorded {
		if r.PID <= 0 || r.PID == selfPID {
			continue
		}
		byPID[r.PID] = r
	}
	fallbackBuild = strings.TrimSpace(fallbackBuild)
	if fallbackBuild == "" {
		fallbackBuild = "unknown"
	}
	var out []state.MCPProcess
	seen := make(map[int]bool)
	for _, rawLine := range strings.Split(strings.ReplaceAll(psOutput, "\r\n", "\n"), "\n") {
		pid, ppid, psStart, lstartRaw, hasPSStart, cmdFields, ok := parsePSProcessLine(rawLine)
		if !ok || pid == selfPID || seen[pid] || len(cmdFields) < 2 {
			continue
		}
		base := filepath.Base(cmdFields[0])
		if (base == "ateam" || base == "ateam.exe") && cmdFields[1] == "mcp" {
			seen[pid] = true
			if rec, ok := byPID[pid]; ok && canTrustRecordedMCPBuild(rec, lstartRaw, psStart, hasPSStart) {
				rec.PPID = ppid
				out = append(out, rec)
			} else {
				proc := state.MCPProcess{
					PID:         pid,
					PPID:        ppid,
					BuildCommit: fallbackBuild,
				}
				if hasPSStart {
					utc := psStart.UTC()
					proc.StartedAt = &utc
				}
				out = append(out, proc)
			}
		}
	}
	return out
}

func isShellWrapperComm(comm string) bool {
	switch strings.TrimPrefix(strings.ToLower(strings.TrimSpace(comm)), "-") {
	case "sh", "bash", "zsh", "dash", "fish", "ksh", "csh", "tcsh":
		return true
	default:
		return false
	}
}

// FilterClientMCPProcesses returns running `ateam mcp` processes that belong to clientPID's process tree (including when clientPID is a shell wrapper around the hook).
func FilterClientMCPProcesses(psOutput string, selfPID, clientPID int, recorded []state.MCPProcess, fallbackBuild string) []state.MCPProcess {
	if clientPID <= 1 {
		return nil
	}
	parentOf := make(map[int]int)
	commOf := make(map[int]string)
	for _, rawLine := range strings.Split(strings.ReplaceAll(psOutput, "\r\n", "\n"), "\n") {
		pid, ppid, _, _, _, cmdFields, ok := parsePSProcessLine(rawLine)
		if !ok {
			continue
		}
		parentOf[pid] = ppid
		commOf[pid] = filepath.Base(cmdFields[0])
	}
	allMCP := ParseRunningMCPProcesses(psOutput, selfPID, recorded, fallbackBuild)
	if len(allMCP) == 0 {
		return nil
	}
	descendantsOf := func(rootPID int) []state.MCPProcess {
		if rootPID <= 1 {
			return nil
		}
		var matched []state.MCPProcess
		maxHops := len(parentOf) + 2
		for _, p := range allMCP {
			cur := p.PID
			for hops := 0; cur > 1 && hops < maxHops; hops++ {
				if cur == rootPID {
					matched = append(matched, p)
					break
				}
				next := parentOf[cur]
				if next == 0 && cur == p.PID {
					next = p.PPID
				}
				cur = next
			}
		}
		return matched
	}
	if matched := descendantsOf(clientPID); len(matched) > 0 {
		return matched
	}
	if clientPID == selfPID || isShellWrapperComm(commOf[clientPID]) {
		if parentPID := parentOf[clientPID]; parentPID > 1 {
			return descendantsOf(parentPID)
		}
	}
	return nil
}

// mcpRepoOther is the MCPProcess.Repo value of a process that serves another repository (#151).
const mcpRepoOther = "other"

// mcpProcessCwd reads a process's working directory; tests replace it.
var mcpProcessCwd = readProcessCwd

// listProcesses and loadLiveMCPProcesses feed the MCP inspectors; tests replace them.
var (
	listProcesses        = psProcessList
	loadLiveMCPProcesses = state.LoadLiveMCPProcesses
)

// psProcessList returns `ps -eo pid=,ppid=,lstart=,args=` output.
func psProcessList(ctx context.Context) ([]byte, error) {
	cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
	defer cancel()
	cmd := exec.CommandContext(cctx, "ps", "-eo", "pid=,ppid=,lstart=,args=")
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	return cmd.Output()
}

// readProcessCwd returns pid's working directory, or false when it cannot be read. macOS has no
// /proc, so it spawns lsof (about 20ms); callers run it only for unregistered MCP processes.
func readProcessCwd(ctx context.Context, pid int) (string, bool) {
	switch runtime.GOOS {
	case "linux":
		dir, err := os.Readlink("/proc/" + strconv.Itoa(pid) + "/cwd")
		// A removed working directory reads as "<path> (deleted)"; treat it as unreadable.
		return dir, err == nil && dir != "" && !strings.HasSuffix(dir, " (deleted)")
	case "darwin":
		cctx, cancel := context.WithTimeout(ctx, 500*time.Millisecond)
		defer cancel()
		out, err := exec.CommandContext(cctx, "lsof", "-a", "-p", strconv.Itoa(pid), "-d", "cwd", "-Fn").Output()
		if err != nil {
			return "", false
		}
		for _, line := range strings.Split(string(out), "\n") {
			if dir, ok := strings.CutPrefix(line, "n"); ok && dir != "" {
				return dir, true
			}
		}
	}
	return "", false
}

// attributeMCPProcesses marks procs that serve another repository with Repo "other": a process is
// this root's when this root's registry lists it or its working directory is in this repository.
// A process whose working directory cannot be read stays this root's, so it still warns (#151).
func attributeMCPProcesses(ctx context.Context, root string, procs, recorded []state.MCPProcess) {
	ours := make(map[int]bool, len(recorded))
	for _, r := range recorded {
		ours[r.PID] = true
	}
	for i := range procs {
		if ours[procs[i].PID] {
			continue
		}
		if cwd, ok := mcpProcessCwd(ctx, procs[i].PID); ok && !state.InRepository(root, cwd) {
			procs[i].Repo = mcpRepoOther
		}
	}
}

// CheckClientMCPProcesses formats one-line session hook warnings for any client-tree `ateam mcp` process whose build is unknown or older than headSHA.
func CheckClientMCPProcesses(procs []state.MCPProcess, headSHA string) []string {
	headSHA = strings.TrimSuffix(strings.TrimSpace(headSHA), "-dirty")
	if headSHA == "" || headSHA == "unknown" || headSHA == "dev" || headSHA == "uncommitted" {
		return nil
	}
	var warnings []string
	for _, p := range procs {
		if p.Repo == mcpRepoOther {
			continue
		}
		procRev := strings.TrimSuffix(strings.TrimSpace(p.BuildCommit), "-dirty")
		fullRev := strings.TrimSuffix(strings.TrimSpace(p.FullCommit), "-dirty")
		sameCommit := state.SameCommitSHA(procRev, headSHA) || (fullRev != "" && state.SameCommitSHA(fullRev, headSHA))
		if procRev == "" || procRev == "unknown" || procRev == "dev" || !sameCommit {
			label := strings.TrimSpace(p.BuildCommit)
			if label == "" {
				label = "unknown"
			}
			warnings = append(warnings, fmt.Sprintf("MCP server PID %d (build %s) is older than HEAD; restart the client", p.PID, label))
		}
	}
	return warnings
}

// InspectClientMCPProcesses enumerates `ateam mcp` processes under clientPID's process tree and returns one-line warnings for any whose build commit is unknown or older than headSHA.
func InspectClientMCPProcesses(ctx context.Context, root, headSHA string, clientPID int) ([]state.MCPProcess, []string) {
	recorded := loadLiveMCPProcesses(root)
	out, err := listProcesses(ctx)
	if err != nil {
		return nil, nil
	}
	procs := FilterClientMCPProcesses(string(out), os.Getpid(), clientPID, recorded, "unknown")
	attributeMCPProcesses(ctx, root, procs, recorded)
	return procs, CheckClientMCPProcesses(procs, headSHA)
}

// CheckRunningMCPProcesses returns doctor warnings for any running `ateam mcp` process whose build commit differs from expectedCommit.
func CheckRunningMCPProcesses(procs []state.MCPProcess, expectedCommit string) []string {
	expectedCommit = strings.TrimSuffix(strings.TrimSpace(expectedCommit), "-dirty")
	if expectedCommit == "" || expectedCommit == "unknown" || expectedCommit == "dev" || expectedCommit == "uncommitted" {
		return nil
	}
	var warnings []string
	for _, p := range procs {
		if p.Repo == mcpRepoOther {
			continue
		}
		procRev := strings.TrimSuffix(strings.TrimSpace(p.BuildCommit), "-dirty")
		if procRev == "" || procRev == "unknown" || procRev == "dev" || !state.SameCommitSHA(procRev, expectedCommit) {
			label := strings.TrimSpace(p.BuildCommit)
			if label == "" {
				label = "unknown"
			}
			warnings = append(warnings, fmt.Sprintf("running ateam mcp process (PID %d, build %s) is older than %s; restart the MCP client", p.PID, label, expectedCommit))
		}
	}
	return warnings
}

// InspectRunningMCPProcesses queries recorded and OS `ateam mcp` processes and warns if any are behind checkout HEAD or on-disk binary.
func InspectRunningMCPProcesses(ctx context.Context, root, headSHA string) ([]state.MCPProcess, []string) {
	recorded := loadLiveMCPProcesses(root)
	diskRev, _ := state.ReadDiskBinaryBuild(ctx, root)
	out, err := listProcesses(ctx)
	if err != nil {
		return nil, []string{fmt.Sprintf("unable to inspect running ateam mcp processes via ps: %v", err)}
	}
	procs := ParseRunningMCPProcesses(string(out), os.Getpid(), recorded, "unknown")
	attributeMCPProcesses(ctx, root, procs, recorded)
	// Only the ateam checkout's HEAD says anything about an MCP server's build (#151); elsewhere
	// the comparison falls back to the on-disk binary as it does without a HEAD (#116, #121).
	expected := strings.TrimSpace(headSHA)
	if !IsAteamCheckout(root) || expected == "" || expected == "uncommitted" {
		expected = diskRev
	}
	return procs, CheckRunningMCPProcesses(procs, expected)
}
