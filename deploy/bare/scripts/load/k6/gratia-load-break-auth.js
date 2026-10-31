/** Break test: authenticated read path (JWT + PG), ramp to MAX_VU (default 300). */
import http from "k6/http";
import { check, sleep } from "k6";
import { Trend, Counter, Rate } from "k6/metrics";

const BASE = __ENV.GRATIA_BASE_URL || "https://gratiamesh.com";
const TOKEN = __ENV.GRATIA_LOAD_API_KEY || "";
const MAX_VU = Math.min(
  500,
  Math.max(50, parseInt(__ENV.GRATIA_LOAD_MAX_VU || "300", 10)),
);
const authHeaders = { Authorization: `Bearer ${TOKEN}`, "Content-Type": "application/json" };

const epLatency = new Trend("ep_ms", true);
const httpStatusFail = new Counter("http_status_fail");
const errRate = new Rate("errors");

export const options = {
  summaryTrendStats: ["avg", "min", "med", "max", "p(90)", "p(95)", "p(99)"],
  thresholds: {
    http_req_failed: [{ threshold: "rate<0.99", abortOnFail: false }],
  },
  scenarios: {
    break_auth: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { duration: "20s", target: 25 },
        { duration: "25s", target: 75 },
        { duration: "25s", target: 150 },
        { duration: "25s", target: 225 },
        { duration: "25s", target: MAX_VU },
        { duration: "120s", target: MAX_VU },
        { duration: "20s", target: 0 },
      ],
      gracefulRampDown: "15s",
      exec: "authRead",
    },
  },
};

export function setup() {
  if (!TOKEN) throw new Error("GRATIA_LOAD_API_KEY required");
}

function record(res, name) {
  epLatency.add(res.timings.duration, { endpoint: name });
  if (res.status < 200 || res.status >= 300) {
    httpStatusFail.add(1, { endpoint: name, status: String(res.status) });
  }
  const ok = check(res, { [`${name} status`]: (r) => r.status >= 200 && r.status < 300 });
  errRate.add(!ok);
}

export function authRead() {
  record(http.get(`${BASE}/api/v1/auth/me`, { headers: authHeaders, tags: { endpoint: "auth_me" } }), "auth_me");
  record(
    http.get(`${BASE}/api/v1/agents?limit=20`, { headers: authHeaders, tags: { endpoint: "agents_list" } }),
    "agents_list",
  );
  sleep(0.02);
}

export function handleSummary(data) {
  return { "/out/k6-break-auth-summary.json": JSON.stringify(data, null, 2) };
}
