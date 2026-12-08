// Package testspec checks source test citations against repository specifications.
package testspec

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"fmt"
	"go/ast"
	"go/doc"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

var errMalformedCitation = errors.New("malformed spec citation")

// Diagnostic identifies an invalid test citation.
type Diagnostic struct {
	File    string
	Line    int
	Message string
}
type comment struct {
	Line int    `json:"line"`
	Text string `json:"text"`
}
type declaration struct {
	File     string    `json:"file"`
	Line     int       `json:"line"`
	End      int       `json:"end"`             // last line of the declaration, for --base scoping
	Start    int       `json:"start,omitempty"` // first line of leading syntax such as Rust attributes, for --base scoping
	Name     string    `json:"name"`
	Comments []comment `json:"comments"`
	Error    string    `json:"error"`
	Wrapper  bool      `json:"wrapper"` // an unsupported test wrapper import, diff-scoped by file under --base (#351)
}

const aipDirective = "aip:verifies"

// BuildOutput reports whether dir is a build tool's output directory, so neither the attribution check nor the
// shortcut scan walks generated copies of sources. Cargo writes CACHEDIR.TAG in its target and the default one sits
// beside Cargo.toml; Maven's target sits beside pom.xml; Gradle's build sits beside a Gradle build or settings script,
// and .gradle is always its cache. Any other target or build (a Go package, say) is walked, so its tests still need
// citations.
func BuildOutput(dir string) bool {
	var markers []string
	switch filepath.Base(dir) {
	case ".gradle":
		return true
	case "target":
		markers = []string{filepath.Join(dir, "CACHEDIR.TAG"), "Cargo.toml", "pom.xml"}
	case "build":
		markers = []string{"build.gradle", "build.gradle.kts", "settings.gradle", "settings.gradle.kts"}
	}
	for _, marker := range markers {
		if !filepath.IsAbs(marker) {
			marker = filepath.Join(filepath.Dir(dir), marker)
		}
		if _, err := os.Lstat(marker); err == nil {
			return true
		}
	}
	return false
}

// Submodules returns the slash-separated paths that root's .gitmodules sets as submodule.<name>.path and that hold a
// .git entry, that is, checked-out submodules. Those checkouts are code the repository does not own (an OpenSensorHub node vendors osh-core this way), so their tests and
// shortcuts are not the repository's. A missing or unreadable file means no submodules. The file is read with git's
// config syntax (gitmodulePaths) rather than by running git, so the debt scan in the hook stays within its budget.
func Submodules(root string) map[string]bool {
	paths := map[string]bool{}
	data, err := os.ReadFile(filepath.Join(root, ".gitmodules"))
	if err != nil {
		return paths
	}
	for _, value := range gitmodulePaths(string(data)) {
		rel := filepath.Clean(filepath.FromSlash(value))
		if value == "" || rel == "." || !filepath.IsLocal(rel) {
			continue // the root itself, or an absolute or root-escaping entry, is no submodule of this repository
		}
		// .gitmodules is text any commit can edit, so a listed folder counts only when it holds the .git entry git
		// writes into each submodule checkout; git cannot commit one, so a pull request cannot fake it (#11).
		if _, err := os.Lstat(filepath.Join(root, rel, ".git")); err != nil {
			continue
		}
		paths[filepath.ToSlash(rel)] = true
	}
	return paths
}

//go:embed vitest.mjs
var vitestScanner string

