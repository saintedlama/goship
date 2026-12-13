// Package config discovers and loads goship.yaml configuration files.
package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/alecthomas/kong"
	"go.yaml.in/yaml/v3"
)

var fileNames = []string{"goship.yaml", ".goship.yaml", "goship.yml", ".goship.yml"}

// Paths returns existing configuration files to load, least specific first.
// It looks in the current directory and then in the CLI working directory.
func Paths(args []string, getenv func(string) string) []string {
	cwd, err := os.Getwd()
	if err != nil {
		cwd = ""
	}
	workDir := workingDirectory(args, getenv)
	if workDir == "" {
		workDir = "."
	}
	if abs, err := filepath.Abs(workDir); err == nil {
		workDir = abs
	}

	var paths []string
	seen := map[string]bool{}
	add := func(dir string) {
		if dir == "" {
			return
		}
		if path := Find(dir); path != "" {
			clean := filepath.Clean(path)
			if !seen[clean] {
				seen[clean] = true
				paths = append(paths, clean)
			}
		}
	}
	add(cwd)
	add(workDir)
	return paths
}

// Find returns the first configuration file found in dir, or "".
func Find(dir string) string {
	for _, name := range fileNames {
		path := filepath.Join(dir, name)
		info, err := os.Stat(path)
		if err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// Loader normalizes the goship YAML schema and delegates lookup to Kong's JSON
// resolver, so configuration values behave exactly like flag defaults.
func Loader(r io.Reader) (kong.Resolver, error) {
	var raw map[string]any
	if err := yaml.NewDecoder(r).Decode(&raw); err != nil {
		return nil, err
	}
	normalized, err := normalize(raw)
	if err != nil {
		return nil, err
	}
	data, err := json.Marshal(normalized)
	if err != nil {
		return nil, err
	}
	base, err := kong.JSON(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return kong.ResolverFunc(func(ctx *kong.Context, parent *kong.Path, flag *kong.Flag) (any, error) {
		for _, env := range flag.Envs {
			if os.Getenv(env) != "" {
				return nil, nil
			}
		}
		return base.Resolve(ctx, parent, flag)
	}), nil
}

func normalize(raw map[string]any) (map[string]any, error) {
	out := make(map[string]any, len(raw))
	for key, value := range raw {
		out[canonicalKey(key)] = value
	}

	coverage, ok := asStringMap(out["coverage"])
	if !ok {
		return out, nil
	}
	delete(out, "coverage")
	aliases := map[string]string{
		"enabled":           "coverage",
		"ignore":            "coverage_ignore",
		"min":               "min_coverage",
		"min_coverage":      "min_coverage",
		"packages":          "package_threshold",
		"package_threshold": "package_threshold",
		"coverage_ignore":   "coverage_ignore",
	}
	for key, value := range coverage {
		canonical := canonicalKey(key)
		target, ok := aliases[canonical]
		if !ok {
			return nil, fmt.Errorf("unknown coverage config key %q", key)
		}
		out[target] = value
	}
	return out, nil
}

func canonicalKey(key string) string {
	return strings.ReplaceAll(key, "-", "_")
}

func asStringMap(value any) (map[string]any, bool) {
	switch typed := value.(type) {
	case map[string]any:
		return typed, true
	case map[any]any:
		out := make(map[string]any, len(typed))
		for key, value := range typed {
			name, ok := key.(string)
			if !ok {
				return nil, false
			}
			out[name] = value
		}
		return out, true
	default:
		return nil, false
	}
}

func workingDirectory(args []string, getenv func(string) string) string {
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		switch {
		case arg == "-C" || arg == "--dir" || arg == "--working-directory":
			if i+1 < len(args) {
				return args[i+1]
			}
		case strings.HasPrefix(arg, "-C="):
			return strings.TrimPrefix(arg, "-C=")
		case strings.HasPrefix(arg, "--dir="):
			return strings.TrimPrefix(arg, "--dir=")
		case strings.HasPrefix(arg, "--working-directory="):
			return strings.TrimPrefix(arg, "--working-directory=")
		}
	}
	if value := getenv("WORKING_DIRECTORY"); value != "" {
		return value
	}
	return "."
}
