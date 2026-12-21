#!/bin/sh
# Prints the GitHub release notes for a version from CHANGELOG.md: the version's
# section, the install line and its compare link. Fails when CHANGELOG.md has no
# section for the version. Usage: ./release-notes.sh 0.6.1
set -eu
cd "$(dirname "$0")"

version=${1:?usage: release-notes.sh <version, e.g. 0.6.1>}

# The section runs from "## [<version>]" to the next "## [" heading or the link
# definitions at the end. sed drops the blank lines after the heading; $(...)
# drops the ones at the end. The last awk joins a list item's indented
# continuation lines: GitHub shows every line break in release notes.
section=$(awk -v v="$version" '
  /^## \[/ { if (found) exit; found = (index($0, "## [" v "]") == 1); next }
  /^\[[^]]*\]: / { if (found) exit }
  found
' CHANGELOG.md | sed -e '/./,$!d' | awk '
  /^  +[^ ]/ && NR > 1 { sub(/^ +/, ""); line = line " " $0; next }
  NR > 1 { print line }
  { line = $0 }
  END { if (NR) print line }
')
if [ -z "$section" ]; then
  echo "CHANGELOG.md has no section for $version" >&2
  exit 1
fi

pattern=$(printf '%s' "$version" | sed 's/\./\\./g')
link=$(sed -n "s/^\[$pattern\]: //p" CHANGELOG.md)

printf '%s\n\nPlugin bundle and checksum for Mattermost 11.7+. Install via System Console > Plugins > Plugin Management.\n' "$section"
if [ -n "$link" ]; then
  printf '\n**Full Changelog**: %s\n' "$link"
fi
