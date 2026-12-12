package main

import (
	"reflect"
	"strings"
	"testing"
)

func TestSplitArgs(t *testing.T) {
	tests := []struct {
		name       string
		args       []string
		wantGoShip []string
		wantTest   []string
		wantRaw    bool
		wantErr    string
	}{
		{
			name:       "gotest bool flag",
			args:       []string{"--gotest-race", "--min-coverage", "80"},
			wantGoShip: []string{"--min-coverage", "80"},
			wantTest:   []string{"-race"},
		},
		{
			name:       "gotest value flag",
			args:       []string{"--gotest-run=TestFoo", "--packages", "./..."},
			wantGoShip: []string{"--packages", "./..."},
			wantTest:   []string{"-run=TestFoo"},
		},
		{
			name:       "gotest raw arg",
			args:       []string{"--gotest-arg=-run=Test A", "--packages", "./..."},
			wantGoShip: []string{"--packages", "./..."},
			wantTest:   []string{"-run=Test A"},
		},
		{
			name:       "gotest flags interleaved with goship flags",
			args:       []string{"--gotest-race", "--min-coverage", "80", "--gotest-count=1"},
			wantGoShip: []string{"--min-coverage", "80"},
			wantTest:   []string{"-race", "-count=1"},
		},
		{
			name:       "legacy raw separator",
			args:       []string{"--packages", "./pkg", "--", "-race", "./..."},
			wantGoShip: []string{"--packages", "./pkg"},
			wantTest:   []string{"-race", "./..."},
			wantRaw:    true,
		},
		{
			name: "empty separator keeps defaults",
			args: []string{"--"},
		},
		{
			name:    "empty gotest prefix",
			args:    []string{"--gotest-"},
			wantErr: "--gotest- requires a flag name",
		},
		{
			name:    "json is reserved",
			args:    []string{"--gotest-json"},
			wantErr: "-json is managed by goship",
		},
		{
			name:    "coverprofile is reserved",
			args:    []string{"--gotest-coverprofile=user.out"},
			wantErr: "-coverprofile is managed by goship",
		},
		{
			name:     "reserved flags after args are test binary flags",
			args:     []string{"--gotest-args", "--gotest-arg=-json"},
			wantTest: []string{"-args", "-json"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotGoShip, gotTest, gotRaw, err := splitArgs(tc.args)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("splitArgs() error = %v, want containing %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("splitArgs() error = %v", err)
			}
			if !reflect.DeepEqual(gotGoShip, tc.wantGoShip) {
				t.Errorf("goship args = %v, want %v", gotGoShip, tc.wantGoShip)
			}
			if !reflect.DeepEqual(gotTest, tc.wantTest) {
				t.Errorf("go test args = %v, want %v", gotTest, tc.wantTest)
			}
			if gotRaw != tc.wantRaw {
				t.Errorf("raw = %v, want %v", gotRaw, tc.wantRaw)
			}
		})
	}
}

func TestNormalizePackages(t *testing.T) {
	got := normalizePackages([]string{"./a, ./b", " ./c ", ""})
	want := []string{"./a", "./b", "./c"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("normalizePackages() = %v, want %v", got, want)
	}
}
