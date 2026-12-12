package report

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"
)

// GitLabReporter renders terminal-style output wrapped in collapsible GitLab CI
// job log sections and prints a stable "Total statement coverage: N%" line that
// can be picked up by the job's `coverage:` regular expression.
type GitLabReporter struct {
	Capabilities Capabilities
	Out          io.Writer
	Now          func() time.Time
}

func gitlabProvider() Provider {
	newReporter := func(env Env) Reporter {
		return &GitLabReporter{
			Capabilities: Capabilities{Color: supportsColor(env)},
			Out:          env.stdout(),
			Now:          time.Now,
		}
	}
	return Provider{
		Name: "gitlab",
		Detect: func(env Env) (Reporter, bool) {
			if !strings.EqualFold(env.env("GITLAB_CI"), "true") {
				return nil, false
			}
			return newReporter(env), true
		},
		New: newReporter,
	}
}

func (g *GitLabReporter) Name() string { return "gitlab" }

func (g *GitLabReporter) Report(data Data) error {
	out := g.Out
	if out == nil {
		out = os.Stdout
	}
	_, err := fmt.Fprint(out, g.render(data))
	return err
}

func (g *GitLabReporter) render(data Data) string {
	term := &TerminalReporter{Capabilities: g.Capabilities}
	now := time.Now
	if g.Now != nil {
		now = g.Now
	}

	var b strings.Builder

	if len(data.Checks) > 0 {
		var body strings.Builder
		term.renderChecks(&body, data.Checks)
		failed := checksFailed(data.Checks)
		title := "Checks: passed"
		if failed {
			title = "Checks: failed"
		}
		writeSection(&b, now(), "goship_checks", title, !failed, body.String())
	}

	if data.Tests != nil {
		var body strings.Builder
		term.renderTests(&body, data.Tests, data.Streamed, data.Slowest)
		failed := data.Tests.HasFailures() || data.Tests.BuildError != ""
		title := "Tests"
		if data.Tests.BuildError == "" {
			title += ": " + summaryCounts(data.Tests)
		} else {
			title += ": build failed"
		}
		writeSection(&b, now(), "goship_tests", title, !failed, body.String())
	}

	if data.Coverage != nil {
		var body strings.Builder
		term.renderCoverage(&body, data.Coverage, data.MinCoverage)
		title := fmt.Sprintf("Statement Coverage: %.1f%%", data.Coverage.Total)
		_, gateOK := coverageGate(data)
		writeSection(&b, now(), "goship_coverage", title, gateOK, body.String())
		fmt.Fprintf(&b, "Total statement coverage: %.1f%%\n", data.Coverage.Total)
	}

	var footer strings.Builder
	term.renderFooter(&footer, data)
	b.WriteString(footer.String())
	return b.String()
}

// writeSection writes a GitLab collapsible job log section.
// See https://docs.gitlab.com/ci/jobs/job_logs/#custom-collapsible-sections.
func writeSection(b *strings.Builder, ts time.Time, id, title string, collapsed bool, body string) {
	unix := ts.Unix()
	fmt.Fprintf(b, "\x1b[0Ksection_start:%d:%s[collapsed=%t]\r\x1b[0K%s\n", unix, id, collapsed, title)
	b.WriteString(body)
	if !strings.HasSuffix(body, "\n") {
		b.WriteString("\n")
	}
	fmt.Fprintf(b, "\x1b[0Ksection_end:%d:%s\r\x1b[0K\n", unix, id)
}
