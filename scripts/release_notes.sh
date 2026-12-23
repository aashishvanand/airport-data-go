#!/usr/bin/env bash
# Prints the GitHub release notes for a version: its CHANGELOG.md section and how to install it.
# Usage: scripts/release_notes.sh 1.2.0
set -euo pipefail

version="${1:?Usage: scripts/release_notes.sh <version>}"
section=$(awk -v heading="## [$version]" '
  index($0, "## [") == 1 { printing = (index($0, heading) == 1); next }
  printing
' "$(dirname "$0")/../CHANGELOG.md")

if [ -z "${section//[[:space:]]/}" ]; then
  echo "CHANGELOG.md has no section for $version" >&2
  exit 1
fi

module=$(cd "$(dirname "$0")/.." && go list -m)

cat <<NOTES
$section

### 📦 Installation

\`\`\`
go get $module@v$version
\`\`\`

See [CHANGELOG.md](https://github.com/aashishvanand/airport-data-go/blob/v$version/CHANGELOG.md) for the full history.
NOTES
