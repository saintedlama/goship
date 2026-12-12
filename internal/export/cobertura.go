package export

import (
	"encoding/xml"
	"fmt"
	"io"
	"path"
	"sort"
	"time"

	"github.com/saintedlama/goship/v2/internal/coverage"
)

// CoberturaExporter writes coverage results in Cobertura XML format.
type CoberturaExporter struct{}

func (CoberturaExporter) Name() string         { return "cobertura" }
func (CoberturaExporter) Filename() string     { return "cobertura.xml" }
func (CoberturaExporter) Supports(d Data) bool { return d.Coverage != nil }

func (CoberturaExporter) Export(w io.Writer, data Data) error {
	cov := buildCobertura(data.Coverage, data.ModulePath, time.Now().Unix())
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(cov); err != nil {
		return err
	}
	return enc.Flush()
}

type coberturaCoverage struct {
	XMLName         xml.Name           `xml:"coverage"`
	LineRate        string             `xml:"line-rate,attr"`
	BranchRate      string             `xml:"branch-rate,attr"`
	LinesCovered    int                `xml:"lines-covered,attr"`
	LinesValid      int                `xml:"lines-valid,attr"`
	BranchesCovered int                `xml:"branches-covered,attr"`
	BranchesValid   int                `xml:"branches-valid,attr"`
	Complexity      string             `xml:"complexity,attr"`
	Version         string             `xml:"version,attr"`
	Timestamp       int64              `xml:"timestamp,attr"`
	Sources         coberturaSources   `xml:"sources"`
	Packages        []coberturaPackage `xml:"packages>package"`
}

type coberturaSources struct {
	Sources []string `xml:"source"`
}

type coberturaPackage struct {
	Name       string           `xml:"name,attr"`
	LineRate   string           `xml:"line-rate,attr"`
	BranchRate string           `xml:"branch-rate,attr"`
	Complexity string           `xml:"complexity,attr"`
	Classes    []coberturaClass `xml:"classes>class"`
}

type coberturaClass struct {
	Name       string          `xml:"name,attr"`
	Filename   string          `xml:"filename,attr"`
	LineRate   string          `xml:"line-rate,attr"`
	BranchRate string          `xml:"branch-rate,attr"`
	Complexity string          `xml:"complexity,attr"`
	Lines      []coberturaLine `xml:"lines>line"`
}

type coberturaLine struct {
	Number int `xml:"number,attr"`
	Hits   int `xml:"hits,attr"`
}

func buildCobertura(results *coverage.Results, modulePath string, timestamp int64) coberturaCoverage {
	out := coberturaCoverage{
		BranchRate: "0",
		Complexity: "0",
		Version:    "1.0",
		Timestamp:  timestamp,
		Sources:    coberturaSources{Sources: []string{"."}},
	}
	if results == nil {
		out.LineRate = "0.0000"
		return out
	}

	byPkg := make(map[string][]*coverage.FileCoverage)
	for _, fc := range results.Files {
		byPkg[fc.Package] = append(byPkg[fc.Package], fc)
	}

	pkgNames := make([]string, 0, len(byPkg))
	for name := range byPkg {
		pkgNames = append(pkgNames, name)
	}
	sort.Strings(pkgNames)

	totalValid, totalCovered := 0, 0
	for _, pkgName := range pkgNames {
		files := byPkg[pkgName]
		sort.Slice(files, func(i, j int) bool {
			return files[i].Name < files[j].Name
		})

		pkgValid, pkgCovered := 0, 0
		var classes []coberturaClass
		for _, fc := range files {
			rel := relativeFile(fc.Name, modulePath)
			valid := fc.LinesFound()
			hit := fc.LinesHit()
			pkgValid += valid
			pkgCovered += hit

			var lines []coberturaLine
			for _, ln := range fc.SortedLines() {
				lines = append(lines, coberturaLine{
					Number: ln,
					Hits:   fc.Lines[ln],
				})
			}

			classes = append(classes, coberturaClass{
				Name:       path.Base(rel),
				Filename:   rel,
				LineRate:   formatRate(hit, valid),
				BranchRate: "0",
				Complexity: "0",
				Lines:      lines,
			})
		}

		totalValid += pkgValid
		totalCovered += pkgCovered
		out.Packages = append(out.Packages, coberturaPackage{
			Name:       pkgName,
			LineRate:   formatRate(pkgCovered, pkgValid),
			BranchRate: "0",
			Complexity: "0",
			Classes:    classes,
		})
	}

	out.LinesValid = totalValid
	out.LinesCovered = totalCovered
	out.LineRate = formatRate(totalCovered, totalValid)
	return out
}

func formatRate(covered, valid int) string {
	if valid == 0 {
		return "0.0000"
	}
	return fmt.Sprintf("%.4f", float64(covered)/float64(valid))
}
