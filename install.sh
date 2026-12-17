#!/usr/bin/env bash
set -Eeuo pipefail

APP_NAME="ChordProg"
APP_ID="chordprog"
PROJECT_DIR="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"

BIN_DIR="${HOME}/.local/bin"
DATA_HOME="${XDG_DATA_HOME:-${HOME}/.local/share}"
APP_DIR="${DATA_HOME}/applications"
ICON_DIR="${DATA_HOME}/icons/hicolor/256x256/apps"

INSTALL_PATH="${BIN_DIR}/${APP_ID}"
DESKTOP_PATH="${APP_DIR}/${APP_ID}.desktop"
ICON_PATH="${ICON_DIR}/${APP_ID}.png"
PREBUILT_PATH="${PROJECT_DIR}/${APP_ID}"

NO_REBUILD=false

usage() {
    cat <<EOF
Usage: $(basename "$0") [OPTION]

Build and install ChordProg for the current user, including its desktop menu entry
and app icon.

Options:
  --no-rebuild  Skip compilation and install the existing executable:
                ${PREBUILT_PATH}
  --help        Show this help and exit.
EOF
}

fail() {
    printf 'Error: %s\n' "$*" >&2
    exit 1
}

for arg in "$@"; do
    case "$arg" in
        --no-rebuild)
            NO_REBUILD=true
            ;;
        --help|-h)
            usage
            exit 0
            ;;
        *)
            fail "Unknown option: $arg (try --help)"
            ;;
    esac
done

[[ "$(uname -s)" == "Linux" ]] || fail "This installer is for Linux."
[[ -f "${PROJECT_DIR}/assets/chordprog.png" ]] || fail "App icon not found: assets/chordprog.png"

mkdir -p "$BIN_DIR" "$APP_DIR" "$ICON_DIR"

if [[ "$NO_REBUILD" == true ]]; then
    [[ -x "$PREBUILT_PATH" ]] || fail "Executable not found at ${PREBUILT_PATH}; run 'go build -o chordprog .' first."
    printf 'Installing prebuilt executable %s...\n' "$PREBUILT_PATH"
    install -m 0755 "$PREBUILT_PATH" "${INSTALL_PATH}.new"
else
    command -v go >/dev/null 2>&1 || fail "Go is required to build ChordProg."
    [[ -f "${PROJECT_DIR}/go.mod" ]] || fail "go.mod not found; run this script from the project."
    [[ -f "${PROJECT_DIR}/assets/pixel.otf" ]] || fail "Required font not found: assets/pixel.otf"

    printf 'Building %s...\n' "$APP_NAME"
    (
        cd "$PROJECT_DIR"
        go build -trimpath -o "${INSTALL_PATH}.new" .
    )
    chmod 0755 "${INSTALL_PATH}.new"
fi

mv -f "${INSTALL_PATH}.new" "$INSTALL_PATH"
install -m 0644 "${PROJECT_DIR}/assets/chordprog.png" "$ICON_PATH"

escape_desktop_exec() {
    local value=$1
    value=${value//\\/\\\\}
    value=${value//\"/\\\"}
    printf '%s' "$value"
}

EXEC_PATH="$(escape_desktop_exec "$INSTALL_PATH")"

cat > "${DESKTOP_PATH}.new" <<EOF
[Desktop Entry]
Version=1.0
Type=Application
Name=${APP_NAME}
Comment=Generate, play, and export chord progressions
Exec="${EXEC_PATH}"
Icon=${ICON_PATH}
Terminal=false
Categories=Audio;AudioVideo;Music;
StartupNotify=true
EOF

chmod 0644 "${DESKTOP_PATH}.new"
mv -f "${DESKTOP_PATH}.new" "$DESKTOP_PATH"

printf '\nInstalled successfully.\n'
printf '  App:     %s\n' "$INSTALL_PATH"
printf '  Icon:    %s\n' "$ICON_PATH"
printf '  Menu:    %s\n' "$DESKTOP_PATH"

