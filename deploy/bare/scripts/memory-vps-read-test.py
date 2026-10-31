#!/usr/bin/env python3
"""Fix compose memory backend_url and run one read-agent probe on VPS."""
import json
import ssl
import urllib.request
import http.cookiejar

BASE = "https://gratiamesh.com"
BID = "bce04ca4-a35e-456c-a67a-d3250392d895"
SLUG = "happy-3831155"

ctx = ssl.create_default_context()
opener = urllib.request.build_opener(
    urllib.request.HTTPCookieProcessor(http.cookiejar.CookieJar()),
    urllib.request.HTTPSHandler(context=ctx),
)
opener.open(
    urllib.request.Request(
        BASE + "/api/v1/auth/login",
        data=json.dumps({"email": "root", "password": "root"}).encode(),
        headers={"Content-Type": "application/json"},
    )
).read()

settings = {
    "enabled": True,
    "backend_url": "http://ai-memory:49374",
    "docker_container": "gratiamesh-ai-memory",
    "provision_mode": "http_admin",
}
req = urllib.request.Request(
    BASE + "/api/v1/admin/memory/settings",
    data=json.dumps(settings).encode(),
    headers={"Content-Type": "application/json"},
    method="PUT",
)
health = json.load(opener.open(req))
print(
    "health reachable=",
    health.get("sidecar_reachable"),
    "admin_ok=",
    health.get("sidecar_admin_ok"),
    "backend=",
    health.get("backend_url"),
)

msg = (
    f"Call memory_query__{SLUG} once with query 'ACME billing quarterly'. "
    "Reply in one sentence with the fact only."
)
run = json.dumps({"message": msg}).encode()
out = json.load(
    opener.open(
        urllib.request.Request(
            BASE + f"/api/v1/agents/{BID}/run",
            data=run,
            headers={"Content-Type": "application/json"},
            method="POST",
        ),
        timeout=180,
    )
)
text = out.get("response") or ""
print("READ:", text[:600])
low = text.lower()
ok = any(x in low for x in ("acme", "trimestral", "quarterly", "billing"))
print("RESULT:", "PASS" if ok else "FAIL")
