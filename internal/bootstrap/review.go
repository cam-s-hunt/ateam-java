package bootstrap

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/c360studio/ateam/internal/review"
)

const reviewPolicyPath = ".agents/review-policy.json"

// reviewerRecordPRComment is the contract's record section under the default review_record.
const reviewerRecordPRComment = `## Record

Post the record as one pull request comment. ` + "`ateam review gate`" + ` accepts a comment whose ` + "`reviewed-by:`" + ` lines name only you, or, with no such line and no ` + "`.agents/review-policy.json`" + `, whose ` + "`### Independent Cross-Agent Review`" + ` heading names no agent but you. Once the policy exists, your ` + "`reviewed-by:`" + ` line names the same model and effort as the description's ` + "`reviewed-by:`" + ` line, or the check fails. The comment must designate exactly one commit of the pull request, written ` + "`Reviewed at <sha>`" + ` (7 to 40 hex characters); any other commit it designates the same way (such as a ` + "`Head: <sha>`" + ` line) makes it no record. The latest record must carry exactly one ` + "`Verdict: APPROVE`" + ` line; ` + "`Verdict: REQUEST CHANGES`" + `, no ` + "`Verdict:`" + ` line, or more than one fails the check until a later approving record. The label is case-sensitive, so a tool's lowercase ` + "`verdict:`" + ` line is not one. Lines inside ` + "```" + ` or ~~~ code fences, and lines starting with ` + "`>`" + `, are ignored, so a quoted template, dissent or old record never counts; quote another reviewer's record only that way. A comment after your record that names you on a ` + "`reviewed-by:`" + ` line and has a ` + "`Verdict:`" + ` line, quoted or not, but is not a record fails the check until a record follows it. Copy:

` + "```" + `text
reviewed-by: <agent> (<model>, <effort>)
Reviewed at <commit-sha>
Verdict: APPROVE | REQUEST CHANGES
<findings, checks run, unavailable evidence, limitations>
` + "```" + `

On GitHub, a later commit that is neither a merge of ` + "`main`" + ` touching none of the pull request's code files nor docs-only needs a new record naming the new commit. On Gitea, every later commit needs one, since the gate cannot yet prove a Gitea commit's file list complete.

The record alone does not clear the gate. After ` + "`Verdict: APPROVE`" + `, the pull request description also needs your ` + "`reviewed-by: <agent> (<model>, <effort>)`" + ` line. After either verdict, refresh ` + "`Merge check`" + ` and confirm its result at the commit you reviewed: a comment starts no run, so a rejection after an earlier approval at the same head needs a rerun of the whole check, observed failing. If you cannot edit the description or rerun the check, report that instead of claiming it changed. The ` + "`review-pr`" + ` skill § 5 gives the commands.
`

// ConfigureReview installs a validated policy and its role instructions without
// replacing existing files. All conflicts are checked before the first write.
func ConfigureReview(root string, policyData []byte) ([]string, error) {
	parsed, err := review.ParsePolicy(policyData)
	if err != nil {
		return nil, err
	}
	// A tiers-only policy (ADR 0002) configures no routes, so it installs no route cards.
	var policy *review.Policy
	if parsed.HasRoutes() {
		if err := supportedReviewProviders(parsed); err != nil {
			return nil, err
		}
		policy = &parsed
	}
	if conflicts := unexpectedReviewFiles(root, policy); len(conflicts) != 0 {
		return nil, fmt.Errorf("%s", strings.Join(conflicts, "; "))
	}
	files := reviewFiles(policy, parsed.ReviewRecord)
	files[reviewPolicyPath] = string(policyData)
	paths := make([]string, 0, len(files))
	for rel := range files {
		paths = append(paths, rel)
	}
	sort.Strings(paths)
	var missing []string
	for _, rel := range paths {
		if err := rejectReviewSymlinks(root, rel); err != nil {
			return nil, err
		}
		data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if os.IsNotExist(err) {
			missing = append(missing, rel)
			continue
		}
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", rel, err)
		}
		if !matchingReviewFile(rel, data, files[rel]) {
			return nil, fmt.Errorf("%s: existing custom content conflicts; review and reconcile it explicitly", rel)
		}
	}
	var written []string
	for _, rel := range missing {
		abs := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(abs), 0o755); err != nil {
			return written, fmt.Errorf("mkdir %s: %w", rel, err)
		}
		file, err := os.OpenFile(abs, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
		if err != nil {
			return written, fmt.Errorf("create %s: %w", rel, err)
		}
		written = append(written, rel)
		_, writeErr := file.WriteString(files[rel])
		closeErr := file.Close()
		if writeErr != nil {
			return written, fmt.Errorf("write %s: %w", rel, writeErr)
		}
		if closeErr != nil {
			return written, fmt.Errorf("close %s: %w", rel, closeErr)
		}
	}
	return written, nil
}

func rejectReviewSymlinks(root, rel string) error {
	path := root
	for _, part := range strings.Split(rel, "/") {
		path = filepath.Join(path, part)
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			return nil
		}
		if err != nil {
			return fmt.Errorf("inspect %s: %w", rel, err)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%s: symbolic links are not supported for generated review files", rel)
		}
	}
	return nil
}

