package review

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRunSpecAliases: agy and antigravity, in any case, parse to the same run
// as gemini, so they rank and count as gemini; a name that only starts with an
// alias is still refused (#703). A wrong mapping (dropped, or to another
// provider) changes the parsed Provider the literals below name. Examples
// suffice: the alias set is two literals, and the rows cover each in two
// cases plus the near misses.
//
// spec: model-review / Antigravity names read as gemini
func TestRunSpecAliases(t *testing.T) {
	want := Run{Provider: "gemini", Model: "gemini-4-carbon", Effort: "high"}
	for _, s := range []string{"agy:gemini-4-carbon:high", "AGY:gemini-4-carbon:high", "antigravity:gemini-4-carbon:high", "Antigravity:gemini-4-carbon:high"} {
		if r, err := ParseRunSpec(s); err != nil || r != want {
			t.Errorf("ParseRunSpec(%q) = %+v, %v; want %+v", s, r, err, want)
		}
	}
	for _, bad := range []string{"agyx:gemini-4-carbon:high", "xagy:gemini-4-carbon:high", "anti:gemini-4-carbon:high", "agy:gemini-4-carbon"} {
		if _, err := ParseRunSpec(bad); err == nil {
			t.Errorf("ParseRunSpec(%q) accepted", bad)
		}
	}

	p := adrPolicy()
	dev := []Run{run(t, "claude:opus:high")}
	// gemini-4-argon is workhorse: the alias must fail exactly as gemini does.
	for _, tc := range []struct{ reviewer, finding string }{
		{"agy:gemini-4-carbon:high", ""},
		{"antigravity:gemini-4-argon:high", "reviewer gemini (gemini-4-argon, high) is workhorse tier, weaker than implementer claude (opus, high) at frontier tier"},
	} {
		findings, _ := p.Compare(dev, run(t, tc.reviewer))
		if got := strings.Join(findings, "\n"); got != tc.finding {
			t.Errorf("Compare(%s) = %q, want %q", tc.reviewer, got, tc.finding)
		}
	}

	p.CrossProvider = true
	for _, c := range p.EligibleReviewers([]Run{run(t, "agy:gemini-4-carbon:high")}) {
		if c.Agent == "gemini" {
			t.Errorf("EligibleReviewers for an agy implementer under cross_provider lists %+v, a gemini run", c)
		}
	}
}

// TestGateLineAliases: a description line or review record naming agy or
// antigravity reaches exactly the result the same text naming gemini does
// (#703). The oracle is the gemini run of each row, plus the literal outcome
// each row names, so a mapping dropped at any one capture site (the line-start
// group, a later group, the agent list, the record's reviewed-by:) diverges.
//
// spec: model-review / Antigravity names read as gemini
func TestGateLineAliases(t *testing.T) {
	policy := filepath.Join(t.TempDir(), "review-policy.json")
	if err := os.WriteFile(policy, []byte(`{"version":1,
"model_tiers":{"frontier":["claude:opus","codex:gpt-6-astra","gemini:gemini-4-carbon"],"workhorse":["gemini:gemini-4-argon"]},
"effort_bands":{"claude":{"high":["high"]},"codex":{"high":["high"]},"gemini":{"high":["high"]}},
"cross_provider":true}`), 0o600); err != nil {
		t.Fatal(err)
	}
	lines := func(body string) (int, string) {
		var out bytes.Buffer
		g := &gateRun{out: &out, opts: GateOptions{PolicyPath: policy}}
		if _, err := g.reviewLines(gatePull{Body: body}); err != nil {
			t.Fatalf("reviewLines(%q): %v", body, err)
		}
		return g.findings, out.String()
	}
	for _, tc := range []struct {
		name, body, says string
		findings         int
	}{
		{"reviewer passes", "implemented-by: claude (opus, high)\nreviewed-by: NAME (gemini-4-carbon, high)\n", "strength: pass", 0},
		{"reviewer weaker", "implemented-by: claude (opus, high)\nreviewed-by: NAME (gemini-4-argon, high)\n", "reviewer gemini (gemini-4-argon, high) is workhorse tier, weaker than implementer claude (opus, high)", 1},
		{"same agent as the implementer", "implemented-by: NAME (gemini-4-carbon, high)\nreviewed-by: codex (gpt-6-astra, high)\n", "strength: pass", 0},
		{"reviewer is the implementing agent", "implemented-by: NAME (gemini-4-carbon, high)\nreviewed-by: gemini (gemini-4-carbon, high)\n", "the reviewed-by: line names gemini, which the implemented-by: line names", 1},
		{"later group is a gemini run", "implemented-by: claude (opus, high), NAME (gemini-4-carbon, high)\nreviewed-by: codex (gpt-6-astra, high)\n", "strength: pass", 0},
		{"later group blocks a gemini reviewer", "implemented-by: claude (opus, high), NAME (gemini-4-carbon, high)\nreviewed-by: gemini (gemini-4-carbon, high)\n", "another agent (codex) reviews", 1},
	} {
		wantN, wantOut := lines(strings.ReplaceAll(tc.body, "NAME", "gemini"))
		if wantN != tc.findings || !strings.Contains(wantOut, tc.says) {
			t.Fatalf("%s: gemini gave %d findings, want %d naming %q:\n%s", tc.name, wantN, tc.findings, tc.says, wantOut)
		}
		for _, alias := range []string{"agy", "Antigravity", "`agy`"} {
			n, out := lines(strings.ReplaceAll(tc.body, "NAME", alias))
			if n != wantN || out != wantOut {
				t.Errorf("%s with %s: %d findings\n%s\nwant as gemini: %d findings\n%s", tc.name, alias, n, out, wantN, wantOut)
			}
		}
	}
	if n, out := lines("implemented-by: claude (opus, high)\nreviewed-by: agyx (carbon, high)\n"); n != 1 || !strings.Contains(out, "must name exactly one of claude, codex, and gemini") {
		t.Errorf("agyx reviewer: %d findings\n%s\nwant it refused", n, out)
	}

	for _, alias := range []string{"agy", "antigravity"} {
		body := "reviewed-by: " + alias + " (gemini-4-carbon, high)\n\nReviewed at abc1234\n\nVerdict: APPROVE\n"
		rec, ok := ParseRecordComment(body)
		if !ok || rec.Agent != "gemini" || rec.Model != "gemini-4-carbon" || rec.Effort != "high" {
			t.Errorf("ParseRecordComment(%s record) = %+v, %v; want a gemini (gemini-4-carbon, high) record", alias, rec, ok)
		}
		if !gateIsRecord(body, "gemini") || gateIsRecord(body, "codex") {
			t.Errorf("gateIsRecord(%s record): want a record by gemini only", alias)
		}
	}
}
