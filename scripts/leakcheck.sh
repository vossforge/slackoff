#!/bin/sh
# Copyright (c) 2026 Adrian Voss
# SPDX-License-Identifier: MIT
#
# Leak check: fails when a file that would be committed contains something
# that looks like personal or private data: an e-mail address, a home
# directory path, a private host name or address, or a pronoun that gives
# the person who runs the app a gender (everywhere the word is "they").
#
# Usage: scripts/leakcheck.sh [directory]
# Scans tracked and untracked-but-not-ignored files of the given directory
# (default: the repository root). Exit code 1 when anything is found.
#
# A deliberate exception goes into scripts/leakcheck.allow as one extended
# regular expression per line; a finding matching any of them is dropped.
#
# Your own words that must never be published (your name, your employer, the
# names of your machines) go into the file info/leakcheck.words inside the
# git folder, one extended regular expression per line, letter case ignored.
# That file is never committed, so the list itself stays private.

set -u

root=${1:-$(git rev-parse --show-toplevel 2>/dev/null || pwd)}
cd "$root" || exit 2

allow_file="$root/scripts/leakcheck.allow"
# name<TAB>pattern, one per line (extended regular expressions, taken literally)
rules=$(cat <<'EOF'
e-mail address	[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+([.][A-Za-z0-9-]+)*[.][A-Za-z]{2,}
home path	(/Users|/home)/[A-Za-z0-9._-]+
home path	[A-Za-z]:[\\/]+Users[\\/]+[A-Za-z0-9._-]+
private host name	[A-Za-z0-9-]+[.](local|internal|intranet|corp|lan)([^A-Za-z0-9_-]|$)
private address	(^|[^0-9.])(10[.][0-9]{1,3}|192[.]168|172[.](1[6-9]|2[0-9]|3[01]))[.][0-9]{1,3}[.][0-9]{1,3}([^0-9]|$)
he or she for the owner	[a-z](Her|She|His|Him)([A-Z]|[[:punct:]]|$)|Test(Her|She|His|Him)[A-Z]
he or she for the owner	[Oo]wner[^.]{0,80}[^A-Za-z](she|her|hers|herself|he|him|his|himself)[^A-Za-z]
EOF
)

if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  list() { git ls-files -co --exclude-standard -z; }
else
  list() { find . -type f -not -path './.git/*' -print0; }
fi

found=0
tab=$(printf '\t')

while IFS="$tab" read -r name pattern; do
  [ -n "$pattern" ] || continue
  hits=$(list | xargs -0 grep -I -n -E -e "$pattern" /dev/null 2>/dev/null)
  if [ -n "$hits" ] && [ -s "$allow_file" ]; then
    hits=$(printf '%s\n' "$hits" | grep -v -E -f "$allow_file")
  fi
  if [ -n "$hits" ]; then
    found=1
    printf '%s\n' "$hits" | while IFS= read -r line; do
      # print the location only, never the matched text
      printf 'leak check: %s in %s\n' "$name" "$(printf '%s' "$line" | cut -d: -f1,2)"
    done
  fi
done <<EOF
$rules
EOF

words=$(git rev-parse --git-common-dir 2>/dev/null)/info/leakcheck.words
if [ -s "$words" ]; then
  hits=$(list | xargs -0 grep -I -n -i -E -f "$words" /dev/null 2>/dev/null)
  if [ -n "$hits" ]; then
    found=1
    printf '%s\n' "$hits" | while IFS= read -r line; do
      printf 'leak check: one of your private words in %s\n' "$(printf '%s' "$line" | cut -d: -f1,2)"
    done
  fi
fi

if [ "$found" -ne 0 ]; then
  echo "leak check failed: remove the data above or use an invented value." >&2
  exit 1
fi
echo "leak check passed"
