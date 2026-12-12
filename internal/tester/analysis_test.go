package tester

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func caseOf(name, action string, elapsed float64) *TestCase {
	return &TestCase{Name: name, Action: action, Elapsed: elapsed, Output: []string{"out " + name + "\n"}}
}

func TestSlowest_SortsAndSkipsParentsAndSkips(t *testing.T) {
	res := &Results{Packages: []*PackageResult{
		{Name: "a", Cases: []*TestCase{
			caseOf("TestParent", "pass", 5),
			caseOf("TestParent/fast", "pass", 0.1),
			caseOf("TestParent/slow", "pass", 4),
			caseOf("TestZero", "pass", 0),
			caseOf("TestSkipped", "skip", 9),
		}},
		{Name: "b", Cases: []*TestCase{
			caseOf("TestFailing", "fail", 2),
		}},
	}}

	got := res.Slowest(10)
	var names []string
	for _, s := range got {
		names = append(names, s.Package+"."+s.Name)
	}
	want := []string{"a.TestParent/slow", "b.TestFailing", "a.TestParent/fast"}
	if !reflect.DeepEqual(names, want) {
		t.Fatalf("Slowest = %v, want %v", names, want)
	}

	if limited := res.Slowest(1); len(limited) != 1 || limited[0].Name != "TestParent/slow" {
		t.Fatalf("Slowest(1) = %+v", limited)
	}
	if res.Slowest(0) != nil {
		t.Fatal("Slowest(0) should be nil")
	}
}

func failingResults() *Results {
	return &Results{Packages: []*PackageResult{
		{Name: "pkg/a", Action: "fail", Cases: []*TestCase{
			caseOf("TestFlaky", "fail", 0.1),
			caseOf("TestSub", "fail", 0.2),
			caseOf("TestSub/one", "fail", 0.1),
			caseOf("TestSub/two", "pass", 0.1),
			caseOf("TestOK", "pass", 0.1),
		}},
		{Name: "pkg/b", Action: "pass", Cases: []*TestCase{caseOf("TestFine", "pass", 0.1)}},
	}}
}

func TestRerunFailed_RecoversFlakyAndKeepsRealFailures(t *testing.T) {
	res := failingResults()

	var calls [][]string
	run := func(dir string, args []string) (*Results, error) {
		calls = append(calls, args)
		return &Results{Packages: []*PackageResult{{
			Name:   "pkg/a",
			Action: "fail",
			Cases: []*TestCase{
				caseOf("TestFlaky", "pass", 0.3),
				caseOf("TestSub", "fail", 0.2),
				caseOf("TestSub/one", "fail", 0.1),
				caseOf("TestSub/two", "pass", 0.1),
			},
		}}}, nil
	}

	var msgs []string
	if err := RerunFailed(".", []string{"-race"}, res, 1, run, func(m string) { msgs = append(msgs, m) }); err != nil {
		t.Fatal(err)
	}

	if len(calls) != 1 {
		t.Fatalf("expected 1 rerun call, got %d", len(calls))
	}
	joined := strings.Join(calls[0], " ")
	for _, want := range []string{"-race", "-count=1", "-run ^(TestFlaky|TestSub)$", "pkg/a"} {
		if !strings.Contains(joined, want) {
			t.Errorf("rerun args %q missing %q", joined, want)
		}
	}
	if !strings.HasSuffix(joined, "pkg/a") {
		t.Errorf("package must be last argument: %q", joined)
	}
	if len(msgs) != 1 || !strings.Contains(msgs[0], "Re-running 2 failed tests (attempt 1/1)") {
		t.Errorf("unexpected notifications: %v", msgs)
	}

	flaky := res.FlakyTests()
	if len(flaky) != 1 || flaky[0].Case.Name != "TestFlaky" || flaky[0].Attempts != 2 || flaky[0].Package != "pkg/a" {
		t.Fatalf("FlakyTests = %+v", flaky)
	}
	if res.Flaky() != 1 {
		t.Errorf("Flaky() = %d", res.Flaky())
	}
	if got := flaky[0].Case.FailedOutput; len(got) == 0 {
		t.Error("recovered test should keep failed output")
	}
	if !res.HasFailures() {
		t.Error("TestSub still fails; results must still report failures")
	}
	if res.Packages[0].Action != "fail" {
		t.Errorf("package should stay failed, got %q", res.Packages[0].Action)
	}
}

