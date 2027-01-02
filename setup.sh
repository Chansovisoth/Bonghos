#!/usr/bin/env bash
#
# Bonghos — guided install, build, update, repair and uninstall entrypoint.
#
#   https://github.com/Chansovisoth/Bonghos
#
# Normal users only ever need this script. Development commands live in
# source/Makefile. See Tutorial.txt for setup and maintenance.
#
# This script never installs Docker, never runs Bonghos or games as root,
# never touches firewall/router/tunnel configuration, and never destroys local
# Git work.

set -Eeuo pipefail

# ---------------------------------------------------------------------------
# Paths — resolved from this script's own location, never the caller's cwd.
# ---------------------------------------------------------------------------
PROJECT_ROOT="$(cd -- "$(dirname -- "${BASH_SOURCE[0]}")" && pwd)"
SOURCE_DIR="$PROJECT_ROOT/source"
OFFICIAL_REPO="https://github.com/Chansovisoth/Bonghos"

BONGHOS_VERSION="0.3.1-rc.10"

# Some minimal environments (containers, cron) do not export USER.
USER="${USER:-$(id -un)}"
MIN_GO_MINOR=22          # bootstrap Go with automatic toolchain selection
MIN_DISK_MB=1024

# ---------------------------------------------------------------------------
# Output helpers
# ---------------------------------------------------------------------------
if [ -t 1 ] && [ -z "${NO_COLOR:-}" ]; then
  C_RESET=$'\033[0m'; C_BOLD=$'\033[1m'; C_DIM=$'\033[2m'
  C_RED=$'\033[31m'; C_GREEN=$'\033[32m'; C_YELLOW=$'\033[33m'; C_BLUE=$'\033[34m'
else
  C_RESET=""; C_BOLD=""; C_DIM=""; C_RED=""; C_GREEN=""; C_YELLOW=""; C_BLUE=""
fi

say()   { printf '%s\n' "$*"; }
info()  { printf '%s\n' "${C_BLUE}::${C_RESET} $*"; }
ok()    { printf '%s\n' "${C_GREEN}[ok]${C_RESET} $*"; }
warn()  { printf '%s\n' "${C_YELLOW}[warn]${C_RESET} $*" >&2; }
err()   { printf '%s\n' "${C_RED}[error]${C_RESET} $*" >&2; }
head1() { printf '\n%s\n' "${C_BOLD}$*${C_RESET}"; }
die()   { err "$*"; exit 1; }

# Temporary workspace, always cleaned.
TMP_ROOT=""
declare -a resume_on_failure=()
UPDATE_JOURNAL_HOME=""
UPDATE_BINARY_REPLACED=0
cleanup() {
  local rc=$?
  # A failed update that never replaced the binary needs no journal;
  # a hard kill leaves it behind for recover-update, as intended.
  if (( rc != 0 )) && [ -n "$UPDATE_JOURNAL_HOME" ] && [ "$UPDATE_BINARY_REPLACED" = 0 ]; then
    rm -f "$UPDATE_JOURNAL_HOME/system/runtime/update-journal.json"
  fi
  if (( rc != 0 && ${#resume_on_failure[@]} )); then
    flock -u 9 || true
    systemctl --user start "${resume_on_failure[@]}" || warn "Check previously running services."
  fi
  [ -n "$TMP_ROOT" ] && [ -d "$TMP_ROOT" ] && rm -rf "$TMP_ROOT"
  return $rc
}
trap cleanup EXIT
trap 'err "interrupted"; exit 130' INT TERM

mktemp_root() {
  TMP_ROOT="$(mktemp -d "${TMPDIR:-/tmp}/bonghos-build.XXXXXXXX")"
}

confirm() { # confirm "question" [default:Y|N]
  local q="$1" def="${2:-Y}" ans prompt
  if [ "${ASSUME_YES:-0}" = "1" ]; then return 0; fi
  case "$def" in Y) prompt="[Y/n]";; *) prompt="[y/N]";; esac
  read -r -p "$q $prompt: " ans || true
  ans="${ans:-$def}"
  case "$ans" in [Yy]*) return 0;; *) return 1;; esac
}

ask() { # ask "question" "default" -> echoes answer
  local q="$1" def="$2" ans
  if [ "${ASSUME_YES:-0}" = "1" ]; then printf '%s' "$def"; return; fi
  read -r -p "$q [$def]: " ans || true
  printf '%s' "${ans:-$def}"
}

have() { command -v "$1" >/dev/null 2>&1; }

