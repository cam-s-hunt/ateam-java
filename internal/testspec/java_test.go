package testspec

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"
)

// javaSuite holds JUnit 4 and JUnit 5 tests: cited, cited across Javadoc and another annotation, uncited, dangling,
// and fixture text that must not create declarations.
const javaSuite = `package demo;

import org.junit.jupiter.api.DisplayName;
import org.junit.jupiter.params.ParameterizedTest;

class SensorTest {
    ` + citation + `    @org.junit.Test
    public void cited() {
        String s = "}";
    }

    ` + citation + `    /**
     * Javadoc between the citation and the method.
     */
    @DisplayName("not a ) test")
    @ParameterizedTest
    void citedAcrossStack(int n) {
    }

    @Test
    void uncited() {}

    ` + rustDangling + `    @Test
    void dangling() {}

    static final String FIXTURE = """
        @Test void fake() {}
        """;
    // @Test void alsoFake() {}
    /* @Test void blockFake() {} */
    char c = '}';
    Class<?> k = SensorTest.class;
}
`

// spec: test-attribution / Java test declarations
func TestJavaJUnit4And5Tests(t *testing.T) {
	root := fixture(t, "package p\n", "### Requirement: Works\n")
	writeTree(t, root, map[string]string{
		"sensors/drv/src/test/java/demo/SensorTest.java": javaSuite,
		"sensors/drv/src/main/java/demo/Sensor.java":     "package demo;\npublic class Sensor { void run() {} }\n",
		"sensors/drv/build.gradle":                       "",
		"sensors/drv/build/generated/Gen.java":           "class Gen { @Test void generated() {} }\n",
	})
	ds, err := Check(context.Background(), root, "")
	if err != nil {
		t.Fatal(err)
	}
	want := strings.Join([]string{
		"sensors/drv/src/test/java/demo/SensorTest.java:23: SensorTest.uncited: missing spec citation",
		"sensors/drv/src/test/java/demo/SensorTest.java:25: SensorTest.dangling: requirement resolves 0 times: openspec/specs/demo/spec.md#Requirement: Missing",
	}, "\n") + "\n"
	if got := Format(ds); got != want {
		t.Fatalf("got:\n%s\nwant:\n%s", got, want)
	}
}

