#!/usr/bin/env bash
# adoption-check.sh [tree...]: run ATeam's committed JS/TS/Svelte adoption fixtures (#354, #349 D9).
#
# Each tree under testdata/adoption/ is copied to a temporary git repository with no remote, its
# *.fixture test sources are renamed into place, and it runs with a scrubbed environment so no forge
# token, GITEA_URL or ~/.npmrc reaches it. A tree passes when npm ci, ateam init and its own
# `task verify` pass and each negative case fails with its expected message. The trees are never
# modified. On failure the temporary repository (without node_modules) and its logs are copied to
# $ADOPTION_KEEP_DIR when that is set, for CI to upload.
#
# Needs bin/ateam (task build), node, npm, task and git on PATH; Chromium for the sveltekit tree.
set -euo pipefail

root=$(cd "$(dirname "$0")/.." && pwd)
fixtures="$root/testdata/adoption"
[ -x "$root/bin/ateam" ] || { echo "adoption-check: $root/bin/ateam is missing; run task build" >&2; exit 2; }

if [ $# -eq 0 ]; then
  set -- js-root ts-workspace sveltekit brownfield
fi

# pwd -P: macOS TMPDIR is a symlinked path, and node reports resolved paths.
work=$(cd "$(mktemp -d "${TMPDIR:-/tmp}/ateam-adoption.XXXXXX")" && pwd -P)
home="$work/home"
mkdir -p "$home" "$work/logs"

# The real npm cache and Playwright browsers are reused; the switched HOME keeps ~/.npmrc,
# git config and any forge credentials out of the fixture runs.
real_home=$HOME
npm_cache=$(npm config get cache)
if [ -z "${PLAYWRIGHT_BROWSERS_PATH:-}" ]; then
  case "$(uname -s)" in
    Darwin) PLAYWRIGHT_BROWSERS_PATH="$real_home/Library/Caches/ms-playwright" ;;
    *) PLAYWRIGHT_BROWSERS_PATH="${XDG_CACHE_HOME:-$real_home/.cache}/ms-playwright" ;;
  esac
fi
tool_path="$root/bin:$root/node_modules/.bin:$PATH"

current_tree=""
current_step=""
on_exit() {
  status=$?
  if [ "$status" -eq 0 ]; then
    rm -rf "$work"
    return
  fi
  echo "adoption-check: FAIL ${current_tree:-setup}: ${current_step:-unknown step} (exit $status)" >&2
  if [ -n "${ADOPTION_KEEP_DIR:-}" ]; then
    mkdir -p "$ADOPTION_KEEP_DIR"
    (cd "$work" && tar --exclude node_modules --exclude home -cf - .) | (cd "$ADOPTION_KEEP_DIR" && tar -xf -)
    echo "adoption-check: kept $work (without node_modules) in $ADOPTION_KEEP_DIR" >&2
  else
    echo "adoption-check: kept $work" >&2
  fi
}
trap on_exit EXIT

fail() {
  echo "adoption-check: $current_tree: $*" >&2
  exit 1
}

# in_tree runs a command in the tree's repository (or a subdirectory) with the scrubbed environment.
in_tree() {
  local dir=$1
  shift
  (cd "$dir" && env -i \
    PATH="$tool_path" HOME="$home" USER="${USER:-fixture}" TERM=dumb CI="${CI:-}" \
    GIT_CONFIG_NOSYSTEM=1 GIT_AUTHOR_NAME=fixture GIT_AUTHOR_EMAIL=fixture@example.invalid \
    GIT_COMMITTER_NAME=fixture GIT_COMMITTER_EMAIL=fixture@example.invalid \
    npm_config_cache="$npm_cache" npm_config_audit=false npm_config_fund=false \
    PLAYWRIGHT_BROWSERS_PATH="$PLAYWRIGHT_BROWSERS_PATH" OPENSPEC_TELEMETRY=0 \
    "$@")
}

# step runs one command, logging its output; a failure prints the log's tail.
step() {
  local dir=$1 name=$2
  shift 2
  current_step=$name
  local log="$work/logs/$current_tree.log"
  echo "== $current_tree: $name: $*" >>"$log"
  if ! in_tree "$dir" "$@" >>"$log" 2>&1; then
    tail -n 40 "$log" >&2
    fail "$name failed: $*"
  fi
  echo "adoption-check: $current_tree: $name ok"
}

