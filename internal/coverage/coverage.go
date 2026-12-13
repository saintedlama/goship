package coverage

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
)

// PackageCoverage holds statement-weighted coverage for one package.
type PackageCoverage struct {
	Name    string
	Covered int // number of covered statements
	Total   int // total number of statements
	Percent float64
}

// FileCoverage holds line-level and statement-level coverage for a single Go file.
type FileCoverage struct {
	Name              string      // file path as recorded in the profile (usually module/relpath)
	Package           string      // Go import path of the owning package
	Lines             map[int]int // 1-based line number -> execution count
	Statements        int         // total statements in this file
	CoveredStatements int         // covered statements in this file
}

// LinesFound returns the number of instrumented lines in the file.
func (f *FileCoverage) LinesFound() int {
	return len(f.Lines)
}

// LinesHit returns the number of instrumented lines executed at least once.
func (f *FileCoverage) LinesHit() int {
	hit := 0
	for _, count := range f.Lines {
		if count > 0 {
			hit++
		}
	}
	return hit
}

// LineRate returns the fraction of instrumented lines covered (0.0 to 1.0).
func (f *FileCoverage) LineRate() float64 {
	if len(f.Lines) == 0 {
		return 0
	}
	return float64(f.LinesHit()) / float64(len(f.Lines))
}

// SortedLines returns sorted 1-based line numbers present in Lines.
func (f *FileCoverage) SortedLines() []int {
	lines := make([]int, 0, len(f.Lines))
	for ln := range f.Lines {
		lines = append(lines, ln)
	}
	sort.Ints(lines)
	return lines
}

// Results holds parsed coverage for all packages, files, and the overall total.
type Results struct {
	Packages          []*PackageCoverage
	Files             []*FileCoverage
	Total             float64 // statement-weighted percentage across all packages
	RawProfile        []byte  // raw `go test -coverprofile` content
	PackageThresholds map[string]float64
	ThresholdFailures []ThresholdFailure
}

// Run parses the coverage profile at profilePath and returns structured results.
// It reads the raw profile directly, so no extra subprocess is needed.
func Run(_, profilePath string) (*Results, error) {
	f, err := os.Open(profilePath)
	if err != nil {
		return nil, fmt.Errorf("open coverage profile: %w", err)
	}
	defer f.Close()
	return ParseProfile(f)
}

// ParseProfile reads a `go test -coverprofile` file and returns structured results.
//
// Profile format:
//
//	mode: set
//	github.com/foo/bar/file.go:10.20,15.5 3 1
//
// Each block line: file:startLine.startCol,endLine.endCol numStatements count
// count > 0 means the block was executed at least once.
func ParseProfile(r io.Reader) (*Results, error) {
	pkgMap := map[string]*PackageCoverage{}
	pkgOrder := []string{}
	fileMap := map[string]*FileCoverage{}
	fileOrder := []string{}

	var raw bytes.Buffer
	scanner := bufio.NewScanner(io.TeeReader(r, &raw))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}

		// "github.com/foo/bar/file.go:10.2,12.14 3 1"
		colonIdx := strings.LastIndex(line, ":")
		if colonIdx < 0 {
			continue
		}
		filePath := line[:colonIdx]
		rest := line[colonIdx+1:]

		// rest is "startLine.startCol,endLine.endCol numStmt count"
		spaceIdx := strings.Index(rest, " ")
		if spaceIdx < 0 {
			continue
		}
		lineRange := rest[:spaceIdx]
		fields := strings.Fields(rest[spaceIdx+1:])
		if len(fields) < 2 {
			continue
		}
		numStmt, err := strconv.Atoi(fields[0])
		if err != nil || numStmt <= 0 {
			continue
		}
		count, err := strconv.Atoi(fields[1])
		if err != nil {
			continue
		}

		pkgName := path.Dir(filePath)
		if _, ok := pkgMap[pkgName]; !ok {
			pkgMap[pkgName] = &PackageCoverage{Name: pkgName}
			pkgOrder = append(pkgOrder, pkgName)
		}
		pkg := pkgMap[pkgName]
		pkg.Total += numStmt
		if count > 0 {
			pkg.Covered += numStmt
		}

		fc, ok := fileMap[filePath]
		if !ok {
			fc = &FileCoverage{
				Name:    filePath,
				Package: pkgName,
				Lines:   make(map[int]int),
			}
			fileMap[filePath] = fc
			fileOrder = append(fileOrder, filePath)
		}
		fc.Statements += numStmt
		if count > 0 {
			fc.CoveredStatements += numStmt
		}
		if startLine, endLine, ok := parseLineRange(lineRange); ok {
			for ln := startLine; ln <= endLine; ln++ {
				if prev, exists := fc.Lines[ln]; !exists || count > prev {
					fc.Lines[ln] = count
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}

	sort.Strings(pkgOrder)
	sort.Strings(fileOrder)

	results := &Results{
		RawProfile: raw.Bytes(),
	}
	allTotal, allCovered := 0, 0
	for _, name := range pkgOrder {
		pkg := pkgMap[name]
		if pkg.Total > 0 {
			pkg.Percent = float64(pkg.Covered) / float64(pkg.Total) * 100
		}
		results.Packages = append(results.Packages, pkg)
		allTotal += pkg.Total
		allCovered += pkg.Covered
	}
	for _, fp := range fileOrder {
		results.Files = append(results.Files, fileMap[fp])
	}
	if allTotal > 0 {
		results.Total = float64(allCovered) / float64(allTotal) * 100
	}
	return results, nil
}

func parseLineRange(s string) (startLine, endLine int, ok bool) {
	comma := strings.Index(s, ",")
	if comma < 0 {
		return 0, 0, false
	}
	startStr := s[:comma]
	endStr := s[comma+1:]
	if dot := strings.Index(startStr, "."); dot >= 0 {
		startStr = startStr[:dot]
	}
	if dot := strings.Index(endStr, "."); dot >= 0 {
		endStr = endStr[:dot]
	}
	sl, err1 := strconv.Atoi(startStr)
	el, err2 := strconv.Atoi(endStr)
	if err1 != nil || err2 != nil || sl <= 0 || el < sl {
		return 0, 0, false
	}
	return sl, el, true
}
