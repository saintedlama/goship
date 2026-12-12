package report

import (
	"bytes"
	"strings"
	"testing"
	"time"

	"github.com/saintedlama/goship/v2/internal/check"
	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

func rerunResults() *tester.Results {
	return &tester.Results{Packages: []*tester.PackageResult{{
		Name:    "example.com/m/pkg",
		Action:  "pass",
		Elapsed: 1,
		Cases: []*tester.TestCase{
			{Name: "TestSlow", Action: "pass", Elapsed: 1.5},
			{Name: "TestFlaky", Action: "pass", Elapsed: 0.25, Flaky: true, Attempts: 2},
			{Name: "TestFast", Action: "pass", Elapsed: 0},
		},
	}, {
		Name:    "example.com/m/other",
		Action:  "pass",
		Elapsed: 1,
		Cases:   []*tester.TestCase{{Name: "TestOther", Action: "pass", Elapsed: 0.5}},
	}}}
}

func covResults(total float64) *coverage.Results {
	return &coverage.Results{
		Total:    total,
		Packages: []*coverage.PackageCoverage{{Name: "example.com/m/pkg", Percent: total}},
	}
}

func TestCoverageGate(t *testing.T) {
	cases := []struct {
		name        string
		data        Data
		wantEnabled bool
		wantPassed  bool
	}{
		{"disabled", Data{Coverage: covResults(10)}, false, true},
		{"no coverage", Data{MinCoverage: 80}, false, true},
		{"pass", Data{Coverage: covResults(80), MinCoverage: 80}, true, true},
		{"fail", Data{Coverage: covResults(79.9), MinCoverage: 80}, true, false},
	}
	for _, tc := range cases {
		enabled, passed := coverageGate(tc.data)
		if enabled != tc.wantEnabled || passed != tc.wantPassed {
			t.Errorf("%s: got (%v,%v), want (%v,%v)", tc.name, enabled, passed, tc.wantEnabled, tc.wantPassed)
		}
	}
}

func renderTerminal(t *testing.T, data Data) string {
	t.Helper()
	var buf bytes.Buffer
	rep := &TerminalReporter{Out: &buf}
	if err := rep.Report(data); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func TestTerminal_SlowestFlakyAndSummary(t *testing.T) {
	out := renderTerminal(t, Data{Tests: rerunResults(), Slowest: 2})

	for _, want := range []string{
		"Flaky Tests",
		"~ TestFlaky (pkg, passed on attempt 2)",
		"Slowest Tests",
		"1.500s  TestSlow (pkg)",
		"0.500s  TestOther (other)",
		"4 total, 4 passed, 0 failed, 0 skipped, 1 flaky",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "TestFlaky (pkg)") && strings.Count(out, "TestFlaky") > 1 {
		// flaky test is only listed in the flaky section when it is not among the slowest two
		t.Errorf("unexpected slowest entry for TestFlaky:\n%s", out)
	}
	if strings.Index(out, "Slowest Tests") > strings.Index(out, "Summary") {
		t.Errorf("slowest section must come before the summary:\n%s", out)
	}
}

func TestTerminal_SlowestDisabled(t *testing.T) {
	out := renderTerminal(t, Data{Tests: rerunResults(), Slowest: 0})
	if strings.Contains(out, "Slowest Tests") {
		t.Errorf("slowest section should be hidden:\n%s", out)
	}
}

func TestTerminal_CoverageGate(t *testing.T) {
	fail := renderTerminal(t, Data{Coverage: covResults(70), MinCoverage: 80})
	for _, want := range []string{"minimum 80.0% statements: failed (70.0% measured)", "Statement coverage below minimum"} {
		if !strings.Contains(fail, want) {
			t.Errorf("missing %q:\n%s", want, fail)
		}
	}

	pass := renderTerminal(t, Data{Coverage: covResults(90), MinCoverage: 80})
	if !strings.Contains(pass, "minimum 80.0% statements: passed") {
		t.Errorf("missing pass line:\n%s", pass)
	}
	if strings.Contains(pass, "Statement coverage below minimum") {
		t.Errorf("unexpected failure footer:\n%s", pass)
	}

	off := renderTerminal(t, Data{Coverage: covResults(10)})
	if strings.Contains(off, "minimum") {
		t.Errorf("gate must be hidden when disabled:\n%s", off)
	}
}

func TestTerminal_Checks(t *testing.T) {
	out := renderTerminal(t, Data{Checks: []check.Result{
		{Name: "gofmt", Passed: true},
		{Name: "vet", Output: "bad.go:1: Printf diagnostic"},
	}})
	for _, want := range []string{"Checks", "✓ gofmt", "✗ vet", "bad.go:1: Printf diagnostic", "Checks failed"} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%s", want, out)
		}
	}
}

