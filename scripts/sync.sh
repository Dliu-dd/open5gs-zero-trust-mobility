#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
usage() { echo "Usage: ./scripts/sync.sh {push|pull} [--apply]  (default: preview)" >&2; exit 2; }
local_dir="$PWD/"
remote="dd@100.100.200.103:workspace/"
case ${1:-} in
  push) src=$local_dir; dst=$remote ;;
  pull) src=$remote; dst=$local_dir ;;
  *) usage ;;
esac
opts=(-rcti --omit-dir-times --executability --prune-empty-dirs -e 'ssh -o BatchMode=yes -o ConnectTimeout=10')
if [[ $# == 1 ]]; then
  opts+=(--dry-run)
  echo "Preview $1 (use --apply to write)"
elif [[ $# == 2 && $2 == --apply ]]; then
  # Keep replaced files on the receiving side. Never delete unmatched files.
  backup=".sync-backups/$(date -u +%Y%m%dT%H%M%SZ)-$$"
  opts+=(--backup --backup-dir="$backup")
  echo "Applying $1. Replaced files go to $dst$backup/"
else
  usage
fi

# Only traverse project sources. Lab dependencies and runtime state stay in place.
opts+=(--exclude='/scripts/sync.sh' --exclude='/scripts/inside.sh' --exclude='/scripts/make_lab_certs.sh' --include='/.gitignore' --exclude='._*' --exclude='.*' --exclude='__pycache__/' --exclude='venv/')
for dir in cmd internal lab scripts tests; do
  opts+=(--include="/$dir/" --include="/$dir/**/")
  for ext in go sql sh md; do
    opts+=(--include="/$dir/*.$ext" --include="/$dir/**/*.$ext")
  done
done
opts+=(--include='/README.md' --include='/go.mod' --include='/go.sum'
       --include='/lab/policies.json'
       --exclude='*')
rsync "${opts[@]}" "$src" "$dst"
