package export

import (
	"encoding/xml"
	"fmt"
	"io"
	"strings"

	"github.com/saintedlama/goship/v2/internal/tester"
)

// JUnitExporter writes test results in JUnit XML format.
type JUnitExporter struct{}

func (JUnitExporter) Name() string         { return "junit" }
func (JUnitExporter) Filename() string     { return "junit.xml" }
func (JUnitExporter) Supports(d Data) bool { return d.Tests != nil }

func (JUnitExporter) Export(w io.Writer, data Data) error {
	suites := buildJUnitSuites(data.Tests)
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(suites); err != nil {
		return err
	}
	return enc.Flush()
}

type junitTestSuites struct {
	XMLName  xml.Name         `xml:"testsuites"`
	Tests    int              `xml:"tests,attr"`
	Failures int              `xml:"failures,attr"`
	Errors   int              `xml:"errors,attr"`
	Skipped  int              `xml:"skipped,attr"`
	Time     string           `xml:"time,attr"`
	Suites   []junitTestSuite `xml:"testsuite"`
}

type junitTestSuite struct {
	Name      string          `xml:"name,attr"`
	Tests     int             `xml:"tests,attr"`
	Failures  int             `xml:"failures,attr"`
	Errors    int             `xml:"errors,attr"`
	Skipped   int             `xml:"skipped,attr"`
	Time      string          `xml:"time,attr"`
	TestCases []junitTestCase `xml:"testcase"`
}

type junitTestCase struct {
	Classname string        `xml:"classname,attr"`
	Name      string        `xml:"name,attr"`
	Time      string        `xml:"time,attr"`
	Failure   *junitFailure `xml:"failure,omitempty"`
	Error     *junitError   `xml:"error,omitempty"`
	Skipped   *junitSkipped `xml:"skipped,omitempty"`
}

type junitFailure struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr,omitempty"`
	Body    string `xml:",chardata"`
}

type junitError struct {
	Message string `xml:"message,attr"`
	Type    string `xml:"type,attr,omitempty"`
	Body    string `xml:",chardata"`
}

type junitSkipped struct {
	Message string `xml:"message,attr,omitempty"`
}

func buildJUnitSuites(results *tester.Results) junitTestSuites {
	var out junitTestSuites
	if results == nil {
		out.Time = "0.000"
		return out
	}

	var totalElapsed float64
	for _, pkg := range results.Packages {
		suite := junitTestSuite{
			Name: pkg.Name,
			Time: fmt.Sprintf("%.3f", pkg.Elapsed),
		}
		totalElapsed += pkg.Elapsed

		for _, tc := range pkg.Cases {
			suite.Tests++
			jtc := junitTestCase{
				Classname: pkg.Name,
				Name:      tc.Name,
				Time:      fmt.Sprintf("%.3f", tc.Elapsed),
			}
			switch tc.Action {
			case "fail":
				suite.Failures++
				body := strings.TrimSpace(strings.Join(tc.Output, ""))
				jtc.Failure = &junitFailure{
					Message: fmt.Sprintf("%s failed", tc.Name),
					Type:    "fail",
					Body:    body,
				}
			case "skip":
				suite.Skipped++
				jtc.Skipped = &junitSkipped{}
			}
			suite.TestCases = append(suite.TestCases, jtc)
		}

		out.Tests += suite.Tests
		out.Failures += suite.Failures
		out.Skipped += suite.Skipped
		out.Suites = append(out.Suites, suite)
	}

	if results.BuildError != "" {
		out.Tests++
		out.Errors++
		out.Suites = append(out.Suites, junitTestSuite{
			Name:   "build",
			Tests:  1,
			Errors: 1,
			Time:   "0.000",
			TestCases: []junitTestCase{
				{
					Classname: "build",
					Name:      "go test",
					Time:      "0.000",
					Error: &junitError{
						Message: "build failed",
						Type:    "build",
						Body:    results.BuildError,
					},
				},
			},
		})
	}

	out.Time = fmt.Sprintf("%.3f", totalElapsed)
	return out
}