# expect_fail runs one command that must exit non-zero with want in its output.
expect_fail() {
  local dir=$1 name=$2 want=$3
  shift 3
  current_step=$name
  local log="$work/logs/$current_tree.log" out
  echo "== $current_tree: $name (expect failure with \"$want\"): $*" >>"$log"
  if out=$(in_tree "$dir" "$@" 2>&1); then
    echo "$out" >>"$log"
    fail "$name: $* passed; it must fail with \"$want\""
  fi
  echo "$out" >>"$log"
  if ! grep -qF -- "$want" <<<"$out"; then
    echo "$out" | tail -n 40 >&2
    fail "$name: $* failed without \"$want\""
  fi
  echo "adoption-check: $current_tree: $name failed as expected"
}

# mutate swaps from for to in file (once, exactly one occurrence), runs the expected failure,
# then restores the file and checks its SHA-256 (protocol § 3, never git checkout).
mutate() {
  local name=$1 repo=$2 file=$3 from=$4 to=$5 dir=$6 want=$7
  shift 7
  local path="$repo/$file" before after
  before=$(shasum -a 256 "$path" | cut -d' ' -f1)
  cp "$path" "$work/mutant.bak"
  [ "$(grep -cF -- "$from" "$path")" = 1 ] || fail "mutant: \"$from\" does not occur exactly once in $file"
  FROM=$from TO=$to perl -0pi -e 's/\Q$ENV{FROM}\E/$ENV{TO}/' "$path"
  expect_fail "$dir" "$name ($file)" "$want" "$@"
  cp "$work/mutant.bak" "$path"
  after=$(shasum -a 256 "$path" | cut -d' ' -f1)
  [ "$before" = "$after" ] || fail "mutant: $file not restored ($before != $after)"
}

# citation_cases removes a test's citation, then points it at a missing Requirement; each must
# fail ateam test-spec with its own diagnostic. The file is restored and checksummed after each.
# Extra arguments go to ateam test-spec (brownfield passes --base main).
citation_cases() {
  local repo=$1 file=$2 title=$3 heading=$4
  shift 4
  mutate "citation removed" "$repo" "$file" "// spec: $heading" "// no citation" "$repo" "$title: missing spec citation" ateam test-spec "$@"
  mutate "dangling citation" "$repo" "$file" "#Requirement: ${heading##*#Requirement: }" "#Requirement: Missing requirement" "$repo" \
    "requirement resolves 0 times: ${heading%%#*}#Requirement: Missing requirement" ateam test-spec "$@"
}

# prepare copies a tree to a fresh repository and commits it.
prepare() {
  local tree=$1 repo="$work/$1"
  [ -d "$fixtures/$tree" ] || { current_tree=$tree; fail "no fixture tree $fixtures/$tree"; }
  current_tree=$tree
  cp -R "$fixtures/$tree" "$repo"
  find "$repo" -name '*.fixture' -type f | while read -r f; do mv "$f" "${f%.fixture}"; done
  step "$repo" "git init" git init -q -b main
  step "$repo" "commit" git commit -q -m fixture --allow-empty
  step "$repo" "add" git add -A
  step "$repo" "commit tree" git commit -q -m tree
}

sum_files() {
  local repo=$1
  shift
  (cd "$repo" && shasum -a 256 "$@")
}

run_js_root() {
  local repo="$work/js-root"
  step "$repo" "npm ci" npm ci
  step "$repo" "ateam init" ateam init
  step "$repo" "task verify" task verify
  citation_cases "$repo" src/totals.test.js "skips void lines" "openspec/specs/totals/spec.md#Requirement: Order totals"
  mutate "behaviour broken" "$repo" src/totals.js "if (!line.void)" "if (line.void)" "$repo" "skips void lines" npm test
}

