#!/bin/sh
# Copyright (c) 2026 Adrian Voss
# SPDX-License-Identifier: MIT
#
# Licence check: fails when a source file does not name its licence in its
# first lines ("SPDX-License-Identifier: MIT").
#
# Usage: scripts/licencecheck.sh [directory]
# Looks at code, styles, pages, scripts and build files. Data, documents and
# the rules sent to agents carry no such line: LICENSE covers them.

set -u

root=${1:-$(git rev-parse --show-toplevel 2>/dev/null || pwd)}
cd "$root" || exit 2

if git rev-parse --is-inside-work-tree >/dev/null 2>&1; then
  list() { git ls-files -co --exclude-standard; }
else
  list() { find . -type f -not -path './.git/*' | sed 's|^\./||'; }
fi

missing=0
for file in $(list | grep -E '([.](go|js|css|html|sh|yaml)$|(^|/)(Makefile|Dockerfile|record-screen)$)'); do
  [ -f "$file" ] || continue
  if ! head -5 "$file" | grep -q 'SPDX-License-Identifier: MIT'; then
    echo "no licence line: $file"
    missing=1
  fi
done

[ "$missing" -eq 0 ] && echo "licence check: every source file names its licence"
exit "$missing"
