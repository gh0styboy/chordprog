#!/usr/bin/env bash
set -euo pipefail

APP_ID="${1:-com.example.chordprog}"

if [[ ! "$APP_ID" =~ ^[A-Za-z][A-Za-z0-9_]*(\.[A-Za-z][A-Za-z0-9_]*)+$ ]]; then
  echo "Error: app ID must be a reverse-domain name, e.g. org.example.chordprog" >&2
  exit 1
fi

if [[ ! -f go.mod ]]; then
  echo "Error: run this script from the project directory containing go.mod." >&2
  exit 1
fi

export ANDROID_HOME="${ANDROID_HOME:-${ANDROID_SDK_ROOT:-$HOME/Android/Sdk}}"
export ANDROID_SDK_ROOT="$ANDROID_HOME"
export PATH="$ANDROID_HOME/cmdline-tools/latest/bin:$ANDROID_HOME/platform-tools:$PATH"

# Prefer a valid NDK path already configured in the environment.
NDK=""
for candidate in "${ANDROID_NDK_HOME:-}" "${ANDROID_NDK_ROOT:-}"; do
  if [[ -n "$candidate" && -f "$candidate/source.properties" ]]; then
    NDK="$candidate"
    break
  fi
done

# Otherwise, choose the highest-version side-by-side NDK in the SDK.
if [[ -z "$NDK" && -d "$ANDROID_HOME/ndk" ]]; then
  mapfile -t NDK_DIRS < <(
    find "$ANDROID_HOME/ndk" -mindepth 1 -maxdepth 1 -type d \
      -exec test -f '{}/source.properties' ';' -print |
      sort -V
  )
  if (( ${#NDK_DIRS[@]} > 0 )); then
    NDK="${NDK_DIRS[-1]}"
  fi
fi

# Fall back to an older, non-versioned SDK layout if present.
if [[ -z "$NDK" && -f "$ANDROID_HOME/ndk-bundle/source.properties" ]]; then
  NDK="$ANDROID_HOME/ndk-bundle"
fi

if [[ -z "$NDK" ]]; then
  echo "Error: no installed Android NDK found under $ANDROID_HOME." >&2
  exit 1
fi

export ANDROID_NDK_HOME="$NDK"
export ANDROID_NDK_ROOT="$NDK"

if ! command -v go >/dev/null 2>&1; then
  echo "Error: Go is not installed or not on PATH." >&2
  exit 1
fi

GOBIN="$(go env GOBIN)"
if [[ -z "$GOBIN" ]]; then
  GOBIN="$(go env GOPATH)/bin"
fi
export PATH="$GOBIN:$PATH"

if ! command -v fyne >/dev/null 2>&1; then
  echo "Error: Fyne CLI not found. Install it with:" >&2
  echo "  go install fyne.io/tools/cmd/fyne@latest" >&2
  exit 1
fi

echo "Project:   $(pwd)"
echo "App ID:    $APP_ID"
echo "SDK:       $ANDROID_HOME"
echo "NDK:       $ANDROID_NDK_HOME"
echo "Building Android APK..."

fyne package -os android -app-id "$APP_ID"

echo "Build finished. APK files in the project:"
find . -maxdepth 2 -type f -name '*.apk' -print