// Check checks supported test sources under root. Build tags do not exclude Go tests.
// A nonempty base limits missing and malformed citation diagnostics to tests changed since the
// merge base of base and HEAD (see changedLines), and unsupported test wrappers to changed files;
// unresolved target and source diagnostics still apply.
func Check(ctx context.Context, root, base string) ([]Diagnostic, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return nil, err
	}
	var changed map[string]lineSet
	if base != "" {
		if changed, err = changedLines(ctx, root, base); err != nil {
			return nil, err
		}
	}
	var (
		declarations []declaration
		jsFiles      []string
		submodules   = Submodules(root)
	)
	err = filepath.WalkDir(root, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		if entry.IsDir() {
			switch entry.Name() {
			case ".git", ".worktrees", "node_modules", "vendor", ".svelte-kit", ".enjoy-logs":
				return filepath.SkipDir
			case "target", "build", ".gradle":
				if BuildOutput(path) {
					return filepath.SkipDir
				}
			}
			if submodules[rel] {
				return filepath.SkipDir
			}
			switch rel {
			case "ui/build", "internal/web/dist", "coverage", "bin", ".ateam":
				return filepath.SkipDir
			}
			return nil
		}
		goTest := strings.HasSuffix(rel, "_test.go")
		jsTest := false
		for _, ext := range []string{"ts", "tsx", "js", "jsx", "mts", "cts", "mjs", "cjs"} {
			if strings.HasSuffix(rel, ".test."+ext) || strings.HasSuffix(rel, ".spec."+ext) {
				jsTest = true
			}
		}
		rustSource := strings.HasSuffix(rel, ".rs")
		javaSource := strings.HasSuffix(rel, ".java")
		if !goTest && !jsTest && !rustSource && !javaSource {
			return nil
		}
		if entry.Type()&os.ModeSymlink != 0 {
			declarations = append(declarations, declaration{File: rel, Line: 1, Error: "symlink test source is not supported"})
			return nil
		}
		switch {
		case goTest:
			declarations = append(declarations, scanGo(root, rel)...)
		case rustSource:
			declarations = append(declarations, scanRust(root, rel)...)
		case javaSource:
			declarations = append(declarations, scanJava(root, rel)...)
		default:
			jsFiles = append(jsFiles, rel)
		}
		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("discover tests: %w", err)
	}
	if len(jsFiles) > 0 {
		ds, err := scanJS(ctx, root, jsFiles)
		if err != nil {
			return nil, err
		}
		declarations = append(declarations, ds...)
	}
	var diagnostics []Diagnostic
	indexed := false
	var scenarios []string // scenario header remainders, built on the first aip directive
	for _, d := range declarations {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		if d.Error != "" {
			if d.Wrapper && changed != nil && !changed[d.File].all && len(changed[d.File].lines) == 0 {
				continue // an untouched brownfield file importing another runner's test stays out of scope
			}
			diagnostics = append(diagnostics, Diagnostic{d.File, d.Line, d.Error})
			continue
		}
		touched := changed == nil || changed[d.File].touches(d)
		found := false
		for _, c := range d.Comments {
			text := strings.TrimSpace(strings.TrimPrefix(c.Text, "//"))
			if strings.HasPrefix(text, aipDirective) {
				if !strings.HasPrefix(c.Text, "//"+aipDirective) {
					found = true
					if touched {
						diagnostics = append(diagnostics, Diagnostic{d.File, c.Line, d.Name + ": write //aip:verifies without a space"})
					}
					continue
				}
				rest := strings.TrimPrefix(c.Text, "//"+aipDirective)
				if rest != "" && !unicode.IsSpace([]rune(rest)[0]) {
					continue // //aip:verifiesX is not the directive
				}
				found = true
				ids := strings.Fields(rest)
				if len(ids) == 0 {
					if touched {
						diagnostics = append(diagnostics, Diagnostic{d.File, c.Line, d.Name + ": aip:verifies names no scenario IDs"})
					}
					continue
				}
				if !indexed {
					var problems []string
					scenarios, problems = scenarioIndex(root)
					indexed = true
					for _, p := range problems {
						diagnostics = append(diagnostics, Diagnostic{d.File, c.Line, d.Name + ": " + p})
					}
				}
				for _, id := range ids {
					if !hasScenario(scenarios, id) {
						diagnostics = append(diagnostics, Diagnostic{d.File, c.Line, d.Name + ": unknown scenario ID: " + id})
					}
				}
				continue
			}
			if !strings.HasPrefix(text, "spec:") {
				continue
			}
			found = true
			ref := strings.TrimSpace(strings.TrimPrefix(text, "spec:"))
			if err := resolve(root, ref); err != nil && (touched || !errors.Is(err, errMalformedCitation)) {
				diagnostics = append(diagnostics, Diagnostic{d.File, c.Line, d.Name + ": " + err.Error()})
			}
		}
		if !found && touched {
			diagnostics = append(diagnostics, Diagnostic{d.File, d.Line, d.Name + ": missing spec citation"})
		}
	}
	sort.Slice(diagnostics, func(i, j int) bool {
		a, b := diagnostics[i], diagnostics[j]
		if a.File != b.File {
			return a.File < b.File
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		return a.Message < b.Message
	})
	return diagnostics, nil
}

func scanGo(root, rel string) []declaration {
	fset := token.NewFileSet()
	data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
	if err != nil {
		return []declaration{{File: rel, Line: 1, Error: "read Go: " + err.Error()}}
	}
	file, err := parser.ParseFile(fset, rel, data, parser.ParseComments)
	if err != nil {
		return []declaration{{File: rel, Line: 1, Error: "parse Go: " + err.Error()}}
	}
	examples := map[string]bool{}
	for _, example := range doc.Examples(file) {
		if example.Output != "" || example.EmptyOutput {
			examples["Example"+example.Name] = true
		}
	}
	var out []declaration
	for _, node := range file.Decls {
		fn, ok := node.(*ast.FuncDecl)
		if !ok || fn.Recv != nil || fn.Body == nil {
			continue
		}
		name := fn.Name.Name
		selected := (testName(name, "Test") && name != "TestMain") || testName(name, "Fuzz")
		if testName(name, "Example") {
			selected = examples[name]
		}
		if !selected {
			continue
		}
		d := declaration{File: rel, Line: fset.Position(fn.Pos()).Line, End: fset.Position(fn.End()).Line, Name: name}
		if fn.Doc != nil && fset.Position(fn.Doc.End()).Line+1 == d.Line {
			for _, c := range fn.Doc.List {
				d.Comments = append(d.Comments, comment{fset.Position(c.Pos()).Line, c.Text})
			}
		}
		out = append(out, d)
	}
	return out
}

