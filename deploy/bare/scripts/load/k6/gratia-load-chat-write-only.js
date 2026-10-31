/** chat_write only — ramp to GRATIA_LOAD_MAX_VU (default 500). No LLM. */
import http from "k6/http";
import { check, sleep } from "k6";
import { Trend, Counter, Rate } from "k6/metrics";

const BASE = __ENV.GRATIA_BASE_URL || "https://gratiamesh.com";
const TOKEN = __ENV.GRATIA_LOAD_API_KEY || "";
const AGENT_MEM_READ =
  __ENV.GRATIA_LOAD_AGENT_ID || "bce04ca4-a35e-456c-a67a-d3250392d895";
const MAX_VU = Math.min(
  500,
  Math.max(1, parseInt(__ENV.GRATIA_LOAD_MAX_VU || "500", 10)),
);

const authHeaders = {
  Authorization: `Bearer ${TOKEN}`,
  "Content-Type": "application/json",
};

const errRate = new Rate("errors");
const epLatency = new Trend("ep_ms", true);
const httpStatusFail = new Counter("http_status_fail");

function rampStages(maxVu) {
  const t = (n) => Math.min(n, maxVu);
  return [
    { duration: "20s", target: 1 },
    { duration: "30s", target: t(10) },
    { duration: "30s", target: t(25) },
    { duration: "30s", target: t(50) },
    { duration: "30s", target: t(75) },
    { duration: "30s", target: maxVu },
    { duration: "120s", target: maxVu },
    { duration: "20s", target: 0 },
  ];
}

export const options = {
  summaryTrendStats: ["avg", "min", "med", "max", "p(90)", "p(95)", "p(99)"],
  thresholds: {
    http_req_failed: [{ threshold: "rate<0.99", abortOnFail: false }],
  },
  scenarios: {
    chat_write: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: rampStages(MAX_VU),
      gracefulRampDown: "15s",
      exec: "chatWrite",
    },
  },
};

function record(res, name) {
  epLatency.add(res.timings.duration, { endpoint: name });
  if (res.status < 200 || res.status >= 300) {
    httpStatusFail.add(1, { endpoint: name, status: String(res.status) });
  }
  const ok = check(res, { [`${name} status`]: (r) => r.status >= 200 && r.status < 300 });
  errRate.add(!ok);
  return ok;
}

export function setup() {
  if (!TOKEN) throw new Error("GRATIA_LOAD_API_KEY required");
}

let sessionCounter = 0;

export function chatWrite() {
  sessionCounter += 1;
  const title = `load-write-${__VU}-${sessionCounter}-${Date.now()}`;
  let r = http.post(
    `${BASE}/api/v1/chat/sessions`,
    JSON.stringify({ title, agent_id: AGENT_MEM_READ }),
    { headers: authHeaders, tags: { endpoint: "chat_session_create" } },
  );
  if (!record(r, "chat_session_create")) {
    sleep(0.08);
    return;
  }
  let sid;
  try {
    sid = JSON.parse(r.body).session_id || JSON.parse(r.body).id;
  } catch (e) {
    errRate.add(true);
    return;
  }
  r = http.post(
    `${BASE}/api/v1/playground/sessions/${sid}/messages`,
    JSON.stringify({ content: "load write benchmark ping" }),
    { headers: authHeaders, tags: { endpoint: "chat_message_post" } },
  );
  record(r, "chat_message_post");
  sleep(0.04);
}

export function handleSummary(data) {
  return {
    "/out/k6-chat-write-500vu.json": JSON.stringify(data, null, 2),
  };
}
