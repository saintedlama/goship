package check

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNormalize(t *testing.T) {
	tests := []struct {
		name    string
		in      []string
		want    []string
		wantErr string
	}{
		{"all", []string{"gofmt,vet,tidy"}, []string{"gofmt", "vet", "tidy"}, ""},
		{"spaces", []string{" gofmt, vet ", "tidy"}, []string{"gofmt", "vet", "tidy"}, ""},
		{"subset", []string{"gofmt,tidy"}, []string{"gofmt", "tidy"}, ""},
		{"none", []string{"none"}, nil, ""},
		{"none mixed", []string{"none,gofmt"}, nil, "none cannot be combined"},
		{"default alias", []string{"default"}, []string{"gofmt", "vet", "tidy"}, ""},
		{"all alias", []string{"all"}, []string{"gofmt", "vet", "tidy", "staticcheck", "deadcode"}, ""},
		{"default plus tool", []string{"default,staticcheck"}, []string{"gofmt", "vet", "tidy", "staticcheck"}, ""},
		{"all dedupes", []string{"all,gofmt,staticcheck"}, []string{"gofmt", "vet", "tidy", "staticcheck", "deadcode"}, ""},
		{"alias mixed with none", []string{"default,none"}, nil, "none cannot be combined"},
		{"staticcheck", []string{"gofmt,staticcheck"}, []string{"gofmt", "staticcheck"}, ""},
		{"deadcode", []string{"deadcode"}, []string{"deadcode"}, ""},
		{"unknown", []string{"gofmt,revive"}, nil, "unknown check"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Normalize(tc.in, nil)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("Normalize() error = %v, want containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("Normalize() error = %v", err)
			}
			if strings.Join(got, ",") != strings.Join(tc.want, ",") {
				t.Fatalf("Normalize() = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCommandResult_ExitZeroWithOutputPasses(t *testing.T) {
	result := commandResult(Tidy, "go: downloading example.com/mod v1.0.0\n", nil)
	if !result.Passed {
		t.Fatalf("commandResult() = %+v, want pass", result)
	}
}

func TestRunGofmtFailsForUnformattedFile(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "bad.go", "package m\nfunc  F() {}\n")

	results := Run(dir, []string{Gofmt}, nil)
	if len(results) != 1 || results[0].Passed {
		t.Fatalf("Run(gofmt) = %+v, want failure", results)
	}
	if !strings.Contains(results[0].Output, "bad.go") {
		t.Errorf("output = %q, want bad.go", results[0].Output)
	}
	if len(results[0].Diagnostics) != 1 {
		t.Fatalf("diagnostics = %+v, want one", results[0].Diagnostics)
	}
	if results[0].Diagnostics[0].Path != "bad.go" {
		t.Errorf("diagnostic path = %q, want bad.go", results[0].Diagnostics[0].Path)
	}
}

func TestRunVetFailsForInvalidFormat(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/m\n\ngo 1.27.1\n")
	writeFile(t, dir, "bad.go", "package m\n\nimport \"fmt\"\n\nfunc F() { fmt.Printf(\"%d\", \"x\") }\n")

	results := Run(dir, []string{Vet}, nil)
	if len(results) != 1 || results[0].Passed {
		t.Fatalf("Run(vet) = %+v, want failure", results)
	}
	if !strings.Contains(results[0].Output, "Printf") {
		t.Errorf("output = %q, want Printf diagnostic", results[0].Output)
	}
}

func TestRunTidyFailsForUnusedRequirement(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/m\n\ngo 1.27.1\n\nrequire github.com/stretchr/testify v1.12.1\n")
	writeFile(t, dir, "m.go", "package m\n")

	results := Run(dir, []string{Tidy}, nil)
	if len(results) != 1 || results[0].Passed {
		t.Fatalf("Run(tidy) = %+v, want failure", results)
	}
	if !strings.Contains(results[0].Output, "testify") {
		t.Errorf("output = %q, want go.mod diff", results[0].Output)
	}
	if len(results[0].Diagnostics) == 0 {
		t.Fatal("expected tidy diagnostics")
	}
	if results[0].Diagnostics[0].Path != "go.mod" {
		t.Errorf("diagnostic path = %q, want go.mod", results[0].Diagnostics[0].Path)
	}
}

func TestRunTidyPassesForTidyModule(t *testing.T) {
	dir := t.TempDir()
	writeFile(t, dir, "go.mod", "module example.com/m\n\ngo 1.27.1\n")
	writeFile(t, dir, "m.go", "package m\n")

	results := Run(dir, []string{Tidy}, nil)
	if len(results) != 1 || !results[0].Passed {
		t.Fatalf("Run(tidy) = %+v, want pass", results)
	}
}

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}
