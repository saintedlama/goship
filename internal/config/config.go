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

	"github.com/saintedlama/goship/v2/internal/check"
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

// LoadChecks parses check tool configuration from the given files. Later files
// override earlier ones, matching Kong's configuration precedence.
func LoadChecks(paths []string) (map[string]check.Tool, error) {
	tools := map[string]check.Tool{}
	for _, path := range paths {
		raw, err := readYAML(path)
		if err != nil {
			return nil, err
		}
		checksValue, ok := raw["checks"]
		if !ok {
			continue
		}
		_, fileTools, disabled, err := parseChecks(checksValue)
		if err != nil {
			return nil, err
		}
		for name, tool := range fileTools {
			tools[name] = tool
		}
		for name := range disabled {
			delete(tools, name)
		}
	}
	if len(tools) == 0 {
		return nil, nil
	}
	return tools, nil
}

func readYAML(path string) (map[string]any, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()

	var raw map[string]any
	if err := yaml.NewDecoder(f).Decode(&raw); err != nil {
		return nil, err
	}
	if raw == nil {
		raw = map[string]any{}
	}
	return raw, nil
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

	if rawChecks, ok := out["checks"]; ok {
		names, _, _, err := parseChecks(rawChecks)
		if err != nil {
			return nil, err
		}
		if names == nil {
			names = []string{}
		}
		out["checks"] = names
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

var checkOrder = []string{check.Gofmt, check.Vet, check.Tidy, check.Staticcheck, check.Deadcode, check.Default, check.All}

func parseChecks(value any) ([]string, map[string]check.Tool, map[string]bool, error) {
	switch typed := value.(type) {
	case nil:
		return nil, nil, nil, nil
	case string:
		return splitCheckNames(typed), nil, nil, nil
	case []string:
		return trimCheckNames(typed), nil, nil, nil
	case []any:
		names := make([]string, 0, len(typed))
		for _, item := range typed {
			name, ok := item.(string)
			if !ok {
				return nil, nil, nil, fmt.Errorf("checks must contain only names")
			}
			names = append(names, name)
		}
		return trimCheckNames(names), nil, nil, nil
	case map[string]any:
		return parseCheckMap(typed)
	case map[any]any:
		converted, ok := asStringMap(typed)
		if !ok {
			return nil, nil, nil, fmt.Errorf("checks must be a list or mapping")
		}
		return parseCheckMap(converted)
	default:
		return nil, nil, nil, fmt.Errorf("checks must be a list or mapping")
	}
}

func parseCheckMap(values map[string]any) ([]string, map[string]check.Tool, map[string]bool, error) {
	tools := map[string]check.Tool{}
	disabled := map[string]bool{}
	known := map[string]bool{}
	for _, name := range checkOrder {
		known[name] = true
	}
	for name := range values {
		if !known[name] {
			return nil, nil, nil, fmt.Errorf("unknown check %q (available: %s)", name, strings.Join(checkOrder, ", "))
		}
	}

	var names []string
	for _, name := range checkOrder {
		value, ok := values[name]
		if !ok {
			continue
		}
		switch typed := value.(type) {
		case nil:
			names = append(names, name)
		case bool:
			if typed {
				names = append(names, name)
			} else {
				disabled[name] = true
			}
		case string:
			if name != check.Staticcheck && name != check.Deadcode {
				return nil, nil, nil, fmt.Errorf("check %q does not accept options", name)
			}
			names = append(names, name)
			tools[name] = check.Tool{Version: typed}
		case map[string]any:
			if name != check.Staticcheck && name != check.Deadcode {
				if len(typed) > 0 {
					return nil, nil, nil, fmt.Errorf("check %q does not accept options", name)
				}
				names = append(names, name)
				continue
			}
			tool, err := parseTool(name, typed)
			if err != nil {
				return nil, nil, nil, err
			}
			names = append(names, name)
			tools[name] = tool
		case map[any]any:
			converted, ok := asStringMap(typed)
			if !ok {
				return nil, nil, nil, fmt.Errorf("check %q options must be a mapping", name)
			}
			if name != check.Staticcheck && name != check.Deadcode {
				if len(converted) > 0 {
					return nil, nil, nil, fmt.Errorf("check %q does not accept options", name)
				}
				names = append(names, name)
				continue
			}
			tool, err := parseTool(name, converted)
			if err != nil {
				return nil, nil, nil, err
			}
			names = append(names, name)
			tools[name] = tool
		default:
			return nil, nil, nil, fmt.Errorf("check %q has invalid options", name)
		}
	}
	if len(tools) == 0 {
		tools = nil
	}
	if len(disabled) == 0 {
		disabled = nil
	}
	return names, tools, disabled, nil
}

func parseTool(name string, values map[string]any) (check.Tool, error) {
	var tool check.Tool
	for key, value := range values {
		switch canonicalKey(key) {
		case "version":
			text, ok := value.(string)
			if !ok {
				return tool, fmt.Errorf("check %q version must be a string", name)
			}
			tool.Version = text
		case "args":
			args, err := toStrings(value)
			if err != nil {
				return tool, fmt.Errorf("check %q args: %w", name, err)
			}
			tool.Args = args
		case "packages":
			packages, err := toStrings(value)
			if err != nil {
				return tool, fmt.Errorf("check %q packages: %w", name, err)
			}
			tool.Packages = packages
		default:
			return tool, fmt.Errorf("unknown %s option %q", name, key)
		}
	}
	return tool, nil
}

func toStrings(value any) ([]string, error) {
	switch typed := value.(type) {
	case string:
		return []string{typed}, nil
	case []string:
		return typed, nil
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			text, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("must contain only strings")
			}
			out = append(out, text)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("must be a string or list of strings")
	}
}

func splitCheckNames(value string) []string {
	return trimCheckNames(strings.Split(value, ","))
}

func trimCheckNames(values []string) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		if name := strings.TrimSpace(value); name != "" {
			out = append(out, name)
		}
	}
	return out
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
