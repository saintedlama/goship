package export

import "io"

// CoverProfileExporter writes the native Go `-coverprofile` output.
type CoverProfileExporter struct{}

func (CoverProfileExporter) Name() string         { return "coverprofile" }
func (CoverProfileExporter) Filename() string     { return "coverage.out" }
func (CoverProfileExporter) Supports(d Data) bool { return d.Coverage != nil }

func (CoverProfileExporter) Export(w io.Writer, data Data) error {
	if data.Coverage == nil {
		return nil
	}
	if len(data.Coverage.RawProfile) == 0 {
		_, err := io.WriteString(w, "mode: set\n")
		return err
	}
	_, err := w.Write(data.Coverage.RawProfile)
	return err
}
