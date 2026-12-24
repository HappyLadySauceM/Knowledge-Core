#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/.."

# Never source the panel's user-supplied environment file as shell code.
# 面板环境文件包含用户输入，仅读取值，禁止作为脚本执行。
field() {
  sed -nE "s/^$1=['\"]?([^'\"]*)['\"]?$/\\1/p" .env
}
url=$(field KC_SITE_URL)
port=$(field PANEL_APP_PORT_HTTP)
label='[a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?'
if [[ ! $url =~ ^https://$label(\.$label)*(:[1-9][0-9]{0,4})?$ ]] ||
   [[ ${url#https://} == *:* && ${url##*:} -gt 65535 ]]; then
  echo "KC_SITE_URL requires an HTTPS origin without a path, e.g. https://blog.example.com" >&2
  exit 1
fi
if [[ ! $port =~ ^[1-9][0-9]{0,4}$ ]] || (( port > 65535 )); then
  echo "PANEL_APP_PORT_HTTP must be in 1..65535" >&2
  exit 1
fi
for dir in data backups updates; do
  if [[ ! -e $dir && ! -L $dir ]]; then
    if [[ $dir == updates ]]; then
      install -d -m 0755 -o 0 -g 0 "$dir"
    else
      install -d -m 0700 -o 10001 -g 10001 "$dir"
    fi
  fi
done
bash scripts/upgrade.sh
