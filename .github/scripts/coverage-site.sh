#!/usr/bin/env bash
# Builds the static coverage site published on GitHub Pages:
#   index.html    total and per-package coverage, links to the annotated source
#   coverage.html go tool cover -html output
#   coverage.svg  badge for the README
#   coverage.out  the raw profile
#
# Usage: coverage-site.sh <coverage.out> <output dir>
# The profile must come from `make cover` (-coverpkg=./...), so the integration
# suites count.
set -euo pipefail

profile=$1
out=$2
module=$(go list -m)
rm -rf "$out"
mkdir -p "$out"

cp "$profile" "$out/coverage.out"
go tool cover -html="$profile" -o "$out/coverage.html"

# One line per package: "<package> <covered statements> <statements>".
# -coverpkg profiles list a block once per test binary, so blocks are deduped
# by position and count as covered if any binary covered them.
per_package=$(awk -v mod="$module" '
	NR == 1 { next }   # mode: line
	{
		split($1, pos, ":")
		pkg = pos[1]; sub(/\/[^\/]*$/, "", pkg)
		if (pkg == mod) pkg = "fmesh"
		else sub("^" mod "/", "", pkg)
		if (!($1 in stmts)) { stmts[$1] = $2; owner[$1] = pkg }
		if ($3 > 0) hit[$1] = 1
	}
	END {
		for (b in stmts) {
			total[owner[b]] += stmts[b]
			if (b in hit) covered[owner[b]] += stmts[b]
		}
		for (p in total) printf "%s %d %d\n", p, covered[p], total[p]
	}
' "$profile" | sort)

read -r covered total < <(awk '{ c += $2; t += $3 } END { print c + 0, t + 0 }' <<<"$per_package")
percent=$(awk -v c="$covered" -v t="$total" 'BEGIN { printf "%.1f", t ? 100 * c / t : 0 }')

if awk -v p="$percent" 'BEGIN { exit !(p >= 90) }'; then color="#4c1"
elif awk -v p="$percent" 'BEGIN { exit !(p >= 80) }'; then color="#a4a61d"
else color="#e05d44"; fi

cat > "$out/coverage.svg" <<SVG
<svg xmlns="http://www.w3.org/2000/svg" width="112" height="20" role="img" aria-label="coverage: ${percent}%">
  <title>coverage: ${percent}%</title>
  <clipPath id="r"><rect width="112" height="20" rx="3" fill="#fff"/></clipPath>
  <g clip-path="url(#r)">
    <rect width="63" height="20" fill="#555"/>
    <rect x="63" width="49" height="20" fill="${color}"/>
  </g>
  <g fill="#fff" text-anchor="middle" font-family="Verdana,Geneva,DejaVu Sans,sans-serif" font-size="11">
    <text x="31.5" y="14">coverage</text>
    <text x="87.5" y="14">${percent}%</text>
  </g>
</svg>
SVG

rows=$(awk '{ printf "<tr><td><code>%s</code></td><td>%.1f%%</td><td>%d / %d</td></tr>\n", $1, $3 ? 100 * $2 / $3 : 0, $2, $3 }' <<<"$per_package")
commit=${GITHUB_SHA:-$(git rev-parse HEAD 2>/dev/null || echo unknown)}

cat > "$out/index.html" <<HTML
<!DOCTYPE html>
<html lang="en">
<head>
<meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>F-Mesh test coverage</title>
<style>
body { font-family: system-ui, sans-serif; max-width: 48rem; margin: 2rem auto; padding: 0 1rem; color: #222; }
table { border-collapse: collapse; width: 100%; }
td, th { text-align: left; padding: .3rem .6rem; border-bottom: 1px solid #ddd; }
</style>
</head>
<body>
<h1>F-Mesh test coverage: ${percent}%</h1>
<p>${covered} of ${total} statements, measured with <code>make cover</code>
(<code>go test -coverpkg=./... ./...</code>, integration suites included) on
<a href="https://github.com/hovsep/fmesh/commit/${commit}"><code>${commit:0:12}</code></a>.</p>
<p><a href="coverage.html">Annotated source</a> · <a href="coverage.out">raw profile</a> ·
<a href="https://github.com/hovsep/fmesh">repository</a> ·
<a href="https://github.com/hovsep/fmesh-hub/tree/ci-coverage">fmesh-hub coverage</a></p>
<table>
<thead><tr><th>Package</th><th>Coverage</th><th>Statements</th></tr></thead>
<tbody>
${rows}
</tbody>
</table>
</body>
</html>
HTML

echo "coverage: ${percent}% (${covered}/${total})"
