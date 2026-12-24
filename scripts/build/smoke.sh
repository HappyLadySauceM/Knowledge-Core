#!/usr/bin/env bash
set -euo pipefail
container=$(docker run -d -e KNOWLEDGE_CORE_WEB_ORIGIN=https://site.test \
  -e KNOWLEDGE_CORE_IDENTITY_WEB_BASE_URL=https://site.test "${1:?image required}")
trap 'docker rm -f "$container" >/dev/null' EXIT
for attempt in {1..60}; do
  if docker exec "$container" wget -qO- http://127.0.0.1:3000/readyz 2>/dev/null; then
    break
  fi
  if [[ $(docker inspect -f '{{.State.Running}}' "$container") != true || $attempt == 60 ]]; then
    docker logs "$container"
    exit 1
  fi
  sleep 1
done
docker exec -i "$container" node --input-type=module <<'JS'
import assert from 'node:assert/strict';
import {readFileSync} from 'node:fs';
const manifest = JSON.parse(readFileSync('/opt/knowledge-core/seed/manifest.json'));
assert.notEqual(process.getuid(), 0);
const request = (path, options = {}) => fetch('http://127.0.0.1:3000' + path, {
  redirect: 'manual', signal: AbortSignal.timeout(10000), ...options
});
const version = (await (await request('/api/v1/version')).json()).data;
assert.deepEqual(await (await request('/build-info.json')).json(), manifest);
assert.equal(version.version, manifest.version);
assert.ok(Number.isFinite(Date.parse(version.build_date)));
assert.equal(version.commit, manifest.commit.slice(0, 7));
const home = await request('/');
assert.equal(home.status, 200);
const asset = (await home.text()).match(/"([^"]*\/_next\/static\/[^"]+\.js[^"]*)"/);
assert.ok(asset);
assert.equal((await request(asset[1])).status, 200);
assert.equal((await request('/admin')).status, 307);
const csrf = await request('/api/v1/auth/csrf');
const token = (await csrf.json()).data.token;
const login = await request('/api/v1/auth/login', {
  method: 'POST',
  headers: {origin:'https://site.test', 'content-type':'application/json',
    'x-csrf-token':token, cookie:csrf.headers.getSetCookie()[0].split(';')[0]},
  body:JSON.stringify({identifier:'KnowledgeCore',password:'KnowledgeCore'})
});
assert.equal(login.status, 200);
assert.ok(login.headers.getSetCookie().some(value => value.startsWith('__Host-kc_session=')));
JS
docker stop -t 50 "$container" >/dev/null
test "$(docker inspect -f '{{.State.ExitCode}}' "$container")" = 0
