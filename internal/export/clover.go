package export

import (
	"encoding/xml"
	"io"
	"path"
	"sort"
	"time"

	"github.com/saintedlama/goship/v2/internal/coverage"
)

// CloverExporter writes coverage results in Clover XML format.
type CloverExporter struct{}

func (CloverExporter) Name() string         { return "clover" }
func (CloverExporter) Filename() string     { return "clover.xml" }
func (CloverExporter) Supports(d Data) bool { return d.Coverage != nil }

func (CloverExporter) Export(w io.Writer, data Data) error {
	doc := buildClover(data.Coverage, data.ModulePath, time.Now().UnixMilli())
	if _, err := io.WriteString(w, xml.Header); err != nil {
		return err
	}
	enc := xml.NewEncoder(w)
	enc.Indent("", "  ")
	if err := enc.Encode(doc); err != nil {
		return err
	}
	return enc.Flush()
}

type cloverCoverage struct {
	XMLName   xml.Name      `xml:"coverage"`
	Generated int64         `xml:"generated,attr"`
	Clover    string        `xml:"clover,attr"`
	Project   cloverProject `xml:"project"`
}

type cloverProject struct {
	Name      string          `xml:"name,attr"`
	Timestamp int64           `xml:"timestamp,attr"`
	Metrics   cloverMetrics   `xml:"metrics"`
	Packages  []cloverPackage `xml:"package"`
}

type cloverPackage struct {
	Name    string        `xml:"name,attr"`
	Metrics cloverMetrics `xml:"metrics"`
	Files   []cloverFile  `xml:"file"`
}

type cloverFile struct {
	Name    string        `xml:"name,attr"`
	Path    string        `xml:"path,attr"`
	Metrics cloverMetrics `xml:"metrics"`
	Lines   []cloverLine  `xml:"line"`
}

type cloverLine struct {
	Num   int    `xml:"num,attr"`
	Type  string `xml:"type,attr"`
	Count int    `xml:"count,attr"`
}

type cloverMetrics struct {
	Packages            *int `xml:"packages,attr,omitempty"`
	Files               *int `xml:"files,attr,omitempty"`
	Classes             int  `xml:"classes,attr"`
	LOC                 int  `xml:"loc,attr"`
	NCLOC               int  `xml:"ncloc,attr"`
	Complexity          int  `xml:"complexity,attr"`
	Elements            int  `xml:"elements,attr"`
	CoveredElements     int  `xml:"coveredelements,attr"`
	Statements          int  `xml:"statements,attr"`
	CoveredStatements   int  `xml:"coveredstatements,attr"`
	Conditionals        int  `xml:"conditionals,attr"`
	CoveredConditionals int  `xml:"coveredconditionals,attr"`
	Methods             int  `xml:"methods,attr"`
	CoveredMethods      int  `xml:"coveredmethods,attr"`
}

func buildClover(results *coverage.Results, modulePath string, ts int64) cloverCoverage {
	name := modulePath
	if name == "" {
		name = "goship"
	}
	out := cloverCoverage{
		Generated: ts,
		Clover:    "4.4.1",
		Project: cloverProject{
			Name:      name,
			Timestamp: ts,
		},
	}
	if results == nil {
		pkgs, files := 0, 0
		out.Project.Metrics.Packages = &pkgs
		out.Project.Metrics.Files = &files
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

	totalFiles := 0
	totalLines, totalStmt, totalCoveredStmt := 0, 0, 0

	for _, pkgName := range pkgNames {
		files := byPkg[pkgName]
		sort.Slice(files, func(i, j int) bool {
			return files[i].Name < files[j].Name
		})

		pkgLines, pkgStmt, pkgCoveredStmt := 0, 0, 0
		var cFiles []cloverFile

		for _, fc := range files {
			rel := relativeFile(fc.Name, modulePath)
			valid := fc.LinesFound()
			covStmt, missStmt := statementCounts(fc)
			stmt := covStmt + missStmt

			var lines []cloverLine
			for _, ln := range fc.SortedLines() {
				lines = append(lines, cloverLine{
					Num:   ln,
					Type:  "stmt",
					Count: fc.Lines[ln],
				})
			}

			pkgLines += valid
			pkgStmt += stmt
			pkgCoveredStmt += covStmt

			cFiles = append(cFiles, cloverFile{
				Name: path.Base(rel),
				Path: rel,
				Metrics: cloverMetrics{
					LOC:               valid,
					NCLOC:             valid,
					Elements:          stmt,
					CoveredElements:   covStmt,
					Statements:        stmt,
					CoveredStatements: covStmt,
				},
				Lines: lines,
			})
		}

		numFiles := len(cFiles)
		totalFiles += numFiles
		totalLines += pkgLines
		totalStmt += pkgStmt
		totalCoveredStmt += pkgCoveredStmt

		out.Project.Packages = append(out.Project.Packages, cloverPackage{
			Name: relativePkg(pkgName, modulePath),
			Metrics: cloverMetrics{
				Files:             &numFiles,
				LOC:               pkgLines,
				NCLOC:             pkgLines,
				Elements:          pkgStmt,
				CoveredElements:   pkgCoveredStmt,
				Statements:        pkgStmt,
				CoveredStatements: pkgCoveredStmt,
			},
			Files: cFiles,
		})
	}

	numPkgs := len(out.Project.Packages)
	out.Project.Metrics = cloverMetrics{
		Packages:          &numPkgs,
		Files:             &totalFiles,
		LOC:               totalLines,
		NCLOC:             totalLines,
		Elements:          totalStmt,
		CoveredElements:   totalCoveredStmt,
		Statements:        totalStmt,
		CoveredStatements: totalCoveredStmt,
	}
	return out
}