func testName(name, prefix string) bool {
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	suffix := strings.TrimPrefix(name, prefix)
	if suffix == "" {
		return true
	}
	r, _ := utf8.DecodeRuneInString(suffix)
	return !unicode.IsLower(r)
}

func resolve(root, ref string) error {
	path, heading, ok := strings.Cut(ref, "#")
	if !ok || strings.Contains(path, " / ") {
		return resolveShorthand(root, ref)
	}
	if !strings.HasPrefix(heading, "Requirement: ") || strings.TrimSpace(strings.TrimPrefix(heading, "Requirement: ")) == "" {
		return errMalformedCitation
	}
	if filepath.IsAbs(path) || strings.Contains(path, "\\") || filepath.ToSlash(filepath.Clean(path)) != path || strings.Contains(path, ":") || strings.HasPrefix(path, "../") {
		return fmt.Errorf("unsafe spec path")
	}
	parts := strings.Split(path, "/")
	canonical := len(parts) == 4 && parts[0] == "openspec" && parts[1] == "specs" && parts[3] == "spec.md"
	inflight := len(parts) == 6 && parts[0] == "openspec" && parts[1] == "changes" && parts[2] != "archive" && parts[3] == "specs" && parts[5] == "spec.md"
	if !canonical && !inflight {
		return fmt.Errorf("expected canonical or in-flight spec.md")
	}
	full := filepath.Join(root, filepath.FromSlash(path))
	data, err := readSpec(root, full)
	if err != nil {
		return err
	}
	count := countRequirement(data, heading)
	if count != 1 {
		return fmt.Errorf("requirement resolves %d times: %s", count, ref)
	}
	return nil
}

func resolveShorthand(root, ref string) error {
	capability, title, ok := strings.Cut(ref, " / ")
	capability = strings.TrimSpace(capability)
	title = strings.TrimSpace(title)
	if !ok || !isValidCapability(capability) || title == "" {
		return errMalformedCitation
	}
	heading := "Requirement: " + title
	canonical := filepath.Join(root, "openspec", "specs", capability, "spec.md")
	var canonicalErr error
	if data, err := readSpec(root, canonical); err == nil {
		if count := countRequirement(data, heading); count == 1 {
			return nil
		} else if count > 1 {
			return fmt.Errorf("requirement resolves %d times: %s", count, ref)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		canonicalErr = err
	}
	matches, _ := fs.Glob(os.DirFS(root), "openspec/changes/*/specs/*/spec.md")
	count := 0
	var inflightErr error
	for _, m := range matches {
		parts := strings.Split(filepath.ToSlash(m), "/")
		if len(parts) != 6 || parts[2] == "archive" || parts[4] != capability {
			continue
		}
		data, err := readSpec(root, filepath.Join(root, filepath.FromSlash(m)))
		if err != nil {
			if inflightErr == nil {
				inflightErr = err
			}
			continue
		}
		count += countRequirement(data, heading)
	}
	if canonicalErr != nil {
		return canonicalErr
	}
	if inflightErr != nil {
		return inflightErr
	}
	if count != 1 {
		return fmt.Errorf("requirement resolves %d times: %s", count, ref)
	}
	return nil
}

func isValidCapability(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		lowerNum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if i == 0 && !lowerNum {
			return false
		}
		if !lowerNum && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

func countRequirement(data, heading string) int {
	count := 0
	EachUnfencedLine(data, func(line string) {
		if line == "### "+heading {
			count++
		}
	})
	return count
}

// readSpec resolves symlinks, refuses paths leaving root, and returns UTF-8 content.
func readSpec(root, path string) (string, error) {
	full, err := filepath.EvalSymlinks(path)
	if err != nil {
		return "", fmt.Errorf("resolve spec: %w", err)
	}
	relative, err := filepath.Rel(root, full)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("spec path escapes repository")
	}
	data, err := os.ReadFile(full)
	if err != nil {
		return "", fmt.Errorf("read spec: %w", err)
	}
	if !utf8.Valid(data) {
		return "", fmt.Errorf("spec is not UTF-8")
	}
	return string(data), nil
}

// ApprovedBy returns the first `Approved-by:` header value outside code fences in an OpenSpec
// proposal, or "". It lives here, beside the fence rule, so both internal/state and the merge
// check in internal/review read it without either importing the other.
func ApprovedBy(text string) string { return headerValue(text, "Approved-by:") }

// JudgedBy returns the first `Judged-by:` header value outside code fences in an OpenSpec proposal, or "": a
// judge's approval under the hold-my-beer opt-in (#424), never the owner's.
func JudgedBy(text string) string { return headerValue(text, "Judged-by:") }

func headerValue(text, prefix string) string {
	value, found := "", false
	EachUnfencedLine(text, func(line string) {
		if found {
			return
		}
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), prefix); ok {
			value, found = strings.TrimSpace(v), true
		}
	})
	return value
}