# version_lt A B: true when semver A is older than B. A prerelease is
# older than its release (0.3.1-rc.3 < 0.3.1); build metadata is ignored.
version_lt() {
  local a="${1#v}" b="${2#v}" a_core a_pre b_core b_pre
  a="${a%%+*}"; b="${b%%+*}"
  a_core="${a%%-*}"; b_core="${b%%-*}"
  if [ "$a" = "$a_core" ]; then a_pre=""; else a_pre="${a#*-}"; fi
  if [ "$b" = "$b_core" ]; then b_pre=""; else b_pre="${b#*-}"; fi
  local -a av bv ap bp
  IFS=. read -r -a av <<< "$a_core"
  IFS=. read -r -a bv <<< "$b_core"
  local i x y
  for i in 0 1 2; do
    x="${av[i]:-0}"; y="${bv[i]:-0}"
    if ((10#$x < 10#$y)); then return 0; fi
    if ((10#$x > 10#$y)); then return 1; fi
  done
  if [ -z "$a_pre" ] && [ -n "$b_pre" ]; then return 1; fi
  if [ -n "$a_pre" ] && [ -z "$b_pre" ]; then return 0; fi
  if [ -z "$a_pre" ]; then return 1; fi
  IFS=. read -r -a ap <<< "$a_pre"
  IFS=. read -r -a bp <<< "$b_pre"
  for ((i = 0; i < ${#ap[@]} && i < ${#bp[@]}; i++)); do
    x="${ap[i]}"; y="${bp[i]}"
    [ "$x" = "$y" ] && continue
    if [[ "$x" =~ ^[0-9]+$ && "$y" =~ ^[0-9]+$ ]]; then
      if ((10#$x < 10#$y)); then return 0; else return 1; fi
    fi
    if [[ "$x" =~ ^[0-9]+$ ]]; then return 0; fi
    if [[ "$y" =~ ^[0-9]+$ ]]; then return 1; fi
    if [[ "$x" < "$y" ]]; then return 0; else return 1; fi
  done
  (( ${#ap[@]} < ${#bp[@]} ))
}

# ---------------------------------------------------------------------------
# Option parsing (order-flexible)
# ---------------------------------------------------------------------------
MODE="install"
DO_PULL=0
BONGHOS_HOME_ARG=""
ASSUME_YES=0

usage() {
  cat <<EOF
${C_BOLD}Bonghos $BONGHOS_VERSION setup${C_RESET} — $OFFICIAL_REPO

Run ./setup.sh as a regular Linux user for guided installation.
Have an authenticator app ready for your Owner account.

  ./setup.sh --update         Install the version in this source folder
  ./setup.sh --update --pull  Fast-forward a clean tracking branch, then update
  ./setup.sh --repair         Check paths and repair user services
  ./setup.sh --uninstall      Remove services and executable, keep data
  ./setup.sh --dev            Check dependencies and run tests
  ./setup.sh --build          Test and build without installing
  ./setup.sh --help           Show this help

  --home DIR   Set the data directory (default \$HOME/bonghos)
  --yes        Answer yes to installer confirmations, including removal.
               Account setup still requires input.

For a release tag or archive, run --update from the new source folder.
EOF
}

set_mode() {
  if [ "$MODE" != "install" ] && [ "$MODE" != "$1" ]; then
    die "conflicting options: --$MODE and --$1 cannot be combined"
  fi
  MODE="$1"
}

while [ $# -gt 0 ]; do
  case "$1" in
    --dev)       set_mode dev ;;
    --build)     set_mode build ;;
    --update)    set_mode update ;;
    --repair)    set_mode repair ;;
    --uninstall) set_mode uninstall ;;
    --pull)      DO_PULL=1 ;;
    --yes|-y)    ASSUME_YES=1 ;;
    --home)      shift; [ $# -gt 0 ] || die "--home requires a directory"; BONGHOS_HOME_ARG="$1" ;;
    --home=*)    BONGHOS_HOME_ARG="${1#--home=}" ;;
    --help|-h)   usage; exit 0 ;;
    *)           err "unknown option: $1"; say ""; usage; exit 2 ;;
  esac
  shift
done

if [ "$DO_PULL" = "1" ] && [ "$MODE" != "update" ]; then
  die "--pull is only valid together with --update (try: ./setup.sh --update --pull)"
fi

# Resolve BONGHOS_HOME: --home, then env, then default.
if [ -n "$BONGHOS_HOME_ARG" ]; then
  BONGHOS_HOME="$BONGHOS_HOME_ARG"
elif [ -n "${BONGHOS_HOME:-}" ]; then
  BONGHOS_HOME="$BONGHOS_HOME"
else
  BONGHOS_HOME="$HOME/bonghos"
fi
# Expand ~ and make absolute without requiring existence.
BONGHOS_HOME="${BONGHOS_HOME/#\~/$HOME}"
case "$BONGHOS_HOME" in /*) ;; *) BONGHOS_HOME="$PWD/$BONGHOS_HOME" ;; esac

BIN_DIR="$BONGHOS_HOME/system/bin"
BIN_PATH="$BIN_DIR/bonghos"
USER_BIN_DIR="$HOME/.local/bin"
COMMAND_PATH="$USER_BIN_DIR/bonghos"

# ---------------------------------------------------------------------------
# Environment checks
# ---------------------------------------------------------------------------
refuse_root() {
  if [ "$(id -u)" = "0" ]; then
    # Escape hatch for CI and container images that have no non-root user.
    # Use a regular Linux account on a live host.
    if [ "${BONGHOS_ALLOW_ROOT:-0}" = "1" ]; then
      warn "Running as root because BONGHOS_ALLOW_ROOT=1 is set."
      warn "This is intended for CI and container builds only."
      warn "Run Bonghos and games under a regular account on a live host."
      return 0
    fi
    err "Do not run this installer as root."
    err "Run Bonghos and your games under a regular Linux account."
    err "Run it again as your own user, without sudo."
    err ""
    err "(For CI or container images without a normal user, set BONGHOS_ALLOW_ROOT=1.)"
    exit 1
  fi
}

detect_system() {
  local distro="unknown" version="" arch
  if [ -r /etc/os-release ]; then
    # shellcheck disable=SC1091
    . /etc/os-release
    distro="${ID:-unknown}"; version="${VERSION_ID:-}"
  fi
  arch="$(uname -m)"
  case "$arch" in
    x86_64)  GOARCH_EXPECT="amd64" ;;
    aarch64|arm64) GOARCH_EXPECT="arm64" ;;
    *)       GOARCH_EXPECT="$arch" ;;
  esac
  DISTRO="$distro"; DISTRO_VERSION="$version"; HOST_ARCH="$arch"
  info "System: ${DISTRO} ${DISTRO_VERSION} (${HOST_ARCH}, linux/${GOARCH_EXPECT})"
  case "$distro" in
    ubuntu|debian|linuxmint|pop|elementary|raspbian) ;;
    *) warn "Primary support is Ubuntu 24.04 LTS. Other distributions may work but are untested." ;;
  esac
}

validate_source_tree() {
  [ -d "$SOURCE_DIR" ] || die "source/ directory not found at $SOURCE_DIR — is this the Bonghos project root?"
  local required=(
    "$SOURCE_DIR/go.mod"
    "$SOURCE_DIR/cmd/bonghos/main.go"
    "$SOURCE_DIR/internal"
    "$SOURCE_DIR/migrations"
    "$SOURCE_DIR/web/src"
  )
  local p
  for p in "${required[@]}"; do
    [ -e "$p" ] || die "source tree looks incomplete: missing $p"
  done
  ok "Source tree validated at $SOURCE_DIR"
}

APT_MISSING=()
need_pkg() { # need_pkg <command> <apt-package> <required|optional> <why>
  local cmd="$1" pkg="$2" level="$3" why="$4"
  if have "$cmd"; then
    ok "$cmd found${why:+ — $why}"
    return 0
  fi
  if [ "$level" = "required" ]; then
    warn "$cmd missing (required) — $why"
    APT_MISSING+=("$pkg")
    return 1
  fi
  warn "$cmd missing (optional) — $why"
  return 0
}

check_go() {
  if ! have go; then
    warn "Go missing (required to build Bonghos)"
    APT_MISSING+=("golang-go")
    return 1
  fi
  local v minor
  v="$(go version 2>/dev/null | awk '{print $3}')"   # go1.22.2
  minor="$(printf '%s' "$v" | sed -n 's/^go1\.\([0-9]\+\).*/\1/p')"
  if [ -z "$minor" ] || [ "$minor" -lt "$MIN_GO_MINOR" ]; then
    die "Go 1.$MIN_GO_MINOR or newer is required (found ${v:-unknown}). Install a newer Go and try again."
  fi
  if ! v="$(cd "$SOURCE_DIR" && go version)"; then
    die "could not select the patched Go toolchain specified by source/go.mod"
  fi
  ok "$v"
}

check_java() {
  head1 "Java runtimes"
  local found=0 j
  for j in /usr/lib/jvm/*/bin/java /usr/bin/java; do
    [ -x "$j" ] || continue
    local ver
    ver="$("$j" -version 2>&1 | head -1 || true)"
    say "  ${C_DIM}$j${C_RESET} — $ver"
    found=1
  done
  if [ "$found" = "0" ]; then
    warn "No Java installation detected."
    warn "Modded Minecraft usually needs Java 17 or 21:"
    warn "  sudo apt install openjdk-21-jre-headless"
    warn "You can finish setup now and select Java in the panel later."
  fi
}

check_dependencies() {
  head1 "Build dependencies"
  check_go || true
  # The SQLite driver is a cgo package, so a C compiler is genuinely required.
  need_pkg gcc  build-essential required "compiling the SQLite driver (cgo)" || true
  need_pkg git  git  required "source retrieval and updates" || true
  need_pkg tar  tar  required "archive handling" || true
  need_pkg gzip gzip required "archive handling" || true

  head1 "Optional runtime tools"
  need_pkg tmux    tmux         optional "optional 'bonghos console' session"
  need_pkg unzip   unzip        optional "ZIP server packs"
  need_pkg xz      xz-utils     optional ".tar.xz server packs"
  need_pkg zstd    zstd         optional "tar.zst backups (recommended)"
  need_pkg 7z      p7zip-full   optional ".7z server packs"
  need_pkg unrar   unrar        optional ".rar server packs (not bundled; proprietary)"

  head1 "systemd user services"
  if have systemctl && systemctl --user show-environment >/dev/null 2>&1; then
    ok "systemd user manager available"
    SYSTEMD_OK=1
  else
    warn "systemd user services unavailable in this environment."
    warn "You can run the panel in the foreground after setup."
    SYSTEMD_OK=0
  fi

  if [ "${#APT_MISSING[@]}" -gt 0 ]; then
    head1 "Missing required packages"
    say "  ${APT_MISSING[*]}"
    if have apt-get; then
      if confirm "Install them now with sudo apt install?" Y; then
        sudo apt-get update
        sudo apt-get install -y "${APT_MISSING[@]}"
        APT_MISSING=()
        check_go
      else
        die "cannot continue without the required packages"
      fi
    else
      die "install these packages with your distribution's package manager, then re-run"
    fi
  fi
}

check_disk() {
  local target="$1" avail
  mkdir -p "$target" 2>/dev/null || true
  avail="$(df -Pm "$target" 2>/dev/null | awk 'NR==2 {print $4}')"
  if [ -n "$avail" ] && [ "$avail" -lt "$MIN_DISK_MB" ]; then
    die "not enough free space at $target (${avail} MB available, ${MIN_DISK_MB} MB needed)"
  fi
  ok "Disk space at $target: ${avail:-unknown} MB free"
}

# ---------------------------------------------------------------------------
# Build
# ---------------------------------------------------------------------------
WEBDIST="$SOURCE_DIR/cmd/bonghos/webdist"

build_frontend() {
  head1 "Building the Web UI"
  # The frontend is dependency-free (no npm/Vite/React toolchain), so the
  # "build" is a deterministic copy into the Go embed directory. See
  # source/web/README.md for why this project avoids a JS build pipeline.
  [ -d "$SOURCE_DIR/web/src" ] || die "frontend source missing at $SOURCE_DIR/web/src"
  mkdir -p "$WEBDIST"
  rm -f "$WEBDIST"/*.html "$WEBDIST"/*.css "$WEBDIST"/*.js 2>/dev/null || true
  cp "$SOURCE_DIR/web/src"/* "$WEBDIST"/
  [ -f "$WEBDIST/index.html" ] || die "frontend build produced no index.html"
  ok "Web UI prepared for embedding ($(find "$WEBDIST" -type f | wc -l) files)"
}

run_tests() {
  head1 "Running tests"
  ( cd "$SOURCE_DIR" && GOFLAGS="${GOFLAGS:-}" go test ./cmd/... ./internal/... ) \
    || die "tests failed — refusing to build or install a broken version"
  ok "All tests passed"
}

build_binary() { # build_binary <output-path>
  local out="$1"
  head1 "Building the Bonghos executable"
  # CGO_ENABLED=1 is required: the SQLite driver is a cgo package and a
  # CGO_ENABLED=0 build would fail at the first database access instead of
  # at build time.
  ( cd "$SOURCE_DIR" && CGO_ENABLED=1 go build \
      -ldflags "-s -w -X github.com/Chansovisoth/Bonghos/internal/app.Version=$BONGHOS_VERSION" \
      -o "$out" ./cmd/bonghos ) || die "build failed"
  chmod 0755 "$out"
  ok "Built $(basename "$out") ($(du -h "$out" | cut -f1))"
  "$out" version >/dev/null || die "built executable does not run on this machine"
  # Prove the database driver actually works, not just that the binary starts.
  local probe
  probe="$(mktemp -d "${TMPDIR:-/tmp}/bonghos-probe.XXXXXX")"
  mkdir -p "$probe/home"
  if ! "$out" --home "$probe/home" user list >/dev/null 2>&1; then
    rm -rf "$probe"
    die "the built executable cannot open a database (was it built without cgo?)"
  fi
  rm -rf "$probe"
  ok "Executable verified (starts and opens a database)"
}

# Atomically install the executable via a same-filesystem temp file + rename.
install_binary() { # install_binary <built-path>
  local built="$1" tmp
  mkdir -p "$BIN_DIR"
  tmp="$BIN_DIR/.bonghos.new.$$"
  cp "$built" "$tmp"
  chmod 0755 "$tmp"
  mv -f "$tmp" "$BIN_PATH"
  ok "Installed $BIN_PATH"
}

# Only replace the shortcut for this runtime. The per-user bin directory may
# already contain another Bonghos installation or a user-owned command.
command_launcher_line() {
  printf 'exec %q --home %q "$@"\n' "$BIN_PATH" "$BONGHOS_HOME"
}

command_launcher_owned() {
  if [ -L "$COMMAND_PATH" ]; then
    [ "$(readlink "$COMMAND_PATH")" = "$BIN_PATH" ]
    return
  fi
  [ -f "$COMMAND_PATH" ] &&
    grep -Fxq '# Managed by Bonghos setup.sh' "$COMMAND_PATH" &&
    grep -Fxq -- "$(command_launcher_line)" "$COMMAND_PATH"
}

install_command_launcher() {
  local pending
  if { [ -e "$COMMAND_PATH" ] || [ -L "$COMMAND_PATH" ]; } && ! command_launcher_owned; then
    warn "Existing shortcut preserved at $COMMAND_PATH. Use $BIN_PATH for this installation."
    return 0
  fi
  mkdir -p "$USER_BIN_DIR" || return 1
  pending="$(mktemp "$USER_BIN_DIR/.bonghos-launcher.XXXXXXXX")" || return 1
  if ! {
    say '#!/usr/bin/env bash'
    say '# Managed by Bonghos setup.sh'
    command_launcher_line
  } > "$pending" || ! chmod 0755 "$pending" || ! mv -Tf -- "$pending" "$COMMAND_PATH"; then
    rm -f -- "$pending"
    return 1
  fi
  case ":$PATH:" in
    *":$USER_BIN_DIR:"*) ;;
    *) warn "Open a new login shell or add $USER_BIN_DIR to PATH to use the bonghos command." ;;
  esac
}

# ---------------------------------------------------------------------------
# Git --pull safety
# ---------------------------------------------------------------------------
git_pull_ff_only() {
  head1 "Retrieving the latest source"

  if ! have git; then
    die "git is not installed; cannot use --pull"
  fi
  if ! git -C "$PROJECT_ROOT" rev-parse --is-inside-work-tree >/dev/null 2>&1; then
    err "This project directory is not a Git worktree."
    err "It looks like an extracted source archive, which has no Git metadata."
    err ""
    err "To update from an archive: download the latest source archive, extract it,"
    err "enter the extracted directory and run:"
    err "    ./setup.sh --update"
    exit 1
  fi

  local branch upstream remote remote_url
  branch="$(git -C "$PROJECT_ROOT" rev-parse --abbrev-ref HEAD)"
  if [ "$branch" = "HEAD" ]; then
    die "the checkout is in detached HEAD state; check out a branch before using --pull"
  fi
  if ! upstream="$(git -C "$PROJECT_ROOT" rev-parse --abbrev-ref --symbolic-full-name '@{u}' 2>/dev/null)"; then
    err "Branch '$branch' has no upstream branch configured."
    err "Set one, for example:"
    err "    git -C \"$PROJECT_ROOT\" branch --set-upstream-to=origin/$branch $branch"
    exit 1
  fi
  remote="${upstream%%/*}"
  remote_url="$(git -C "$PROJECT_ROOT" remote get-url "$remote" 2>/dev/null || echo unknown)"

  say "  Branch:   $branch"
  say "  Upstream: $upstream"
  say "  Remote:   $remote_url"

  case "$remote_url" in
    *Chansovisoth/Bonghos*) ;;
    *) warn "Remote does not match the official repository ($OFFICIAL_REPO)."
       confirm "Continue updating from this remote anyway?" N || exit 1 ;;
  esac

  # Local work protection: never reset, clean, stash, merge or rebase.
  local dirty
  dirty="$(git -C "$PROJECT_ROOT" status --porcelain --untracked-files=normal)"
  if [ -n "$dirty" ]; then
    err "Local changes are present in the source checkout."
    err "Bonghos will not reset, clean, stash, merge or rebase your work."
    say ""
    say "$dirty" | sed 's/^/    /'
    say ""
    err "Review them with:"
    err "    git -C \"$PROJECT_ROOT\" status"
    err "    git -C \"$PROJECT_ROOT\" diff"
    err "    git -C \"$PROJECT_ROOT\" diff --staged"
    err ""
    err "Commit, revert or move your changes, then run ./setup.sh --update --pull again."
    err "To build the source exactly as it is right now instead, run:"
    err "    ./setup.sh --update"
    exit 1
  fi

  info "Fetching $remote ..."
  git -C "$PROJECT_ROOT" fetch --prune "$remote" || die "fetch failed; source not modified"

  # Fast-forward only. Stop cleanly on divergence.
  if ! git -C "$PROJECT_ROOT" merge --ff-only "$upstream" >/dev/null 2>&1; then
    err "Local and upstream histories have diverged; refusing a non-fast-forward update."
    err "No automatic merge or rebase will be performed."
    err ""
    err "Inspect the situation with:"
    err "    git -C \"$PROJECT_ROOT\" status"
    err "    git -C \"$PROJECT_ROOT\" log --oneline --graph --decorate --all"
    err ""
    err "The installed runtime was NOT modified."
    exit 1
  fi
  ok "Source fast-forwarded to $(git -C "$PROJECT_ROOT" rev-parse --short HEAD)"
}

# ---------------------------------------------------------------------------
# Modes
# ---------------------------------------------------------------------------
remember_checkout() {
  local home checkout pending
  home="$(realpath -- "$BONGHOS_HOME")"
  checkout="$(realpath --relative-base="$home" -- "$PROJECT_ROOT")"
  pending="$(mktemp "$home/system/config/.installer.XXXXXX")"
  printf '%s\n' "$checkout" > "$pending"
  mv -Tf -- "$pending" "$home/system/config/installer.path"
}

mode_install() {
  head1 "Bonghos $BONGHOS_VERSION — guided installation"
  say "Repository: $OFFICIAL_REPO"
  refuse_root
  detect_system
  validate_source_tree
  check_dependencies
  check_java

  head1 "Choose a data folder"
  say "This folder holds your games, backups and panel settings."
  say "Press Enter for the default, or choose another drive such as /mnt/HDD1/bonghos."
  if [ -z "$BONGHOS_HOME_ARG" ]; then
    BONGHOS_HOME="$(ask "Data folder (Enter to accept)" "$BONGHOS_HOME")"
    BONGHOS_HOME="${BONGHOS_HOME/#\~/$HOME}"
    case "$BONGHOS_HOME" in /*) ;; *) BONGHOS_HOME="$PWD/$BONGHOS_HOME" ;; esac
    BIN_DIR="$BONGHOS_HOME/system/bin"; BIN_PATH="$BIN_DIR/bonghos"
  fi

  if [ -e "$BIN_PATH" ]; then
    warn "An existing installation was found at $BONGHOS_HOME"
    warn "Use ./setup.sh --update to upgrade it safely (this preserves servers,"
    warn "backups, database, configuration and secret.key)."
    confirm "Overwrite the executable anyway?" N || exit 1
  fi

  check_disk "$BONGHOS_HOME"
  mktemp_root
  build_frontend
  run_tests
  build_binary "$TMP_ROOT/bonghos"

  head1 "Installing"
  install_binary "$TMP_ROOT/bonghos"
  install_command_launcher || warn "Could not install the bonghos shortcut."

  head1 "First-run setup"
  say "Have your authenticator app ready to create the Owner account."
  say "Save the recovery codes somewhere private."
  "$BIN_PATH" --home "$BONGHOS_HOME" setup

  remember_checkout
  print_next_steps
}

mode_dev() {
  head1 "Bonghos development environment"
  refuse_root
  detect_system
  validate_source_tree
  check_dependencies
  check_java
  info "Downloading Go module dependencies ..."
  ( cd "$SOURCE_DIR" && go mod download ) || warn "Go module download failed. Check network access and the module cache."
  run_tests
  cat <<EOF

${C_BOLD}Development commands${C_RESET} (run from $SOURCE_DIR)

  make build          Build the executable into ./bin/bonghos
  make test           Run the Go test suite
  make vet            Run go vet
  make run            Build and run with BONGHOS_HOME=./devhome
  make fmt            gofmt the tree
  make clean          Remove build artifacts

The frontend has no JS build step. Edit files in source/web/src/ and run
'make build' to re-embed them. See source/web/README.md.
EOF
}

mode_build() {
  head1 "Build and test only (no installation)"
  refuse_root
  validate_source_tree
  check_go
  build_frontend
  run_tests
  mkdir -p "$SOURCE_DIR/bin"
  build_binary "$SOURCE_DIR/bin/bonghos"
  ok "Executable ready at $SOURCE_DIR/bin/bonghos (nothing was installed)"
}

unit_belongs_to_home() {
  local workdir
  workdir="$(systemctl --user show --property=WorkingDirectory --value "$1" 2>/dev/null)" || return 1
  [ -n "$workdir" ] && [ "$(realpath -m -- "$workdir")" = "$(realpath -m -- "$BONGHOS_HOME")" ]
}

upgradable_game_units() {
  local unit
  while read -r unit _; do
    if [[ "$unit" =~ ^bonghos-server@[0-9]+\.service$ ]] && unit_belongs_to_home "$unit"; then
      printf '%s\n' "$unit"
    fi
  done < <(systemctl --user list-units --type=service --state=active,activating,reloading --plain --no-legend 'bonghos-server@*.service')
}

# Roll an update back to the safety copies and restart what was
# running. Uses mode_update's locals (bash dynamic scoping). The
# journal is removed directly because the restored previous binary
# may predate the update-journal command.
rollback_update() {
  err "Rolling back to the previous executable."
  # Never replace the database under a live panel or game: retake
  # the lifecycle lock and confirm the stops, or keep the journal
  # for recover-update instead.
  if ! flock -n 9; then
    err "Another lifecycle operation is in progress; journal kept for: $BIN_PATH --home $BONGHOS_HOME recover-update"
    exit 1
  fi
  if [ "${SYSTEMD_OK:-0}" = "1" ]; then
    systemctl --user stop bonghos.service "${running_units[@]}" 2>/dev/null || true
    if systemctl --user is-active --quiet bonghos.service; then
      err "bonghos.service is still running; journal kept for: $BIN_PATH --home $BONGHOS_HOME recover-update"
      exit 1
    fi
    local unit
    for unit in "${running_units[@]}"; do
      if systemctl --user is-active --quiet "$unit"; then
        err "$unit is still running; journal kept for: $BIN_PATH --home $BONGHOS_HOME recover-update"
        exit 1
      fi
    done
  fi
  if ! flock -n "$BONGHOS_HOME/system/runtime/0.panel.lock" true; then
    err "A panel is still serving this home; journal kept for: $BIN_PATH --home $BONGHOS_HOME recover-update"
    exit 1
  fi
  if [ -f "$safety/bonghos.previous" ]; then
    install_binary "$safety/bonghos.previous"
    err "Previous executable restored."
  fi
  err "Safety copies kept at: $safety"
  if [ -f "$safety/bonghos.db" ]; then
    local db="$BONGHOS_HOME/system/data/bonghos.db" file
    cp -p "$safety/bonghos.db" "$db.restore"
    for file in "$db" "$db-wal" "$db-shm"; do
      if [ -f "$file" ]; then mv -- "$file" "$safety/failed-$(basename "$file")"; fi
    done
    mv -- "$db.restore" "$db"
  fi
  if [ -f "$safety/bonghos.toml" ]; then cp -p "$safety/bonghos.toml" "$config_file"; fi
  if ! "$TMP_ROOT/bonghos" --home "$BONGHOS_HOME" update-journal recovered; then
    err "Could not record recovery completion; services not restarted, journal kept for: $BIN_PATH --home $BONGHOS_HOME recover-update"
    exit 1
  fi
  flock -u 9 || true
  local restart_failed=0
  if [ "$cp_was_active" = 1 ]; then systemctl --user start bonghos.service || restart_failed=1; fi
  if [ "$mc_was_active" = 1 ]; then systemctl --user start bonghos-minecraft.service || restart_failed=1; fi
  if [ "${playit_was_active:-0}" = 1 ]; then systemctl --user start bonghos-playit.service || restart_failed=1; fi
  for unit in "${running_units[@]}"; do systemctl --user start "$unit" || restart_failed=1; done
  if [ "$restart_failed" = 0 ]; then
    rm -f "$BONGHOS_HOME/system/runtime/update-journal.json"
  else
    err "Some services did not restart; journal kept for: $BIN_PATH --home $BONGHOS_HOME recover-update"
  fi
  exit 1
}

mode_update() {
  head1 "Bonghos update"
  refuse_root
  validate_source_tree

  [ -d "$BONGHOS_HOME" ] || die "no Bonghos installation found at $BONGHOS_HOME (use ./setup.sh to install, or --home DIR)"
  [ -x "$BIN_PATH" ]     || die "no Bonghos executable at $BIN_PATH — try ./setup.sh --repair"

  if [ -f "$BONGHOS_HOME/system/runtime/update-journal.json" ]; then
    die "An interrupted update journal exists. Run: $BIN_PATH --home $BONGHOS_HOME recover-update (or recover-update --accept if the installed version is healthy), then update again."
  fi
  have flock || die "Install util-linux to use bonghos update."
  exec 9>>"$BONGHOS_HOME/system/runtime/0.lifecycle.lock"
  flock -n 9 || die "Another update or restart is in progress."

  # Check legacy external backups before building or stopping any services.
  local config_file="$BONGHOS_HOME/system/config/bonghos.toml"
  if [ -f "$config_file" ] && ! awk '
    /^[[:space:]]*backup_directory[[:space:]]*=/ {
      sub(/^[^=]*=[[:space:]]*/, "")
      sub(/[[:space:]]*$/, "")
      if ($0 != "" && $0 != "\"\"") exit 1
    }
  ' "$config_file"; then
    die "Legacy external backup storage is configured. Move backups to BONGHOS_HOME/backups with the previous version before upgrading, or check that the config file is readable."
  fi

  local installed_version
  installed_version="$("$BIN_PATH" version 2>/dev/null | awk '{print $2}')" || installed_version="unknown"
  say "  Installed: ${installed_version:-unknown}"
  say "  Candidate: $BONGHOS_VERSION"
  say "  Home:      $BONGHOS_HOME"

  if [ "$DO_PULL" = "1" ]; then
    git_pull_ff_only
    # Continue with the updated installer, including its version and migrations.
    local -a options=(--update --home "$BONGHOS_HOME")
    if [ "$ASSUME_YES" = 1 ]; then options+=(--yes); fi
    exec bash "$PROJECT_ROOT/setup.sh" "${options[@]}"
  else
    info "Building the source currently present here (no source retrieval)."
  fi

  # Downgrade gate, after any pull so the candidate is final: installing
  # an older release over a newer database is refused before building
  # or stopping anything. Equal versions rebuild in place, as before.
  if [[ "$installed_version" =~ ^v?[0-9]+\.[0-9]+\.[0-9]+(-[0-9A-Za-z.-]+)?$ ]]; then
    if version_lt "$BONGHOS_VERSION" "$installed_version"; then
      die "refusing to downgrade Bonghos $installed_version to $BONGHOS_VERSION; updates never downgrade"
    fi
  elif [ -n "$installed_version" ] && [ "$installed_version" != "unknown" ]; then
    warn "Installed version '$installed_version' is not a release version; skipping the downgrade check."
  fi

  check_dependencies
  check_disk "$BONGHOS_HOME"

  # Build and test BEFORE touching the installed runtime.
  mktemp_root
  build_frontend
  run_tests
  build_binary "$TMP_ROOT/bonghos"

  # Record running state so it can be restored.
  local cp_was_active=0 mc_was_active=0 unit sid legacy_id=""
  local -a running_units=() pending_units=()
  if [ "${SYSTEMD_OK:-0}" = "1" ]; then
    if unit_belongs_to_home bonghos.service && systemctl --user is-active --quiet bonghos.service; then
      cp_was_active=1
    fi
    if unit_belongs_to_home bonghos-minecraft.service && systemctl --user is-active --quiet bonghos-minecraft.service; then
      mc_was_active=1
      legacy_id="$(sed -nE 's/^[[:space:]]*"instance_id":[[:space:]]*([0-9]+),?$/\1/p' "$BONGHOS_HOME/system/runtime/supervisor-state.json" 2>/dev/null || true)"
    fi
    mapfile -t running_units < <(upgradable_game_units)
  fi
  if [ "$mc_was_active" = "1" ] || [ "${#running_units[@]}" -gt 0 ]; then
    warn "One or more game servers are currently running."
    warn "Updating replaces the supervisor executable, which requires stopping it."
    warn "Connected players will be disconnected. The server will be restarted afterwards."
    confirm "Continue with the update?" N || { info "Update cancelled; nothing was changed."; exit 0; }
  fi

  # Safety copies of database and configuration.
  head1 "Creating safety copies"
  local stamp safety
  stamp="$(date +%Y-%m-%d_%H-%M-%S)"
  safety="$BONGHOS_HOME/system/temp/update-$stamp"
  (umask 077; mkdir "$safety") || die "could not create the safety copy directory"
  # Durable journal before stopping anything, so a hard kill in the
  # gap still leaves a recovery record with the restart state.
  local -a journal_args=(prepared --binary "$BIN_PATH" --previous "$safety/bonghos.previous"
    --candidate "$TMP_ROOT/bonghos" --safety "$safety" --tag "v$BONGHOS_VERSION"
    --candidate-sha256 "$(sha256sum "$TMP_ROOT/bonghos" | awk '{print $1}')" --helper-pid "$$")
  local playit_was_active=0
  if [ "${SYSTEMD_OK:-0}" = "1" ] && systemctl --user is-active --quiet bonghos-playit.service && \
     [ "$(systemctl --user show --property=WorkingDirectory --value bonghos-playit.service)" = "$BONGHOS_HOME" ]; then
    playit_was_active=1
    journal_args+=(--game-unit bonghos-playit.service)
  fi
  if [ "$cp_was_active" = 1 ]; then journal_args+=(--panel-was-active); fi
  if [ "$mc_was_active" = 1 ]; then journal_args+=(--game-unit bonghos-minecraft.service); fi
  for unit in "${running_units[@]}"; do journal_args+=(--game-unit "$unit"); done
  "$TMP_ROOT/bonghos" --home "$BONGHOS_HOME" update-journal "${journal_args[@]}" \
    || die "could not write the update journal; refusing to update"
  UPDATE_JOURNAL_HOME="$BONGHOS_HOME"
  # Restore services if any pre-install stop, snapshot or copy fails.
  if [ "$cp_was_active" = 1 ]; then resume_on_failure+=(bonghos.service); fi
  if [ "$mc_was_active" = 1 ]; then resume_on_failure+=(bonghos-minecraft.service); fi
  # Stop scheduling before taking down the running game services.
  if [ "$cp_was_active" = "1" ]; then
    info "Stopping the control plane ..."
    systemctl --user stop bonghos.service || die "could not stop the control plane"
  fi
  if [ "${SYSTEMD_OK:-0}" = "1" ]; then
    mapfile -t pending_units < <(upgradable_game_units)
    if [ "${#pending_units[@]}" -gt 0 ]; then
      mapfile -t running_units < <(printf '%s\n' "${running_units[@]}" "${pending_units[@]}" | sort -u)
    fi
  fi
  # Refresh the journal with any units the second scan found, before
  # stopping them, so recovery knows the full restart set.
  journal_args=(prepared --binary "$BIN_PATH" --previous "$safety/bonghos.previous"
    --candidate "$TMP_ROOT/bonghos" --safety "$safety" --tag "v$BONGHOS_VERSION"
    --candidate-sha256 "$(sha256sum "$TMP_ROOT/bonghos" | awk '{print $1}')" --helper-pid "$$")
  if [ "$playit_was_active" = 1 ]; then journal_args+=(--game-unit bonghos-playit.service); fi
  if [ "$cp_was_active" = 1 ]; then journal_args+=(--panel-was-active); fi
  if [ "$mc_was_active" = 1 ]; then journal_args+=(--game-unit bonghos-minecraft.service); fi
  for unit in "${running_units[@]}"; do journal_args+=(--game-unit "$unit"); done
  "$TMP_ROOT/bonghos" --home "$BONGHOS_HOME" update-journal "${journal_args[@]}" \
    || die "could not refresh the update journal; refusing to update"
  if [ "$mc_was_active" = "1" ]; then
    info "Stopping the legacy Minecraft supervisor ..."
    systemctl --user stop bonghos-minecraft.service || die "could not stop the legacy supervisor"
  fi
  if [ "${#running_units[@]}" -gt 0 ]; then
    info "Stopping installed game supervisors ..."
    resume_on_failure+=("${running_units[@]}")
    systemctl --user stop "${running_units[@]}" || die "could not stop all game supervisors"
  fi

  if [ "$playit_was_active" = 1 ]; then
    info "Stopping the Bonghos-managed Playit agent ..."
    resume_on_failure+=(bonghos-playit.service)
    systemctl --user stop bonghos-playit.service || die "could not stop the Playit agent"
  fi

  # A foreground panel or unmanaged game could keep writing during migration.
  local lease
  for lease in "$BONGHOS_HOME/system/runtime/"{0.panel,*.supervisor}.lock; do
    [ -f "$lease" ] || continue
    flock -n "$lease" true || die "Stop the foreground panel and unmanaged games before updating."
  done

  if [ -f "$BONGHOS_HOME/system/data/bonghos.db" ]; then
    "$TMP_ROOT/bonghos" --home "$BONGHOS_HOME" database-snapshot "$safety/bonghos.db.tmp" || die "could not take a consistent database snapshot"
    mv -- "$safety/bonghos.db.tmp" "$safety/bonghos.db"
    ok "Database snapshot saved to $safety"
  fi
  if [ -f "$config_file" ]; then cp -p "$config_file" "$safety/"; fi
  cp -p "$BIN_PATH" "$safety/bonghos.previous.tmp" || die "Could not save previous executable"
  mv -- "$safety/bonghos.previous.tmp" "$safety/bonghos.previous"

  # secret.key must exist and is never copied into logs or safety archives.
  if [ -f "$BONGHOS_HOME/system/config/secret.key" ]; then
    ok "secret.key present and preserved"
  else
    warn "secret.key is missing; encrypted data (TOTP secrets) cannot be read without it."
  fi

  head1 "Installing the new version"
  UPDATE_BINARY_REPLACED=1
  install_binary "$TMP_ROOT/bonghos"
  "$BIN_PATH" --home "$BONGHOS_HOME" update-journal candidate-published \
    || warn "could not update the update journal phase; recovery will decide from the installed version"

  resume_on_failure=()
  # Migrations, service repair and diagnostics.
  info "Applying migrations and checking the installation ..."
  if ! "$BIN_PATH" --home "$BONGHOS_HOME" update-journal candidate-started; then
    err "Could not record the candidate-started phase; refusing to migrate."
    rollback_update
  fi
  if ! "$BIN_PATH" --home "$BONGHOS_HOME" doctor --repair; then
    err "Post-update verification failed."
    rollback_update
  fi

  # Restore prior running state. A service that was running before the
  # update and does not come back is an update failure, not a warning
  # under an "Updated" banner: collect failures and exit non-zero so
  # callers (bonghos update, scripts) see it. A panel that does not
  # answer its health check rolls the whole update back while the
  # safety copies and journal are still in place.
  local -a restart_failures=()
  if [ "${SYSTEMD_OK:-0}" = "1" ]; then
    "$BIN_PATH" --home "$BONGHOS_HOME" service repair || restart_failures+=("service repair reported a problem")
  fi

  flock -u 9
  install_command_launcher || warn "Could not update the bonghos shortcut."
  local panel_healthy=0
  if [ "$cp_was_active" = "1" ]; then
    info "Starting the control plane ..."
    if systemctl --user start bonghos.service; then
      # Bounded listener health check: systemctl start returns once
      # exec'd, which says nothing about the panel answering.
      local health_passes=0
      for _attempt in $(seq 1 30); do
        systemctl --user is-active --quiet bonghos.service || break
        if "$BIN_PATH" --home "$BONGHOS_HOME" panel-health >/dev/null 2>&1; then
          health_passes=$((health_passes + 1))
          if [ "$health_passes" -ge 2 ]; then
            panel_healthy=1
            break
          fi
        else
          health_passes=0
        fi
        sleep 1
      done
    fi
    if [ "$panel_healthy" != 1 ]; then
      err "The updated panel did not answer its health check."
      rollback_update
    fi
    ok "Panel health check passed"
  fi
  # The candidate is verified: doctor passed and, when the panel was
  # running, its listener answers. Record healthy before game
  # restarts so an interruption there cannot roll back a verified
  # candidate; the journal is cleared after restarts succeed.
  "$BIN_PATH" --home "$BONGHOS_HOME" update-journal healthy \
    || warn "could not record the healthy phase in the update journal"
  if [ "$mc_was_active" = "1" ]; then
    info "Restarting the legacy server through the new supervisor ..."
    if [[ "$legacy_id" =~ ^[1-9][0-9]*$ ]]; then
      "$BIN_PATH" --home "$BONGHOS_HOME" server start --server "$legacy_id" || restart_failures+=("could not restart server $legacy_id")
    else
      restart_failures+=("the legacy supervisor had no recorded server ID and was not restarted")
    fi
  fi

  for unit in "${running_units[@]}"; do
    sid="${unit#bonghos-server@}"
    sid="${sid%.service}"
    if ! "$BIN_PATH" --home "$BONGHOS_HOME" server start --server "$sid" && \
       ! systemctl --user is-active --quiet "$unit"; then
      restart_failures+=("could not restart server $sid")
    fi
  done

  remember_checkout
  if [ "${#restart_failures[@]}" -eq 0 ]; then
    "$BIN_PATH" --home "$BONGHOS_HOME" update-journal complete \
      || warn "could not clear the update journal; run bonghos recover-update --accept"
  fi
  if [ "${#restart_failures[@]}" -gt 0 ]; then
    err "Bonghos $BONGHOS_VERSION is installed, but restoring services failed:"
    local failure
    for failure in "${restart_failures[@]}"; do err "  - $failure"; done
    err "Safety copies kept at: $safety"
    err "Check: systemctl --user status bonghos.service"
    if [ -f "$BONGHOS_HOME/system/runtime/update-journal.json" ]; then
      err "The update journal was kept: run $BIN_PATH --home $BONGHOS_HOME recover-update to roll back, or recover-update --accept once healthy."
    fi
    return 1
  fi
  ok "Updated to $("$BIN_PATH" version | awk '{print $2}')"
  say ""
  say "Safety copies (remove when you are satisfied): $safety"
  say ""
  say "Check the installed version and panel health"
  printf '  %q --home %q version\n' "$BIN_PATH" "$BONGHOS_HOME"
  printf '  %q --home %q doctor\n' "$BIN_PATH" "$BONGHOS_HOME"
  [ "${SYSTEMD_OK:-0}" = "1" ] && say "  systemctl --user status bonghos.service"
  return 0
}