// reviewFiles lists the generated role instructions for a policy (nil when it
// configures no routes) and its review_record value.
func reviewFiles(policy *review.Policy, record string) map[string]string {
	files := map[string]string{
		".agents/contracts/architect.md":   architectContract,
		".agents/contracts/coordinator.md": coordinatorContract,
		".agents/contracts/developer.md":   developerContract,
		".agents/contracts/judge.md":       judgeContract,
		".agents/contracts/reviewer.md":    reviewerContractFor(record),
	}
	if policy == nil {
		return files
	}
	for _, item := range []struct {
		role  string
		route review.Route
	}{{"developer", policy.Routes.Developer}, {"reviewer", policy.Routes.Reviewer}} {
		model, _ := policy.Model(item.route.Model)
		rel := ".agents/routes/" + item.role + ".md"
		files[rel] = fmt.Sprintf("# Configured %s route\n\nProvider: %s\nModel: %s\nReasoning effort: %s\n\nRead .agents/contracts/%s.md fully. Explicitly select this model and effort in the native client before starting a separate %s run. Stop if the runtime cannot honor this route. This card does not launch a model or prove runtime identity.\n", item.role, strconv.Quote(model.Provider), strconv.Quote(item.route.Model), strconv.Quote(item.route.Effort), item.role, item.role)
		switch model.Provider {
		case "claude":
			files[".claude/skills/ateam-"+item.role+"/SKILL.md"] = "---\nname: ateam-" + item.role + "\ndescription: Use the configured " + item.role + " route.\n---\n\nRead [" + rel + "](../../../" + rel + ") fully and follow its canonical contract. This instruction does not select the runtime model.\n"
		case "gemini":
			files[".gemini/commands/ateam-"+item.role+".toml"] = "description = \"Use the configured " + item.role + " route.\"\nprompt = \"Read " + rel + " fully and follow its canonical contract. This instruction does not select the runtime model.\"\n"
		}
	}
	return files
}

func checkReviewSetup(root string) []string {
	if err := rejectReviewSymlinks(root, reviewPolicyPath); err != nil {
		return []string{err.Error()}
	}
	data, err := os.ReadFile(filepath.Join(root, reviewPolicyPath))
	if err != nil && !os.IsNotExist(err) {
		return []string{fmt.Sprintf("%s: %v", reviewPolicyPath, err)}
	}
	var policy *review.Policy
	record := ""
	if err == nil {
		parsed, err := review.ParsePolicy(data)
		if err != nil {
			return []string{fmt.Sprintf("%s: %v", reviewPolicyPath, err)}
		}
		record = parsed.ReviewRecord
		if parsed.HasRoutes() {
			if err := supportedReviewProviders(parsed); err != nil {
				return []string{fmt.Sprintf("%s: %v", reviewPolicyPath, err)}
			}
			policy = &parsed
		}
	}
	out := unexpectedReviewFiles(root, policy)
	for rel, expected := range reviewFiles(policy, record) {
		if err := rejectReviewSymlinks(root, rel); err != nil {
			out = append(out, err.Error())
			continue
		}
		actual, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil || !matchingReviewFile(rel, actual, expected) {
			out = append(out, rel+": missing or drifted review instructions")
		}
	}
	sort.Strings(out)
	return out
}

// Inspect every reserved role path, including pointers for providers that are
// no longer selected and orphan cards left after policy removal. Never delete
// these files: an owner must reconcile stale or custom instructions explicitly.
func unexpectedReviewFiles(root string, policy *review.Policy) []string {
	expected := reviewFiles(policy, "")
	var out []string
	for _, role := range []string{"developer", "reviewer"} {
		for _, rel := range []string{
			".agents/routes/" + role + ".md",
			".claude/skills/ateam-" + role + "/SKILL.md",
			".gemini/commands/ateam-" + role + ".toml",
		} {
			if _, selected := expected[rel]; selected {
				continue
			}
			_, err := os.Lstat(filepath.Join(root, filepath.FromSlash(rel)))
			if err == nil {
				out = append(out, rel+": unexpected review instructions for the current policy; reconcile explicitly")
			} else if !os.IsNotExist(err) {
				out = append(out, fmt.Sprintf("inspect %s: %v", rel, err))
			}
		}
	}
	return out
}

// Project-specific additions may extend contracts while retaining the canonical obligations.
func matchingReviewFile(rel string, actual []byte, expected string) bool {
	if strings.HasPrefix(rel, ".agents/contracts/") {
		for _, paragraph := range strings.Split(strings.TrimSpace(expected), "\n\n") {
			if !bytes.Contains(actual, []byte(paragraph)) {
				return false
			}
		}
		return true
	}
	return bytes.Equal(actual, []byte(expected))
}

func supportedReviewProviders(policy review.Policy) error {
	for _, route := range []review.Route{policy.Routes.Developer, policy.Routes.Reviewer} {
		model, _ := policy.Model(route.Model)
		switch model.Provider {
		case "claude", "codex", "gemini":
		default:
			return fmt.Errorf("unsupported review route provider %q (use claude, codex or gemini)", model.Provider)
		}
	}
	return nil
}