// EachUnfencedLine calls fn for every line of data outside Markdown code fences. A fence closes
// only on the opener's character, at least its length, with nothing after it.
func EachUnfencedLine(data string, fn func(line string)) {
	var fence byte
	fenceLength := 0
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSuffix(line, "\r")
		trimmed := strings.TrimLeft(line, " ")
		indentation := len(line) - len(trimmed)
		if indentation <= 3 && len(trimmed) >= 3 && (trimmed[0] == '`' || trimmed[0] == '~') {
			n := 0
			for n < len(trimmed) && trimmed[n] == trimmed[0] {
				n++
			}
			if n >= 3 {
				if fence == 0 {
					fence = trimmed[0]
					fenceLength = n
					continue
				}
				if trimmed[0] == fence && n >= fenceLength && strings.TrimSpace(trimmed[n:]) == "" {
					fence = 0
					fenceLength = 0
					continue
				}
			}
		}
		if fence == 0 {
			fn(line)
		}
	}
}

// scenarioIndex collects scenario header remainders from canonical and in-flight specs, never archive/.
// Unreadable or escaping spec files are returned as problems rather than skipped silently.
func scenarioIndex(root string) ([]string, []string) {
	var headers []string
	var problems []string
	var paths []string
	for _, pattern := range []string{"openspec/specs/*/spec.md", "openspec/changes/*/specs/*/spec.md"} {
		// fs.Glob over the root keeps glob metacharacters in root itself from acting as pattern.
		matches, _ := fs.Glob(os.DirFS(root), pattern) // errs only on a malformed pattern; both are constants
		for _, m := range matches {
			paths = append(paths, filepath.Join(root, filepath.FromSlash(m)))
		}
	}
	const header = "#### Scenario: "
	for _, path := range paths {
		rel, _ := filepath.Rel(root, path)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "openspec/changes/archive/") {
			continue
		}
		data, err := readSpec(root, path)
		if err != nil {
			problems = append(problems, rel+": "+err.Error())
			continue
		}
		EachUnfencedLine(data, func(line string) {
			if rest, ok := strings.CutPrefix(line, header); ok {
				headers = append(headers, rest)
			}
		})
	}
	return headers, problems
}

// hasScenario reports whether some header remainder is id or starts with id and a space.
func hasScenario(headers []string, id string) bool {
	for _, h := range headers {
		if h == id || strings.HasPrefix(h, id+" ") {
			return true
		}
	}
	return false
}

// Format renders diagnostics in their deterministic check order.
func Format(ds []Diagnostic) string {
	var out strings.Builder
	for _, d := range ds {
		fmt.Fprintf(&out, "%s:%d: %s\n", d.File, d.Line, d.Message)
	}
	return out.String()
}

// scanJS parses JS/TS test files with the embedded scanner, using the typescript each file reaches.
func scanJS(ctx context.Context, root string, jsFiles []string) ([]declaration, error) {
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	args := append([]string{"--input-type=module", "-", root}, jsFiles...)
	cmd := exec.CommandContext(cctx, "node", args...)
	cmd.Dir = root
	cmd.Stdin = strings.NewReader(vitestScanner)
	if cmd.Err != nil { // exec.Command's own PATH lookup failed
		return nil, fmt.Errorf("scan JS/TS tests: node is not on PATH: install Node 22 or 24 to scan JS/TS tests such as %s", jsFiles[0])
	}
	out, err := cmd.Output()
	// The scanner exits 3 when a test file has no typescript between its directory and the root (#350).
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() == 3 {
		return nil, fmt.Errorf("scan JS/TS tests: %s", strings.TrimSpace(string(exit.Stderr)))
	}
	if err != nil {
		return nil, fmt.Errorf("scan JS/TS tests (requires node and typescript in each test's package): %w", err)
	}
	var ds []declaration
	if err := json.Unmarshal(out, &ds); err != nil {
		return nil, fmt.Errorf("decode Vitest scan: %w", err)
	}
	return ds, nil
}
