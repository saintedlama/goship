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

pkg_args=()
if [[ -n "${INPUT_PACKAGES:-}" ]]; then
  IFS=',' read -ra packages <<< "${INPUT_PACKAGES}"
  for pkg in "${packages[@]}"; do
    if [[ -n "$pkg" ]]; then
      pkg_args+=(--packages "$pkg")
    fi
  done
fi

test_args=()
if [[ -n "${INPUT_TEST_ARGS:-}" ]]; then
  while IFS= read -r line; do
    line="${line%$'\r'}"
    if [[ -n "$line" ]]; then
      test_args+=("$line")
    fi
  done <<< "$INPUT_TEST_ARGS"
fi

cmd=("$bin")
if (( ${#pkg_args[@]} )); then
  cmd+=("${pkg_args[@]}")
fi
if (( ${#test_args[@]} )); then
  for arg in "${test_args[@]}"; do
    cmd+=("--gotest-arg=$arg")
  done
fi
exec "${cmd[@]}"