func TestRerunFailed_AllRecoveredFlipsPackage(t *testing.T) {
	res := failingResults()
	run := func(dir string, args []string) (*Results, error) {
		return &Results{Packages: []*PackageResult{{
			Name:   "pkg/a",
			Action: "pass",
			Cases: []*TestCase{
				caseOf("TestFlaky", "pass", 0.1),
				caseOf("TestSub", "pass", 0.1),
				caseOf("TestSub/one", "pass", 0.1),
				caseOf("TestSub/two", "pass", 0.1),
			},
		}}}, nil
	}
	if err := RerunFailed(".", nil, res, 3, run, nil); err != nil {
		t.Fatal(err)
	}
	if res.HasFailures() {
		t.Fatal("expected no failures after recovery")
	}
	if res.Packages[0].Action != "pass" {
		t.Errorf("package action = %q, want pass", res.Packages[0].Action)
	}
	// TestSub recovered too, subtests are not counted as flaky on their own.
	if res.Flaky() != 2 {
		t.Errorf("Flaky() = %d, want 2 (TestFlaky and TestSub)", res.Flaky())
	}
}

func TestRerunFailed_StopsAfterAttempts(t *testing.T) {
	res := &Results{Packages: []*PackageResult{{Name: "p", Action: "fail", Cases: []*TestCase{caseOf("TestBad", "fail", 1)}}}}
	calls := 0
	run := func(dir string, args []string) (*Results, error) {
		calls++
		return &Results{Packages: []*PackageResult{{Name: "p", Action: "fail", Cases: []*TestCase{caseOf("TestBad", "fail", 1)}}}}, nil
	}
	if err := RerunFailed(".", nil, res, 2, run, nil); err != nil {
		t.Fatal(err)
	}
	if calls != 2 {
		t.Errorf("calls = %d, want 2", calls)
	}
	if res.Flaky() != 0 || !res.HasFailures() {
		t.Error("persistent failure must stay a failure")
	}
}

func TestRerunFailed_NoopCases(t *testing.T) {
	run := func(dir string, args []string) (*Results, error) {
		t.Fatal("runner must not be called")
		return nil, nil
	}
	if err := RerunFailed(".", nil, nil, 2, run, nil); err != nil {
		t.Fatal(err)
	}
	passing := &Results{Packages: []*PackageResult{{Name: "p", Cases: []*TestCase{caseOf("TestOK", "pass", 1)}}}}
	if err := RerunFailed(".", nil, passing, 2, run, nil); err != nil {
		t.Fatal(err)
	}
	build := &Results{BuildError: "boom", Packages: []*PackageResult{{Name: "p", Cases: []*TestCase{caseOf("TestBad", "fail", 1)}}}}
	if err := RerunFailed(".", nil, build, 2, run, nil); err != nil {
		t.Fatal(err)
	}
}

func TestRerunFailed_PropagatesRunnerError(t *testing.T) {
	res := failingResults()
	want := errors.New("exec failed")
	err := RerunFailed(".", nil, res, 1, func(string, []string) (*Results, error) { return nil, want }, nil)
	if !errors.Is(err, want) {
		t.Fatalf("err = %v, want %v", err, want)
	}
}

func TestRerunFailed_QuotesRegexpMetacharacters(t *testing.T) {
	res := &Results{Packages: []*PackageResult{{Name: "p", Action: "fail", Cases: []*TestCase{caseOf("Test(a.b)", "fail", 1)}}}}
	var got []string
	run := func(dir string, args []string) (*Results, error) {
		got = args
		return &Results{}, nil
	}
	if err := RerunFailed(".", nil, res, 1, run, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.Join(got, " "), `^(Test\(a\.b\))$`) {
		t.Errorf("args = %v", got)
	}
}

func TestRerunMessage_Singular(t *testing.T) {
	if got := rerunMessage(1, 1, 2); got != "Re-running 1 failed test (attempt 1/2)" {
		t.Errorf("got %q", got)
	}
}
