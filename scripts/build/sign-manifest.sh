#!/usr/bin/env bash
set -euo pipefail
cd dist
flags=()
if [[ $(cosign version --json | node -p 'JSON.parse(require("fs").readFileSync(0)).gitVersion') == v3.* ]]; then
  flags+=(--use-signing-config=false --new-bundle-format=false)
fi
cosign sign-blob --yes --key env://COSIGN_KEY --tlog-upload=false "${flags[@]}" \
  --output-signature manifest.sig manifest.json
unset COSIGN_KEY COSIGN_PASSWORD
node <<'JS'
const {readFileSync:read}=require("node:fs");
const {verify,createPublicKey}=require("node:crypto");
const key=createPublicKey(read("release.pub"));
if (key.asymmetricKeyType !== "ec" || !verify("sha256",read("manifest.json"),key,Buffer.from(read("manifest.sig","utf8"),"base64")))
  throw new Error("Release signature verification failed");
JS