func TestGitHubMarkdown_Checks(t *testing.T) {
	md := buildGitHubMarkdown(Data{Checks: []check.Result{
		{Name: "gofmt", Passed: true},
		{Name: "vet", Output: "bad.go:1: Printf diagnostic"},
	}})
	for _, want := range []string{
		"🧹 **Checks:** FAIL — gofmt, vet",
		"## 🧹 Checks",
		"| `gofmt` | ✅ |",
		"| `vet` | ❌ |",
		"### ❌ vet",
		"bad.go:1: Printf diagnostic",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
}

func TestGitHubAnnotations_Checks(t *testing.T) {
	var buf bytes.Buffer
	writeGitHubAnnotations(&buf, Data{Checks: []check.Result{{Name: "vet", Output: "bad"}}})
	if !strings.Contains(buf.String(), "::error title=❌ vet check failed::bad") {
		t.Errorf("missing check annotation: %q", buf.String())
	}
}

func TestGitHubCoverageBar(t *testing.T) {
	tests := []struct {
		pct  float64
		want string
	}{
		{0, "&emsp;&emsp;&emsp;&emsp;&emsp;&emsp;&emsp;&emsp;&emsp;&emsp;"},
		{50, "🟥🟥🟥🟥🟥&emsp;&emsp;&emsp;&emsp;&emsp;"},
		{70, "🟨🟨🟨🟨🟨🟨🟨&emsp;&emsp;&emsp;"},
		{100, "🟩🟩🟩🟩🟩🟩🟩🟩🟩🟩"},
	}
	for _, tc := range tests {
		if got := githubCoverageBar(tc.pct, 10); got != tc.want {
			t.Errorf("githubCoverageBar(%v) = %q, want %q", tc.pct, got, tc.want)
		}
	}
}

func TestGitHubMarkdown_SlowestFlakyAndGate(t *testing.T) {
	md := buildGitHubMarkdown(Data{
		Tests:       rerunResults(),
		Coverage:    covResults(70),
		Slowest:     1,
		MinCoverage: 80,
	})
	for _, want := range []string{
		"### ⚠️ Flaky Tests",
		"- ⚠️ `TestFlaky` (`pkg`) passed on attempt 2",
		"### 🐢 Slowest Tests",
		"| 1.500s | `TestSlow` | `pkg` |",
		"4 total, 4 passed, 0 failed, 0 skipped, 1 flaky",
		"📊 **Statement coverage:** 70.0% (minimum 80% statements: failed)",
		"minimum 80.0% statements: failed (70.0% measured)",
	} {
		if !strings.Contains(md, want) {
			t.Errorf("markdown missing %q:\n%s", want, md)
		}
	}
	if strings.Contains(md, "TestOther") {
		t.Errorf("slowest limited to 1 entry:\n%s", md)
	}
}

func TestGitHubAnnotations_FlakyAndGate(t *testing.T) {
	var buf bytes.Buffer
	writeGitHubAnnotations(&buf, Data{Tests: rerunResults(), Coverage: covResults(70), MinCoverage: 80})
	out := buf.String()
	if !strings.Contains(out, "::warning title=⚠️ Flaky test example.com/m/pkg TestFlaky::") {
		t.Errorf("missing flaky warning:\n%s", out)
	}
	if !strings.Contains(out, "::error title=❌ Statement coverage below minimum::Total statement coverage 70.0%25 is below the required 80.0%25") {
		t.Errorf("missing gate error:\n%s", out)
	}
}

func TestGitHubAnnotations_GateWithoutTests(t *testing.T) {
	var buf bytes.Buffer
	writeGitHubAnnotations(&buf, Data{Coverage: covResults(10), MinCoverage: 50})
	if !strings.Contains(buf.String(), "Statement coverage below minimum") {
		t.Errorf("gate annotation should not depend on test results: %q", buf.String())
	}
}

func TestGitLabProvider_Detection(t *testing.T) {
	env := func(vars map[string]string) Env {
		return Env{Getenv: func(k string) string { return vars[k] }, Out: &bytes.Buffer{}}
	}

	rep := Detect(env(map[string]string{"GITLAB_CI": "true"}))
	if rep.Name() != "gitlab" {
		t.Errorf("GITLAB_CI=true should select gitlab, got %s", rep.Name())
	}

	// GitHub takes precedence when both are somehow set.
	rep = Detect(env(map[string]string{"GITLAB_CI": "true", "GITHUB_ACTIONS": "true"}))
	if rep.Name() != "github" {
		t.Errorf("GITHUB_ACTIONS should win, got %s", rep.Name())
	}

	if Detect(env(nil)).Name() != "terminal" {
		t.Error("default should remain terminal")
	}

	named, err := Select("gitlab", env(nil))
	if err != nil || named.Name() != "gitlab" {
		t.Errorf("Select(gitlab) = %v, %v", named, err)
	}
}

func TestGitLabColorEnabledInCI(t *testing.T) {
	env := Env{Getenv: func(k string) string {
		if k == "GITLAB_CI" {
			return "true"
		}
		return ""
	}}
	if !supportsColor(env) {
		t.Error("GitLab job logs render ANSI colors")
	}
	env.NoColor = true
	if supportsColor(env) {
		t.Error("NoColor must still win")
	}
}

func TestGitLabReporter_SectionsAndCoverageLine(t *testing.T) {
	var buf bytes.Buffer
	now := time.Unix(1700000000, 0)
	rep := &GitLabReporter{Out: &buf, Now: func() time.Time { return now }}

	if err := rep.Report(Data{Tests: rerunResults(), Coverage: covResults(74.5), Slowest: 1}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()

	for _, want := range []string{
		"\x1b[0Ksection_start:1700000000:goship_tests[collapsed=true]\r\x1b[0KTests: 4 total, 4 passed, 0 failed, 0 skipped, 1 flaky\n",
		"\x1b[0Ksection_end:1700000000:goship_tests\r\x1b[0K\n",
		"\x1b[0Ksection_start:1700000000:goship_coverage[collapsed=true]\r\x1b[0KStatement Coverage: 74.5%\n",
		"\x1b[0Ksection_end:1700000000:goship_coverage\r\x1b[0K\n",
		"Total statement coverage: 74.5%\n",
		"Slowest Tests",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%q", want, out)
		}
	}
}

func TestGitLabReporter_FailureExpandsSectionAndFooter(t *testing.T) {
	failing := &tester.Results{Packages: []*tester.PackageResult{{
		Name: "example.com/m/pkg", Action: "fail",
		Cases: []*tester.TestCase{{Name: "TestBad", Action: "fail", Output: []string{"boom\n"}}},
	}}}
	var buf bytes.Buffer
	rep := &GitLabReporter{Out: &buf, Now: func() time.Time { return time.Unix(1, 0) }}
	if err := rep.Report(Data{Tests: failing, Coverage: covResults(10), MinCoverage: 50}); err != nil {
		t.Fatal(err)
	}
	out := buf.String()
	for _, want := range []string{
		"section_start:1:goship_tests[collapsed=false]",
		"section_start:1:goship_coverage[collapsed=false]",
		"Tests failed",
		"Statement coverage below minimum",
		"boom",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %q:\n%q", want, out)
		}
	}
}
