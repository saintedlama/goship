package export

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/saintedlama/goship/v2/internal/coverage"
	"github.com/saintedlama/goship/v2/internal/tester"
)

// DefaultDir is the default directory where exported report files are written.
const DefaultDir = "reports"

// DefaultNames lists the exporters enabled by default.
var DefaultNames = []string{"junit", "cobertura", "lcov"}

// Data holds test and coverage results available for file export.
type Data struct {
	Tests      *tester.Results
	Coverage   *coverage.Results
	ModulePath string
}

// Artifact describes a single exported report file produced by RunDetailed.
type Artifact struct {
	Name string
	Path string
}

// Exporter writes test or coverage data in a machine-readable file format.
type Exporter interface {
	Name() string
	Filename() string
	Supports(data Data) bool
	Export(w io.Writer, data Data) error
}

// Registry holds registered Exporters so additional file formats can be
// plugged in without changing caller code.
type Registry struct {
	exporters map[string]Exporter
	order     []string
}

// NewRegistry creates an Exporter Registry containing the given exporters.
func NewRegistry(exporters ...Exporter) *Registry {
	r := &Registry{exporters: make(map[string]Exporter, len(exporters))}
	for _, e := range exporters {
		r.Register(e)
	}
	return r
}

// Register adds or replaces an Exporter in the registry.
func (r *Registry) Register(e Exporter) {
	key := strings.ToLower(e.Name())
	if _, exists := r.exporters[key]; !exists {
		r.order = append(r.order, key)
	}
	r.exporters[key] = e
}

// Resolve looks up the named exporters. Passing "none" disables exports;
// passing "all" resolves every registered exporter.
func (r *Registry) Resolve(names []string) ([]Exporter, error) {
	var out []Exporter
	seen := make(map[string]bool)

	for _, raw := range names {
		for _, part := range strings.Split(raw, ",") {
			norm := strings.ToLower(strings.TrimSpace(part))
			switch norm {
			case "":
				continue
			case "none":
				if len(names) == 1 {
					return nil, nil
				}
				continue
			case "all":
				for _, key := range r.order {
					if !seen[key] {
						seen[key] = true
						out = append(out, r.exporters[key])
					}
				}
				continue
			}

			exp, ok := r.exporters[norm]
			if !ok {
				return nil, fmt.Errorf("unknown exporter %q (available: %s, all, none)", part, strings.Join(r.Names(), ", "))
			}
			if !seen[norm] {
				seen[norm] = true
				out = append(out, exp)
			}
		}
	}
	return out, nil
}

// Names returns all registered exporter names in sorted order.
func (r *Registry) Names() []string {
	names := make([]string, 0, len(r.exporters))
	for k := range r.exporters {
		names = append(names, k)
	}
	sort.Strings(names)
	return names
}

// DefaultRegistry returns a Registry preconfigured with all built-in test and
// coverage exporters.
func DefaultRegistry() *Registry {
	return NewRegistry(
		JUnitExporter{},
		OpenTestExporter{},
		CTRFExporter{},
		TAPExporter{},
		CoberturaExporter{},
		LCOVExporter{},
		CoverProfileExporter{},
		JaCoCoExporter{},
		CloverExporter{},
	)
}

// Resolve looks up exporters in DefaultRegistry.
func Resolve(names []string) ([]Exporter, error) {
	return DefaultRegistry().Resolve(names)
}

// Run executes each applicable exporter and writes its file inside dir.
// It returns the paths of files created.
func Run(dir string, exporters []Exporter, data Data) ([]string, error) {
	artifacts, err := RunDetailed(dir, exporters, data)
	paths := make([]string, len(artifacts))
	for i, a := range artifacts {
		paths[i] = a.Path
	}
	return paths, err
}

// RunDetailed executes each applicable exporter and writes its file inside dir.
// It returns the name and path of every file created.
func RunDetailed(dir string, exporters []Exporter, data Data) ([]Artifact, error) {
	var active []Exporter
	for _, e := range exporters {
		if e.Supports(data) {
			active = append(active, e)
		}
	}
	if len(active) == 0 {
		return nil, nil
	}

	if dir == "" {
		dir = DefaultDir
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("create export directory %q: %w", dir, err)
	}

	written := make([]Artifact, 0, len(active))
	for _, e := range active {
		target := filepath.Join(dir, e.Filename())
		f, err := os.Create(target)
		if err != nil {
			return written, fmt.Errorf("create export file %q: %w", target, err)
		}
		expErr := e.Export(f, data)
		closeErr := f.Close()
		if expErr != nil {
			return written, fmt.Errorf("export %s: %w", e.Name(), expErr)
		}
		if closeErr != nil {
			return written, fmt.Errorf("close export file %q: %w", target, closeErr)
		}
		written = append(written, Artifact{Name: e.Name(), Path: target})
	}
	return written, nil
}

func relativeFile(filePath, modulePath string) string {
	if modulePath != "" && strings.HasPrefix(filePath, modulePath+"/") {
		return strings.TrimPrefix(filePath, modulePath+"/")
	}
	return filePath
}