mode_repair() {
  head1 "Bonghos repair"
  refuse_root
  [ -x "$BIN_PATH" ] || die "no Bonghos executable at $BIN_PATH"
  "$BIN_PATH" --home "$BONGHOS_HOME" doctor --repair || warn "doctor reported problems"
  if have systemctl && systemctl --user show-environment >/dev/null 2>&1; then
    if confirm "Regenerate systemd user services for $BONGHOS_HOME?" Y; then
      "$BIN_PATH" --home "$BONGHOS_HOME" service repair || warn "service repair failed"
      systemctl --user daemon-reload || true
      ok "Services regenerated"
    fi
  fi
  "$BIN_PATH" --home "$BONGHOS_HOME" doctor || true
  install_command_launcher || warn "Could not repair the bonghos shortcut."
}

mode_uninstall() {
  head1 "Uninstall Bonghos"
  refuse_root
  say "This removes the systemd user services and the Bonghos executable."
  say ""
  say "${C_BOLD}Your data is preserved by default:${C_RESET}"
  say "  $BONGHOS_HOME/servers/   game server files"
  say "  $BONGHOS_HOME/backups/   backups"
  say "  $BONGHOS_HOME/system/config/secret.key"
  say "  $BONGHOS_HOME/system/data/bonghos.db"
  say ""
  confirm "Continue with uninstall?" N || { info "Cancelled."; exit 0; }

  if have systemctl && systemctl --user show-environment >/dev/null 2>&1; then
    systemctl --user stop bonghos.service 2>/dev/null || true
    systemctl --user stop 'bonghos-server@*.service' 2>/dev/null || true
    systemctl --user stop bonghos-minecraft.service 2>/dev/null || true
    systemctl --user stop bonghos-playit.service 2>/dev/null || true
    systemctl --user stop bonghos.service 2>/dev/null || true
    systemctl --user disable bonghos.service 2>/dev/null || true
    if [ -x "$BIN_PATH" ]; then
      "$BIN_PATH" --home "$BONGHOS_HOME" service uninstall 2>/dev/null || true
    fi
    rm -f "$HOME/.config/systemd/user/bonghos.service" \
          "$HOME/.config/systemd/user/bonghos-minecraft.service" \
          "$HOME/.config/systemd/user/bonghos-server@.service" \
          "$HOME/.config/systemd/user/bonghos-playit.service"
    systemctl --user daemon-reload 2>/dev/null || true
    ok "systemd user services removed"
  fi

  if command_launcher_owned; then
    rm -f -- "$COMMAND_PATH"
  fi
  rm -f -- "$BIN_PATH"
  ok "Executable removed"

  say ""
  say "Bonghos is uninstalled. Your servers, backups and database remain at:"
  say "  $BONGHOS_HOME"
  say ""
  warn "Keep system/config/secret.key with your database backup."
  warn "Losing this key makes encrypted credentials unreadable."
}