run_ts_workspace() {
  local repo="$work/ts-workspace" where
  step "$repo" "npm ci" npm ci
  # The legacy member must resolve its own typescript, or the member-local layout is not exercised.
  current_step="typescript layout"
  where=$(in_tree "$repo/packages/legacy" node -p "require.resolve('typescript/package.json')")
  case "$where" in
    "$repo"/packages/legacy/node_modules/*) ;;
    *) fail "packages/legacy resolves typescript from $where, not its own node_modules" ;;
  esac
  step "$repo" "ateam init" ateam init
  step "$repo" "task verify" task verify
  citation_cases "$repo" packages/core/src/slug.test.ts "joins words with single hyphens" "openspec/specs/slug/spec.md#Requirement: Title slugs"
  citation_cases "$repo" packages/legacy/src/initials.test.ts "takes the first letter of each word" "openspec/specs/slug/spec.md#Requirement: Initials"
  mutate "behaviour broken" "$repo" packages/core/src/slug.ts ".join('-')" ".join('_')" "$repo" "joins words with single hyphens" npm test
}

run_sveltekit() {
  local repo="$work/sveltekit"
  step "$repo/app" "npm ci" npm ci
  step "$repo/app" "playwright install" npx playwright install chromium
  step "$repo" "ateam init" ateam init
  step "$repo" "task verify" task verify
  citation_cases "$repo" app/e2e/counter.spec.ts "adds one on click" "openspec/specs/counter/spec.md#Requirement: Counter"
  citation_cases "$repo" app/src/lib/Counter.test.ts "renders its starting count" "openspec/specs/counter/spec.md#Requirement: Counter"
  # Only a browser proves the click handler: the server render never runs it.
  mutate "behaviour broken" "$repo" app/src/lib/Counter.svelte "count += 1" "count += 0" "$repo/app" "adds one on click" npm run test:e2e
}

run_brownfield() {
  local repo="$work/brownfield" files before after
  files=(AGENTS.md package.json package-lock.json scripts/lint.js Taskfile.yml)
  step "$repo" "npm ci" npm ci
  before=$(sum_files "$repo" "${files[@]}")
  step "$repo" "ateam init" ateam init
  after=$(sum_files "$repo" "${files[@]}")
  current_step="brownfield checksums"
  if [ "$before" != "$after" ]; then
    diff <(echo "$before") <(echo "$after") >&2 || true
    fail "ateam init changed the project's own files"
  fi
  echo "adoption-check: brownfield: own files unchanged by ateam init"
  # Until the team merges ateam's instructions into its AGENTS.md, doctor names what is missing.
  expect_fail "$repo" "doctor before the merge" 'is in .agents/rules-index.md but missing from AGENTS.md' ateam doctor --check
  step "$repo" "commit init" sh -c 'git add -A && git commit -q -m "ateam init"'
  # The legacy test stays uncited: verify's test-spec --base main gates only changed tests.
  step "$repo" "task verify" task verify
  citation_cases "$repo" src/greet-name.test.js "greets by name" "openspec/specs/greeting/spec.md#Requirement: Greeting by name" --base main
  mutate "behaviour broken" "$repo" src/greet.js 'Hello, ${name}!' 'Hello, ${name}.' "$repo" "greets by name" npm test
  printf "import { expect, it } from 'vitest';\nimport { greet } from './greet.js';\n\nit('greets by email', () => {\n  expect(greet('a@b')).toBe('Hello, a@b!');\n});\n" >"$repo/src/greet-email.test.js"
  expect_fail "$repo" "new uncited test" "src/greet-email.test.js:4: greets by email: missing spec citation" ateam test-spec --base main
  rm "$repo/src/greet-email.test.js"
}

echo "adoption-check: node $(node -v), npm $(npm -v), $(task --version 2>/dev/null | head -n1), $("$root/bin/ateam" version 2>/dev/null | head -n1)"
for tree in "$@"; do
  prepare "$tree"
  case "$tree" in
    js-root) run_js_root ;;
    ts-workspace) run_ts_workspace ;;
    sveltekit) run_sveltekit ;;
    brownfield) run_brownfield ;;
    *) fail "no cases for tree $tree" ;;
  esac
  echo "adoption-check: $tree: ok"
done
current_tree=""
current_step=""
echo "adoption-check: all ok ($*)"
