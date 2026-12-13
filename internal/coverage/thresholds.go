package coverage

import (
	"fmt"
	"sort"
)

// ThresholdFailure describes a package coverage result below its configured
// minimum, or a threshold pattern that matched no package.
type ThresholdFailure struct {
	Pattern string
	Package string
	Percent float64
	Minimum float64
	Missing bool
}

// Message renders a human-readable threshold failure.
func (f ThresholdFailure) Message() string {
	if f.Missing {
		return fmt.Sprintf("no coverage data matched package pattern %q", f.Pattern)
	}
	return fmt.Sprintf("%s: %.1f%% < %.1f%% minimum", f.Package, f.Percent, f.Minimum)
}

// CheckThresholds returns package coverage failures for the configured
// patterns. Patterns support the same matching rules as coverage ignores.
func CheckThresholds(results *Results, thresholds map[string]float64) []ThresholdFailure {
	if results == nil || len(thresholds) == 0 {
		return nil
	}

	patterns := make([]string, 0, len(thresholds))
	for pattern := range thresholds {
		patterns = append(patterns, pattern)
	}
	sort.Strings(patterns)

	var failures []ThresholdFailure
	for _, pattern := range patterns {
		minimum := thresholds[pattern]
		matched := false
		for _, pkg := range results.Packages {
			if !matchesAny([]string{pattern}, pkg.Name) {
				continue
			}
			matched = true
			if pkg.Percent < minimum {
				failures = append(failures, ThresholdFailure{
					Pattern: pattern,
					Package: pkg.Name,
					Percent: pkg.Percent,
					Minimum: minimum,
				})
			}
		}
		if !matched {
			failures = append(failures, ThresholdFailure{Pattern: pattern, Minimum: minimum, Missing: true})
		}
	}

	sort.Slice(failures, func(i, j int) bool {
		if failures[i].Pattern != failures[j].Pattern {
			return failures[i].Pattern < failures[j].Pattern
		}
		return failures[i].Package < failures[j].Package
	})
	return failures
}

// ApplyThresholds stores the configured thresholds and recomputes failures.
func (r *Results) ApplyThresholds(thresholds map[string]float64) {
	if r == nil {
		return
	}
	r.PackageThresholds = thresholds
	r.ThresholdFailures = CheckThresholds(r, thresholds)
}
