#!/usr/bin/env bash
# Checks that the repo is ready to release VERSION and writes the release
# notes. Used by .github/workflows/release.yml; runs locally too.
#
#   release-check.sh <version> <notes file>
#
# Checks:
#   - VERSION is plain semver (vMAJOR.MINOR.PATCH): a suffix makes Go treat it
#     as a pre-release (see release-guard.yml).
#   - the tag does not exist yet and VERSION is higher than every v* tag.
#   - the module path's /vN suffix matches the major version.
#   - CHANGELOG.md has a heading "## [VERSION] — Codename — YYYY-MM-DD" with a
#     non-empty body, and [Unreleased] is empty (its entries were moved there).
#
# Prints "codename=<name>" on stdout, for $GITHUB_OUTPUT. The notes file gets
# the body of the VERSION section, without its heading.
set -euo pipefail

version=$1
notes=$2
changelog=CHANGELOG.md

fail() {
  echo "::error::$*" >&2
  exit 1
}

[[ "$version" =~ ^v[0-9]+\.[0-9]+\.[0-9]+$ ]] ||
  fail "'$version' is not plain semver (vMAJOR.MINOR.PATCH). Put the codename in CHANGELOG.md, not in the version."

if git rev-parse -q --verify "refs/tags/$version" >/dev/null; then
  fail "Tag $version already exists."
fi

latest=$(git tag --list 'v*' | grep -E '^v[0-9]+\.[0-9]+\.[0-9]+$' | sort -V | tail -1 || true)
if [ -n "$latest" ] && [ "$(printf '%s\n%s\n' "$latest" "$version" | sort -V | tail -1)" != "$version" ]; then
  fail "$version is not higher than the latest release $latest."
fi

major=${version%%.*}
major=${major#v}
module=$(awk '/^module /{print $2; exit}' go.mod)
if [ "$major" -ge 2 ]; then
  [[ "$module" == */v$major ]] || fail "$version needs a module path ending in /v$major, go.mod has '$module'."
elif [[ "$module" =~ /v[0-9]+$ ]]; then
  fail "Module path '$module' has a major-version suffix but the version is $version."
fi

# The heading looks like: ## [v1.19.0] — Vayots Dzor — 2026-12-17
heading=$(grep -F "## [$version] — " "$changelog" | head -1 || true)
[ -n "$heading" ] || fail "$changelog has no '## [$version] — Codename — YYYY-MM-DD' heading."
[[ "$heading" =~ ^"## [$version] — "(.+)" — "([0-9]{4}-[0-9]{2}-[0-9]{2})$ ]] ||
  fail "Heading '$heading' is not '## [$version] — Codename — YYYY-MM-DD'."
codename=${BASH_REMATCH[1]}
date=${BASH_REMATCH[2]}
if [ "$date" != "$(date -u +%F)" ]; then
  echo "::warning::$changelog dates $version $date, today is $(date -u +%F)." >&2
fi

# Lines between a heading and the next "## " heading, blank edges trimmed.
section() {
  awk -v h="$1" '
    index($0, h) == 1 { on = 1; next }
    on && /^## / { exit }
    on { print }
  ' "$changelog" | sed -e '/./,$!d' | tac | sed -e '/./,$!d' | tac
}

[ -z "$(section '## [Unreleased]')" ] ||
  fail "[Unreleased] in $changelog is not empty: move its entries under $version."

section "## [$version] — " >"$notes"
[ -s "$notes" ] || fail "The $version section of $changelog is empty."

echo "codename=$codename"
