#!/usr/bin/env bash
set -euo pipefail

os_name=""
ext=""
case "${RUNNER_OS}" in
  Linux)   os_name="linux" ;;
  macOS)   os_name="darwin" ;;
  Windows) os_name="windows"; ext=".exe" ;;
esac

arch_name=""
case "${RUNNER_ARCH}" in
  X64)   arch_name="amd64" ;;
  ARM64) arch_name="arm64" ;;
esac

bin="${RUNNER_TEMP}/goship${ext}"

verify_sha256() {
  local file="$1" expected="$2" actual=""
  if command -v sha256sum >/dev/null 2>&1; then
    actual="$(sha256sum "$file" | awk '{print $1}')"
  elif command -v shasum >/dev/null 2>&1; then
    actual="$(shasum -a 256 "$file" | awk '{print $1}')"
  else
    return 1
  fi
  [[ "$actual" == "$expected" ]]
}

resolve_release_tag() {
  local repo="$1" ref="$2"
  if [[ "$ref" =~ ^v[0-9]+\.[0-9]+\.[0-9]+ ]]; then
    echo "$ref"
    return 0
  fi
  if [[ "$ref" =~ ^v[0-9]+$ ]]; then
    local auth_header=()
    if [[ -n "${GITHUB_TOKEN:-}" ]]; then
      auth_header=(-H "Authorization: Bearer ${GITHUB_TOKEN}")
    fi
    curl -fsSL "${auth_header[@]}" "https://api.github.com/repos/${repo}/releases?per_page=20" 2>/dev/null \
      | grep -oE '"tag_name"[[:space:]]*:[[:space:]]*"[^"]+"' \
      | sed -E 's/.*"([^"]+)"$/\1/' \
      | grep -E "^${ref}\.[0-9]+\.[0-9]+$" \
      | head -n 1 || true
  fi
}

downloaded=false
if [[ -n "$os_name" && -n "$arch_name" && -n "${ACTION_REPO:-}" && -n "${ACTION_REF:-}" ]]; then
  asset="goship-${os_name}-${arch_name}${ext}"
  tag="$(resolve_release_tag "$ACTION_REPO" "$ACTION_REF")"
  if [[ -n "$tag" ]]; then
    base_url="https://github.com/${ACTION_REPO}/releases/download/${tag}"
    checksums_file="${RUNNER_TEMP}/goship-checksums.txt"
    if curl -fsSL -o "$checksums_file" "${base_url}/checksums.txt" 2>/dev/null \
      && curl -fsSL -o "$bin" "${base_url}/${asset}" 2>/dev/null; then
      expected="$(awk -v name="$asset" '$2 == name || $2 == ("*" name) { print $1; exit }' "$checksums_file")"
      if [[ -n "$expected" ]] && verify_sha256 "$bin" "$expected"; then
        chmod +x "$bin"
        downloaded=true
      else
        rm -f "$bin"
      fi
    fi
    rm -f "$checksums_file"
  fi
fi

if [[ "$downloaded" != "true" ]]; then
  if ! command -v go >/dev/null 2>&1; then
    echo "::error::Go toolchain not found on PATH. Add actions/setup-go before goship." >&2
    exit 1
  fi
  (
    cd "$ACTION_PATH"
    GOTOOLCHAIN=auto go build -trimpath -ldflags="-s -w" -o "$bin" .
  )
fi

args=()
if [[ -n "${INPUT_WORKING_DIRECTORY:-}" ]]; then
  args+=(-C "$INPUT_WORKING_DIRECTORY")
fi
if [[ -n "${INPUT_COVERAGE:-}" ]]; then
  case "${INPUT_COVERAGE}" in
    true|TRUE|True|1) args+=(--coverage) ;;
    false|FALSE|False|0) args+=(--no-coverage) ;;
    *) echo "::error::coverage must be true or false" >&2; exit 1 ;;
  esac
fi
if [[ -n "${INPUT_FORMAT:-}" ]]; then
  args+=(--format "$INPUT_FORMAT")
fi
if [[ -n "${INPUT_REPORTER:-}" ]]; then
  args+=(--reporter "$INPUT_REPORTER")
fi
if [[ -n "${INPUT_MIN_COVERAGE:-}" ]]; then
  args+=(--min-coverage "$INPUT_MIN_COVERAGE")
fi
if [[ -n "${INPUT_COVERAGE_IGNORE:-}" ]]; then
  args+=(--coverage-ignore "$INPUT_COVERAGE_IGNORE")
fi
if [[ -n "${INPUT_RERUN_FAILS:-}" ]]; then
  args+=(--rerun-fails "$INPUT_RERUN_FAILS")
fi
if [[ -n "${INPUT_SLOWEST:-}" ]]; then
  args+=(--slowest "$INPUT_SLOWEST")
fi
if [[ -n "${INPUT_CHECKS:-}" ]]; then
  args+=(--checks "$INPUT_CHECKS")
fi
if [[ -n "${INPUT_EXPORT:-}" ]]; then
  args+=(--export "$INPUT_EXPORT")
fi
if [[ -n "${INPUT_EXPORT_DIR:-}" ]]; then
  args+=(--export-dir "$INPUT_EXPORT_DIR")
fi
if [[ -n "${INPUT_PACKAGES:-}" ]]; then
  IFS=',' read -ra packages <<< "${INPUT_PACKAGES}"
  for pkg in "${packages[@]}"; do
    if [[ -n "$pkg" ]]; then
      args+=(--packages "$pkg")
    fi
  done
fi
if [[ -n "${INPUT_TEST_ARGS:-}" ]]; then
  while IFS= read -r line; do
    line="${line%$'\r'}"
    if [[ -n "$line" ]]; then
      args+=("--gotest-arg=$line")
    fi
  done <<< "$INPUT_TEST_ARGS"
fi
exec "$bin" "${args[@]}"
