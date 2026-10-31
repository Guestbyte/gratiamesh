import http from "k6/http";
import { check, sleep } from "k6";
import { Trend, Rate, Counter } from "k6/metrics";

const BASE = __ENV.GRATIA_BASE_URL || "https://gratiamesh.com";
const TOKEN = __ENV.GRATIA_LOAD_API_KEY || "";
const AGENT_MEM_READ =
  __ENV.GRATIA_LOAD_AGENT_ID || "bce04ca4-a35e-456c-a67a-d3250392d895";
const SCENARIO = __ENV.GRATIA_LOAD_SCENARIO || "all";

const authHeaders = {
  Authorization: `Bearer ${TOKEN}`,
  "Content-Type": "application/json",
};

const errRate = new Rate("errors");
const okCounter = new Counter("ok_requests");

function get(url, endpoint, headers) {
  return http.get(url, { headers, tags: { endpoint } });
}

function post(url, body, endpoint, headers) {
  return http.post(url, body, { headers, tags: { endpoint } });
}

function record(res, name, okPred) {
  const ok = check(res, {
    [`${name} status`]: (r) => r.status >= 200 && r.status < 300,
    [`${name} body`]: okPred || (() => true),
  });
  errRate.add(!ok);
  if (ok) okCounter.add(1);
  return ok;
}

export const options = {
  scenarios: {
    baseline: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { duration: "20s", target: 1 },
        { duration: "30s", target: 5 },
        { duration: "30s", target: 10 },
        { duration: "30s", target: 20 },
        { duration: "30s", target: 50 },
        { duration: "60s", target: 50 },
        { duration: "15s", target: 0 },
      ],
      gracefulRampDown: "10s",
      exec: "baseline",
      startTime: "0s",
    },
    auth_read: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { duration: "20s", target: 1 },
        { duration: "30s", target: 5 },
        { duration: "30s", target: 10 },
        { duration: "30s", target: 20 },
        { duration: "30s", target: 50 },
        { duration: "60s", target: 50 },
        { duration: "15s", target: 0 },
      ],
      gracefulRampDown: "10s",
      exec: "authRead",
      startTime: "3m30s",
    },
    chat_write: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { duration: "20s", target: 1 },
        { duration: "30s", target: 5 },
        { duration: "30s", target: 10 },
        { duration: "30s", target: 20 },
        { duration: "30s", target: 50 },
        { duration: "60s", target: 50 },
        { duration: "15s", target: 0 },
      ],
      gracefulRampDown: "10s",
      exec: "chatWrite",
      startTime: "7m",
    },
    memory_admin: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { duration: "20s", target: 1 },
        { duration: "30s", target: 5 },
        { duration: "30s", target: 10 },
        { duration: "30s", target: 20 },
        { duration: "30s", target: 50 },
        { duration: "60s", target: 50 },
        { duration: "15s", target: 0 },
      ],
      gracefulRampDown: "10s",
      exec: "memoryAdmin",
      startTime: "10m30s",
    },
  },
};

export function setup() {
  if (!TOKEN) {
    throw new Error("GRATIA_LOAD_API_KEY is required");
  }
  const me = http.get(`${BASE}/api/v1/auth/me`, { headers: authHeaders });
  if (me.status !== 200) {
    throw new Error(`auth/me failed: ${me.status} ${me.body}`);
  }
  return { sessionIds: [] };
}

export function baseline() {
  let r = get(`${BASE}/health`, "health");
  record(r, "health", (x) => x.body && x.body.includes("ok"));
  r = get(`${BASE}/api/v1/ready`, "ready");
  record(r, "ready");
  r = get(`${BASE}/api/v1/version`, "version");
  record(r, "version");
  sleep(0.05);
}

export function authRead() {
  let r = get(`${BASE}/api/v1/auth/me`, "auth_me", authHeaders);
  record(r, "auth_me", (x) => x.body && x.body.includes("permissions"));
  r = get(`${BASE}/api/v1/agents?limit=20`, "agents_list", authHeaders);
  record(r, "agents_list");
  r = get(`${BASE}/api/v1/agents/${AGENT_MEM_READ}/memories`, "agent_memories", authHeaders);
  record(r, "agent_memories", (x) => x.body && x.body.includes("items"));
  r = get(`${BASE}/api/v1/admin/background-jobs?limit=10`, "jobs_list", authHeaders);
  record(r, "jobs_list");
  sleep(0.05);
}

let sessionCounter = 0;

export function chatWrite() {
  sessionCounter += 1;
  const title = `load-test-${__VU}-${sessionCounter}-${Date.now()}`;
  let r = post(
    `${BASE}/api/v1/chat/sessions`,
    JSON.stringify({ title, agent_id: AGENT_MEM_READ }),
    "chat_session_create",
    authHeaders,
  );
  if (!record(r, "chat_session_create", (x) => x.body && (x.body.includes("session_id") || x.body.includes("id")))) {
    sleep(0.1);
    return;
  }
  let sid;
  try {
    const body = JSON.parse(r.body);
    sid = body.session_id || body.id;
  } catch (e) {
    errRate.add(true);
    return;
  }
  r = post(
    `${BASE}/api/v1/playground/sessions/${sid}/messages`,
    JSON.stringify({ content: "load test ping (no agent run)" }),
    "chat_message_post",
    authHeaders,
  );
  record(r, "chat_message_post");
  sleep(0.08);
}

export function memoryAdmin() {
  let r = get(`${BASE}/api/v1/admin/memory/health`, "memory_health", authHeaders);
  record(r, "memory_health", (x) => x.body && x.body.includes("sidecar_reachable"));
  r = get(`${BASE}/api/v1/agent-memories`, "agent_memories_list", authHeaders);
  record(r, "agent_memories_list");
  sleep(0.05);
}

export function handleSummary(data) {
  return {
    "/out/k6-summary-export.json": JSON.stringify(data, null, 2),
  };
}