// spec: test-attribution / Java test declarations
func TestJavaSelectionAndAttachment(t *testing.T) {
	cite := strings.TrimSuffix(citation, "\n")
	cases := []struct {
		name, src string
		want      []declaration
	}{
		{"citation above stacked annotations and javadoc", citation + "@Test\n/** Doc. */\n@Timeout(5)\npublic void stacked() {\n}\n",
			[]declaration{{File: "X.java", Line: 5, End: 6, Start: 2, Name: "stacked", Comments: []comment{{1, cite}, {3, "/** Doc. */"}}}}},
		{"citation between annotations", "@DisplayName(\"x\")\n" + citation + "@Test\nvoid between() {}\n",
			[]declaration{{File: "X.java", Line: 4, End: 4, Start: 1, Name: "between", Comments: []comment{{2, cite}}}}},
		{"blank line detaches", citation + "\n@Test\nvoid detached() {}\n",
			[]declaration{{File: "X.java", Line: 4, End: 4, Start: 3, Name: "detached"}}},
		{"trailing code comment does not attach", "int x = 1; " + citation + "@Test\nvoid trailing() {}\n",
			[]declaration{{File: "X.java", Line: 3, End: 3, Start: 2, Name: "trailing"}}},
		{"JUnit 5 kinds and qualified names", "@RepeatedTest(3)\nvoid a() {}\n@TestFactory\nStream<DynamicTest> b() { return null; }\n@org.junit.jupiter.api.TestTemplate\nvoid c() {}\n@ParameterizedTest\nvoid d(int n) {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "a"}, {File: "X.java", Line: 4, End: 4, Start: 3, Name: "b"}, {File: "X.java", Line: 6, End: 6, Start: 5, Name: "c"}, {File: "X.java", Line: 8, End: 8, Start: 7, Name: "d"}}},
		{"modifiers, generics and throws", "@Test\npublic static <T> void g(@TempDir Path p) throws IOException, X {\n}\n",
			[]declaration{{File: "X.java", Line: 2, End: 3, Start: 1, Name: "g"}}},
		{"nested classes name the path", "class Outer {\n  @Nested\n  class Inner {\n    @Test\n    void t() {}\n  }\n}\n",
			[]declaration{{File: "X.java", Line: 5, End: 5, Start: 4, Name: "Outer.Inner.t"}}},
		{"comment inside an annotation name", "@ /* c */ Test\nvoid missed() {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "missed"}}},
		{"comment inside a qualified name", "@org /* a */ .junit./* c */Test\nvoid q() {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "q"}}},
		{"comment before annotation arguments", "@Test /* c */ (timeout = 10)\nvoid t() {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "t"}}},
		{"annotation after a modifier", "@Test public @Timeout(1)\nvoid actualName() {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "actualName"}}},
		{"citation above a modifier", citation + "public @Test void cited() {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 2, Name: "cited", Comments: []comment{{1, cite}}}}},
		{"type annotation in the return type", "@Test\n<T> @A(1) T typed() { return null; }\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "typed"}}},
		{"comment before the parameter list", "@Test\nvoid spaced /* c */ () {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "spaced"}}},
		{"composed annotation definition", "@Target(ElementType.METHOD)\n@org.junit.jupiter.api.Test\npublic @interface FastTest {}\nclass A {\n  @FastTest\n  void composed() {}\n  @Test\n  void direct() {}\n}\n",
			[]declaration{{File: "X.java", Line: 8, End: 8, Start: 7, Name: "A.direct"}}},
		{"meta-annotations of other JUnit kinds", "@ParameterizedTest\n@MethodSource\n@ /* c */ interface Cases {}\n", nil},
		{"non-test annotations", "@Testcontainers\nclass A {\n  @BeforeEach\n  void setUp() {}\n  @Tested\n  void x() {}\n}\n@interface Test {}\n", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := scanJavaSource("X.java", []byte(tc.src))
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

// Forms javac compiles as tests must stay visible: a lone CR ends a // comment (JLS 3.4), and identifier-ignorable
// characters vanish from an annotation name. Wrong behavior: the comment swallows the next line, or @Te<U+200C>st
// reads as two tokens, and an uncited test passes (#11).
// spec: test-attribution / Java line terminators and identifiers
func TestJavaLineTerminatorsAndIgnorables(t *testing.T) {
	cases := []struct {
		name, src string
		want      []declaration
	}{
		// Positions stay in git's LF coordinates, so a CR-only file is one line long.
		{"lone CR ends a line comment", "// note\r@Test\rvoid hidden() {}\r",
			[]declaration{{File: "X.java", Line: 1, End: 1, Start: 1, Name: "hidden", Comments: []comment{{1, "// note"}}}}},
		// Attachment follows Java's lines while positions stay in git's (review round 2): a citation on the CR line
		// above a test attaches, a blank CR line detaches it, and a comment trailing code does not attach.
		{"citation attaches across CR-only lines", citation[:len(citation)-1] + "\r@Test\rvoid cited() {}\r",
			[]declaration{{File: "X.java", Line: 1, End: 1, Start: 1, Name: "cited", Comments: []comment{{1, strings.TrimSuffix(citation, "\n")}}}}},
		{"citation on the CR line after code attaches", "int x = 1;\r" + citation[:len(citation)-1] + "\r@Test\rvoid next() {}\r",
			[]declaration{{File: "X.java", Line: 1, End: 1, Start: 1, Name: "next", Comments: []comment{{1, strings.TrimSuffix(citation, "\n")}}}}},
		{"blank CR line detaches", citation[:len(citation)-1] + "\r\r@Test\rvoid detached() {}\r",
			[]declaration{{File: "X.java", Line: 1, End: 1, Start: 1, Name: "detached"}}},
		{"comment trailing code on a CR line does not attach", "int x = 1; " + citation[:len(citation)-1] + "\r@Test\rvoid trailing() {}\r",
			[]declaration{{File: "X.java", Line: 1, End: 1, Start: 1, Name: "trailing"}}},
		{"CRLF counts one line", "// note\r\n@Test\r\nvoid crlf() {}\r\n",
			[]declaration{{File: "X.java", Line: 3, End: 3, Start: 2, Name: "crlf", Comments: []comment{{1, "// note"}}}}},
		{"format character inside the name", "@Te\u200cst\nvoid zw() {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "zw"}}},
		{"control character inside the name", "@Tes\x01t\nvoid ctl() {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "ctl"}}},
		{"format character inside the method name", "@Test\nvoid a\u200db() {}\n",
			[]declaration{{File: "X.java", Line: 2, End: 2, Start: 1, Name: "ab"}}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := scanJavaSource("X.java", []byte(tc.src)); !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

// A long run of comments above one test attaches in source order. The adversarial review measured 16,000
// Javadoc comments scanning quadratically while each was prepended by copying; collecting bottom-up and reversing
// once keeps it linear, and the order must survive that.
// spec: test-attribution / Java test declarations
func TestJavaLongCommentRunKeepsOrder(t *testing.T) {
	const n = 16000
	var b strings.Builder
	for i := range n {
		fmt.Fprintf(&b, "/** c%d */\n", i)
	}
	b.WriteString("@Test\nvoid t() {}\n")
	got := scanJavaSource("X.java", []byte(b.String()))
	if len(got) != 1 || len(got[0].Comments) != n {
		t.Fatalf("got %d declarations, want 1 with %d comments", len(got), n)
	}
	if first, last := got[0].Comments[0], got[0].Comments[n-1]; first != (comment{1, "/** c0 */"}) || last != (comment{n, fmt.Sprintf("/** c%d */", n-1)}) {
		t.Fatalf("comments out of order: first %+v, last %+v", first, last)
	}
}

// spec: test-attribution / Java test declarations
func TestJavaFailsClosed(t *testing.T) {
	for name, tc := range map[string]struct{ src, want string }{
		"unterminated text block":   {"class A {\n  String s = \"\"\"\n    open\n}\n", "parse Java: unterminated text block"},
		"unterminated string":       {"class A { String s = \"open; }\n", "parse Java: unterminated string"},
		"string split by a lone CR": {"class A { String s = \"a\rb\"; }\n", "parse Java: unterminated string"},
		// Each closes on the next line, so only the newline rule rejects it, not reaching EOF (#11).
		"string closed on the next line": {"class A { String s = \"a\nb\"; }\n", "parse Java: unterminated string"},
		"char closed on the next line":   {"class A { char c = '\n'; }\n", "parse Java: unterminated character literal"},
		// A backslash does not carry an ordinary literal over a line terminator either.
		"string escape before LF":     {"class A { String s = \"a\\\nb\"; }\n", "parse Java: unterminated string"},
		"string escape before CR":     {"class A { String s = \"a\\\rb\"; }\n", "parse Java: unterminated string"},
		"char escape before LF":       {"class A { char c = '\\\n'; }\n", "parse Java: unterminated character literal"},
		"char escape before CR":       {"class A { char c = '\\\r'; }\n", "parse Java: unterminated character literal"},
		"unterminated char":           {"class A { char c = 'x; }\n", "parse Java: unterminated character literal"},
		"unclosed block comment":      {"/* open\nclass A {}\n", "parse Java: unterminated block comment"},
		"unbalanced braces":           {"class A {}\n}\n", "parse Java: unbalanced closing brace"},
		"unclosed brace":              {"class A {\n", "parse Java: unclosed brace"},
		"annotation on a field":       {"class A {\n  @Test\n  int x = 1;\n}\n", "test annotation is not on a method"},
		"annotation on a class":       {"@Test\npublic class A {}\n", "test annotation is not on a method"},
		"annotation at EOF":           {"@Test\n", "test annotation is not on a method"},
		"abstract test method":        {"abstract class A {\n  @Test\n  abstract void t();\n}\n", "t: test method has no body"},
		"unterminated annotation arg": {"@Test(timeout = 5\nvoid t() {}\n", "parse Java: unterminated annotation"},
	} {
		t.Run(name, func(t *testing.T) {
			got := scanJavaSource("X.java", []byte(tc.src))
			if len(got) != 1 || !strings.Contains(got[0].Error, tc.want) {
				t.Fatalf("got %+v, want one error containing %q", got, tc.want)
			}
		})
	}
}

// The lexer must never panic, and truncating a well-formed source inside a literal or comment must fail closed
// rather than yield declarations from text it never finished reading.
// spec: test-attribution / Java test declarations
func FuzzJavaLexer(f *testing.F) {
	for _, s := range []string{javaSuite, "class A { String s = \"\"\"\n x \"\"\"; }", "@Test\nvoid t() {}", "char c = '\\'';", "/** */"} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		ds := scanJavaSource("X.java", []byte(src))
		for _, d := range ds {
			if d.Error == "" && (d.Line < 1 || d.End < d.Line || d.Name == "") {
				t.Fatalf("malformed declaration %+v from %q", d, src)
			}
			if d.Error != "" {
				return
			}
		}
		// Independent of the lexer's internals: a source that scans cleanly and is then followed by a test method
		// on fresh lines either fails closed or discovers that method, so a lexer that swallows trailing text
		// (an unclosed comment or literal read as closed) is caught rather than yielding nothing.
		probe := src + "\n@Test\nvoid zzProbe() {}\n"
		for _, d := range scanJavaSource("X.java", []byte(probe)) {
			if d.Error != "" || d.Name == "zzProbe" || strings.HasSuffix(d.Name, ".zzProbe") {
				return
			}
		}
		t.Fatalf("appended test method not discovered and no error, from %q", src)
	})
}
