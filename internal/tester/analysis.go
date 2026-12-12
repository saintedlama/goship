package tester

import (
	"fmt"
	"regexp"
	"sort"
	"strings"
)

// SlowTest identifies a single test together with how long it took.
type SlowTest struct {
	Package string
	Name    string
	Action  string  // "pass" or "fail"
	Elapsed float64 // seconds
}

// Slowest returns up to n of the slowest executed tests, slowest first.
// Parent tests that merely aggregate the time of their subtests are skipped,
// as are skipped tests and tests that took no measurable time.
func (r *Results) Slowest(n int) []SlowTest {
	if n <= 0 {
		return nil
	}
	var all []SlowTest
	for _, pkg := range r.Packages {
		parents := map[string]bool{}
		for _, tc := range pkg.Cases {
			for i := 0; i < len(tc.Name); i++ {
				if tc.Name[i] == '/' {
					parents[tc.Name[:i]] = true
				}
			}
		}
		for _, tc := range pkg.Cases {
			if (tc.Action != "pass" && tc.Action != "fail") || tc.Elapsed <= 0 || parents[tc.Name] {
				continue
			}
			all = append(all, SlowTest{Package: pkg.Name, Name: tc.Name, Action: tc.Action, Elapsed: tc.Elapsed})
		}
	}
	sort.SliceStable(all, func(i, j int) bool {
		if all[i].Elapsed != all[j].Elapsed {
			return all[i].Elapsed > all[j].Elapsed
		}
		if all[i].Package != all[j].Package {
			return all[i].Package < all[j].Package
		}
		return all[i].Name < all[j].Name
	})
	if len(all) > n {
		all = all[:n]
	}
	return all
}

// FlakyTest is a top-level test that failed at first but passed on a rerun.
type FlakyTest struct {
	Package  string
	Case     *TestCase
	Attempts int
}

// FlakyTests returns the tests that failed initially but passed when rerun.
func (r *Results) FlakyTests() []FlakyTest {
	var out []FlakyTest
	for _, pkg := range r.Packages {
		for _, tc := range pkg.Cases {
			if tc.Flaky {
				out = append(out, FlakyTest{Package: pkg.Name, Case: tc, Attempts: tc.Attempts})
			}
		}
	}
	return out
}

// Flaky returns the number of flaky tests.
func (r *Results) Flaky() int {
	n := 0
	for _, pkg := range r.Packages {
		for _, tc := range pkg.Cases {
			if tc.Flaky {
				n++
			}
		}
	}
	return n
}

// Runner executes go test for the given arguments and returns parsed results.
type Runner func(dir string, args []string) (*Results, error)

// RerunFailed re-executes failed top-level tests up to attempts times and
// merges the outcome into res. Tests that eventually pass are flagged Flaky.
// baseArgs are the go test flags to reuse (without package patterns or a
// coverage profile). notify, when non-nil, receives progress messages.
func RerunFailed(dir string, baseArgs []string, res *Results, attempts int, run Runner, notify func(string)) error {
	if res == nil || res.BuildError != "" {
		return nil
	}
	for attempt := 1; attempt <= attempts; attempt++ {
		failing := res.failedTopLevel()
		if len(failing) == 0 {
			return nil
		}
		total := 0
		for _, names := range failing {
			total += len(names)
		}
		if notify != nil {
			notify(rerunMessage(total, attempt, attempts))
		}
		for _, pkg := range res.Packages {
			names := failing[pkg.Name]
			if len(names) == 0 {
				continue
			}
			quoted := make([]string, len(names))
			for i, n := range names {
				quoted[i] = regexp.QuoteMeta(n)
			}
			args := append([]string{}, baseArgs...)
			args = append(args, "-count=1", "-run", "^("+strings.Join(quoted, "|")+")$", pkg.Name)

			rr, err := run(dir, args)
			if err != nil {
				return err
			}
			if rr == nil || rr.BuildError != "" {
				continue
			}
			pkg.mergeRerun(rr, attempt+1)
		}
	}
	return nil
}

func rerunMessage(count, attempt, attempts int) string {
	noun := "tests"
	if count == 1 {
		noun = "test"
	}
	return fmt.Sprintf("Re-running %d failed %s (attempt %d/%d)", count, noun, attempt, attempts)
}

// failedTopLevel returns, per package, the distinct top-level test names that
// contain at least one failed case.
func (r *Results) failedTopLevel() map[string][]string {
	out := map[string][]string{}
	for _, pkg := range r.Packages {
		seen := map[string]bool{}
		for _, tc := range pkg.Cases {
			if tc.Action != "fail" {
				continue
			}
			top := tc.Name
			if i := strings.IndexByte(top, '/'); i >= 0 {
				top = top[:i]
			}
			if !seen[top] {
				seen[top] = true
				out[pkg.Name] = append(out[pkg.Name], top)
			}
		}
	}
	return out
}

// mergeRerun folds the outcome of a rerun into the package's failed cases.
func (p *PackageResult) mergeRerun(rr *Results, attempt int) {
	var rp *PackageResult
	for _, cand := range rr.Packages {
		if cand.Name == p.Name {
			rp = cand
			break
		}
	}
	if rp == nil {
		return
	}
	idx := make(map[string]*TestCase, len(p.Cases))
	for _, tc := range p.Cases {
		idx[tc.Name] = tc
	}
	for _, rc := range rp.Cases {
		bc := idx[rc.Name]
		if bc == nil || bc.Action != "fail" || rc.Action == "" {
			continue
		}
		if rc.Action != "fail" {
			if !strings.Contains(rc.Name, "/") {
				bc.Flaky = true
			}
			bc.FailedOutput = bc.Output
		}
		bc.Action = rc.Action
		bc.Elapsed = rc.Elapsed
		bc.Start = rc.Start
		bc.Stop = rc.Stop
		bc.Output = rc.Output
		bc.Attempts = attempt
	}
	if rp.Action == "pass" {
		for _, tc := range p.Cases {
			if tc.Action == "fail" {
				return
			}
		}
		p.Action = "pass"
	}
}
