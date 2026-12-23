"""Upload a local file through a scoped MCP grant.
使用限定权限的 MCP 令牌上传本地文件。
"""
import argparse
import http.client
import json
import os
from pathlib import Path
from urllib.parse import urlsplit

parser = argparse.ArgumentParser()
parser.add_argument("origin", help="https://blog.example.com")
parser.add_argument("file", type=Path)
args = parser.parse_args()
origin = urlsplit(args.origin)
if origin.scheme != "https" or not origin.hostname or origin.path not in ("", "/") or origin.username:
    parser.error("Expected an HTTPS site origin")
token = os.environ["KNOWLEDGE_CORE_MCP_TOKEN"]
headers = {"Authorization": "Bearer " + token, "Accept": "application/json, text/event-stream"}


def send(method, path, body, **extra):
    conn = http.client.HTTPSConnection(origin.hostname, origin.port, timeout=125)
    try:
        conn.request(method, path, body, {**headers, **extra})
        response = conn.getresponse()
        if response.status != 200:
            raise SystemExit(f"HTTP {response.status}")
        return json.load(response)
    finally:
        conn.close()


size = args.file.stat().st_size
request = {"jsonrpc": "2.0", "id": 1, "method": "tools/call",
           "params": {"name": "upload", "arguments": {"Name": args.file.name, "Size": size}}}
reply = send("POST", "/api/v1/mcp", json.dumps(request), **{"Content-Type": "application/json"})
if "result" not in reply or reply["result"].get("isError"):
    raise SystemExit("Upload rejected. Check media scope, size and file type.")
upload = json.loads(reply["result"]["content"][0]["text"])
with args.file.open("rb") as data:
    result = send("PUT", upload["put"], data, **{"Content-Type": "application/octet-stream",
                  "Content-Length": str(size), "X-Upload-Proof": upload["proof"]})
print(json.dumps(result["data"], ensure_ascii=False))