print_next_steps() {
  local cli
  printf -v cli '%q --home %q' "$BIN_PATH" "$BONGHOS_HOME"
  cat <<EOF

${C_BOLD}Bonghos is installed.${C_RESET}
  Data: $BONGHOS_HOME
  Executable: $BIN_PATH
EOF
  if command_launcher_owned; then
    say "  Shortcut: $COMMAND_PATH"
  fi

  if [ "${SYSTEMD_OK:-0}" = "1" ]; then
    cat <<EOF

If you installed the user services, start the panel with
  $cli web start
To enable startup with the user manager, run
  $cli web enable

If you skipped services, keep this command running instead
EOF
  else
    say "Start the panel and leave this command running"
  fi
  cat <<EOF
  $cli serve

Open http://127.0.0.1:8080 on this server.
For remote access, replace your-server and run this on your computer
  ssh -N -L 18080:127.0.0.1:8080 ${USER:-user}@your-server
Keep SSH open and visit http://127.0.0.1:18080 on your computer.

Sign in and choose Servers > Create Server.
  Diagnostics: $cli doctor
  Guide: $PROJECT_ROOT/Tutorial.txt
EOF
}

# ---------------------------------------------------------------------------
case "$MODE" in
  install)   mode_install ;;
  dev)       mode_dev ;;
  build)     mode_build ;;
  update)    mode_update ;;
  repair)    mode_repair ;;
  uninstall) mode_uninstall ;;
  *)         usage; exit 2 ;;
esac
