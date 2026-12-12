package export

import (
	"encoding/xml"
	"io"
	"path"
	"sort"

	"github.com/saintedlama/goship/v2/internal/coverage"
)

const jacocoHeader = `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` + "\n" +
	`<!DOCTYPE report PUBLIC "-//JACOCO//DTD Report 1.1//EN" "report.dtd">` + "\n"

// JaCoCoExporter writes coverage results in JaCoCo XML format.
type JaCoCoExporter struct{}

func (JaCoCoExporter) Name() string         { return "jacoco" }
func (JaCoCoExporter) Filename() string     { return "jacoco.xml" }
func (JaCoCoExporter) Supports(d Data) bool { return d.Coverage != nil }

func (JaCoCoExporter) Export(w io.Writer, data Data) error {
	report := buildJaCoCo(data.Coverage, data.ModulePath)
	if _, err := io.WriteString(w, jacocoHeader); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(report); err != nil {
		return err
	}
	return enc.Flush()
}

type jacocoReport struct {
	XMLName  xml.Name        `xml:"report"`
	Name     string          `xml:"name,attr"`
	Packages []jacocoPackage `xml:"package"`
	Counters []jacocoCounter `xml:"counter"`
}

type jacocoPackage struct {
	Name        string             `xml:"name,attr"`
	SourceFiles []jacocoSourceFile `xml:"sourcefile"`
	Counters    []jacocoCounter    `xml:"counter"`
}

type jacocoSourceFile struct {
	Name     string          `xml:"name,attr"`
	Lines    []jacocoLine    `xml:"line"`
	Counters []jacocoCounter `xml:"counter"`
}

type jacocoLine struct {
	Nr int `xml:"nr,attr"`
	Mi int `xml:"mi,attr"`
	Ci int `xml:"ci,attr"`
	Mb int `xml:"mb,attr"`
	Cb int `xml:"cb,attr"`
}

type jacocoCounter struct {
	Type    string `xml:"type,attr"`
	Missed  int    `xml:"missed,attr"`
	Covered int    `xml:"covered,attr"`
}

func buildJaCoCo(results *coverage.Results, modulePath string) jacocoReport {
	name := modulePath
	if name == "" {
		name = "goship"
	}
	out := jacocoReport{Name: name}
	if results == nil {
		out.Counters = jacocoCounters(0, 0, 0, 0)
		return out
	}

	byPkg := make(map[string][]*coverage.FileCoverage)
	for _, fc := range results.Files {
		byPkg[fc.Package] = append(byPkg[fc.Package], fc)
	}

	pkgNames := make([]string, 0, len(byPkg))
	for pkgName := range byPkg {
		pkgNames = append(pkgNames, pkgName)
	}
	sort.Strings(pkgNames)

	totalLinesCov, totalLinesMiss := 0, 0
	totalStmtCov, totalStmtMiss := 0, 0

	for _, pkgName := range pkgNames {
		files := byPkg[pkgName]
		sort.Slice(files, func(i, j int) bool {
			return files[i].Name < files[j].Name
		})

		pkgLinesCov, pkgLinesMiss := 0, 0
		pkgStmtCov, pkgStmtMiss := 0, 0
		var srcFiles []jacocoSourceFile

		for _, fc := range files {
			linesCov := fc.LinesHit()
			linesMiss := fc.LinesFound() - linesCov
			stmtCov, stmtMiss := statementCounts(fc)

			var lines []jacocoLine
			for _, ln := range fc.SortedLines() {
				hits := fc.Lines[ln]
				mi, ci := 1, 0
				if hits > 0 {
					mi, ci = 0, 1
				}
				lines = append(lines, jacocoLine{
					Nr: ln,
					Mi: mi,
					Ci: ci,
				})
			}

			pkgLinesCov += linesCov
			pkgLinesMiss += linesMiss
			pkgStmtCov += stmtCov
			pkgStmtMiss += stmtMiss

			srcFiles = append(srcFiles, jacocoSourceFile{
				Name:     path.Base(fc.Name),
				Lines:    lines,
				Counters: jacocoCounters(stmtMiss, stmtCov, linesMiss, linesCov),
			})
		}

		totalLinesCov += pkgLinesCov
		totalLinesMiss += pkgLinesMiss
		totalStmtCov += pkgStmtCov
		totalStmtMiss += pkgStmtMiss

		out.Packages = append(out.Packages, jacocoPackage{
			Name:        relativePkg(pkgName, modulePath),
			SourceFiles: srcFiles,
			Counters:    jacocoCounters(pkgStmtMiss, pkgStmtCov, pkgLinesMiss, pkgLinesCov),
		})
	}

	out.Counters = jacocoCounters(totalStmtMiss, totalStmtCov, totalLinesMiss, totalLinesCov)
	return out
}

func relativePkg(pkgName, modulePath string) string {
	if modulePath == "" {
		return pkgName
	}
	if pkgName == modulePath {
		return "."
	}
	return relativeFile(pkgName, modulePath)
}

func statementCounts(fc *coverage.FileCoverage) (covered, missed int) {
	if fc.Statements > 0 {
		return fc.CoveredStatements, fc.Statements - fc.CoveredStatements
	}
	cov := fc.LinesHit()
	return cov, fc.LinesFound() - cov
}

func jacocoCounters(stmtMiss, stmtCov, lineMiss, lineCov int) []jacocoCounter {
	return []jacocoCounter{
		{Type: "INSTRUCTION", Missed: stmtMiss, Covered: stmtCov},
		{Type: "LINE", Missed: lineMiss, Covered: lineCov},
	}
}
