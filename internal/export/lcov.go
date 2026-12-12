package export

import (
	"fmt"
	"io"
	"sort"

	"github.com/saintedlama/goship/v2/internal/coverage"
)

// LCOVExporter writes coverage results in LCOV tracefile format.
type LCOVExporter struct{}

func (LCOVExporter) Name() string         { return "lcov" }
func (LCOVExporter) Filename() string     { return "lcov.info" }
func (LCOVExporter) Supports(d Data) bool { return d.Coverage != nil }

func (LCOVExporter) Export(w io.Writer, data Data) error {
	if data.Coverage == nil {
		return nil
	}

	files := make([]*coverage.FileCoverage, len(data.Coverage.Files))
	copy(files, data.Coverage.Files)
	sort.Slice(files, func(i, j int) bool {
		return relativeFile(files[i].Name, data.ModulePath) < relativeFile(files[j].Name, data.ModulePath)
	})

	for _, fc := range files {
		sf := relativeFile(fc.Name, data.ModulePath)
		if _, err := fmt.Fprintf(w, "TN:\nSF:%s\n", sf); err != nil {
			return err
		}
		for _, ln := range fc.SortedLines() {
			if _, err := fmt.Fprintf(w, "DA:%d,%d\n", ln, fc.Lines[ln]); err != nil {
				return err
			}
		}
		if _, err := fmt.Fprintf(w, "LF:%d\nLH:%d\nend_of_record\n", fc.LinesFound(), fc.LinesHit()); err != nil {
			return err
		}
	}
	return nil
}
