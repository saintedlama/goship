package coverage

import (
	"bufio"
	"bytes"
	"path"
	"strings"
)

// Filter removes packages matching any pattern from coverage results and
// recomputes the total from the remaining statements.
func Filter(results *Results, patterns []string) *Results {
	if results == nil || len(patterns) == 0 {
		return results
	}

	out := &Results{
		RawProfile: filterProfile(results.RawProfile, patterns),
	}
	for _, pkg := range results.Packages {
		if !matchesAny(patterns, pkg.Name) {
			out.Packages = append(out.Packages, pkg)
		}
	}
	for _, file := range results.Files {
		if !matchesAny(patterns, file.Package) {
			out.Files = append(out.Files, file)
		}
	}

	total, covered := 0, 0
	for _, pkg := range out.Packages {
		total += pkg.Total
		covered += pkg.Covered
	}
	if total > 0 {
		out.Total = float64(covered) / float64(total) * 100
	}
	return out
}

func filterProfile(raw []byte, patterns []string) []byte {
	if len(raw) == 0 {
		return raw
	}

	var out bytes.Buffer
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			out.WriteString(line)
			out.WriteByte('\n')
			continue
		}
		filePath := line
		if idx := strings.LastIndex(line, ":"); idx >= 0 {
			filePath = line[:idx]
		}
		if matchesAny(patterns, path.Dir(filePath)) {
			continue
		}
		out.WriteString(line)
		out.WriteByte('\n')
	}
	return out.Bytes()
}

func matchesAny(patterns []string, pkg string) bool {
	for _, pattern := range patterns {
		pattern = strings.TrimSpace(pattern)
		if pattern == "" {
			continue
		}
		if pattern == pkg {
			return true
		}
		if strings.HasSuffix(pattern, "/...") {
			root := strings.TrimSuffix(pattern, "/...")
			if pkg == root || strings.HasPrefix(pkg, root+"/") {
				return true
			}
		}
		if !strings.Contains(pattern, "/") && path.Base(pkg) == pattern {
			return true
		}
		if strings.HasPrefix(pattern, "*/") && strings.HasSuffix(pkg, strings.TrimPrefix(pattern, "*")) {
			return true
		}
		if ok, _ := path.Match(pattern, pkg); ok {
			return true
		}
	}
	return false
}
