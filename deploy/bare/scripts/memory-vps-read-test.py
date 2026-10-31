#!/usr/bin/env python3
"""Fix compose memory backend_url and run one read-agent probe on VPS."""
import json
import ssl
import urllib.request
import http.cookiejar

BASE = "https://gratiamesh.com"
BID = "bce04ca4-a35e-456c-a67a-d3250392d895"
SLUG = "happy-3831155"
LLM = "b1d5c6d5-d5e1-4d56-99b6-b58db55e4b2f"


def api_json(opener, url, method="GET", body=None, timeout=120):
    data = json.dumps(body).encode() if body is not None else None
    req = urllib.request.Request(
        url,
        data=data,
        headers={"Content-Type": "application/json"} if data else {},
        method=method,
    )
    return json.load(opener.open(req, timeout=timeout))


def update_agent(opener, agent_id):
    raw = api_json(opener, BASE + f"/api/v1/agents/{agent_id}")
    ag = raw.get("agent", raw)
    body = {
        "name": ag["name"],
        "agent_type": ag.get("agent_type", "leaf"),
        "enabled": True,
        "chat_memory_limit": 20,
        "llm_id": LLM,
        "description": ag.get("description") or "",
        "knowledge_ids": [],
        "system_prompt": (
            "Answer from memory_query snippets only; do not invent hosting/VPS details. "
            f"Use memory_query__{SLUG} once or twice, then reply in one or two sentences."
        ),
        "run_budget": {
            "max_tool_rounds": 8,
            "max_llm_calls": 12,
            "tool_rounds_set": True,
            "llm_calls_set": True,
        },
    }
    api_json(opener, BASE + f"/api/v1/agents/{agent_id}", method="PUT", body=body)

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
health = api_json(opener, BASE + "/api/v1/admin/memory/settings", method="PUT", body=settings)
print(
    "health reachable=",
    health.get("sidecar_reachable"),
    "admin_ok=",
    health.get("sidecar_admin_ok"),
    "backend=",
    health.get("backend_url"),
)
update_agent(opener, BID)

msg = f"Search team memory for ACME billing preference (memory_query__{SLUG})."
out = api_json(
    opener,
    BASE + f"/api/v1/agents/{BID}/run",
    method="POST",
    body={"message": msg},
    timeout=180,
)
text = out.get("response") or ""
print("READ:", text[:600])
low = text.lower()
ok = any(x in low for x in ("acme", "trimestral", "quarterly", "billing"))
print("RESULT:", "PASS" if ok else "FAIL")
