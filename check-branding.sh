#!/usr/bin/env bash
# Check the release tree, including builds made from a source archive.
set -euo pipefail
cd "$(dirname "$0")"
pattern='(my|x)node'
check_file() {
  if [[ ${1,,} =~ $pattern ]] || LC_ALL=C grep -aiE "$pattern" -- "$1" >/dev/null; then
    echo "Legacy branding in $1. Use Dumbstack." >&2
    exit 1
  else
    [[ $? == 1 ]] || exit 2
  fi
}
if (( $# )); then
  for file in "$@"; do check_file "$file"; done
else
  find . -type d \( -name .git -o -name node_modules -o -name dist \) -prune -o -type f -print0 |
    while IFS= read -r -d '' file; do check_file "$file"; done
fi
