#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."
for dir in data backups updates; do
  expected=10001:10001:700
  if [[ $dir == updates ]]; then expected=0:0:755; fi
  if [[ -L $dir || ! -d $dir || $(stat -c '%u:%g:%a' "$dir") != "$expected" ]]; then
    echo "Check $dir ownership and permissions (uid:gid:mode $expected)" >&2
    exit 1
  fi
done
if [[ ! -f configs/config.yaml || -L configs || -L configs/config.yaml ]]; then
  echo "Missing regular configs/config.yaml" >&2
  exit 1
fi
