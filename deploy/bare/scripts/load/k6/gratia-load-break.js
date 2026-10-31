/** Find breaking point: baseline routes only, fast ramp to MAX_VU (default 250). */
import http from "k6/http";
import { check, sleep } from "k6";
import { Trend, Counter, Rate } from "k6/metrics";

const BASE = __ENV.GRATIA_BASE_URL || "https://gratiamesh.com";
const MAX_VU = Math.min(
  400,
  Math.max(50, parseInt(__ENV.GRATIA_LOAD_MAX_VU || "250", 10)),
);

const epLatency = new Trend("ep_ms", true);
const httpStatusFail = new Counter("http_status_fail");
const errRate = new Rate("errors");

export const options = {
  summaryTrendStats: ["avg", "min", "med", "max", "p(90)", "p(95)", "p(99)"],
  thresholds: {
    http_req_failed: [{ threshold: "rate<0.99", abortOnFail: false }],
  },
  scenarios: {
    break_baseline: {
      executor: "ramping-vus",
      startVUs: 0,
      stages: [
        { duration: "20s", target: 25 },
        { duration: "25s", target: 50 },
        { duration: "25s", target: 100 },
        { duration: "25s", target: 150 },
        { duration: "25s", target: MAX_VU },
        { duration: "120s", target: MAX_VU },
        { duration: "20s", target: 0 },
      ],
      gracefulRampDown: "15s",
      exec: "baseline",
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
}

export function baseline() {
  record(http.get(`${BASE}/health`, { tags: { endpoint: "health" } }), "health");
  record(http.get(`${BASE}/api/v1/ready`, { tags: { endpoint: "ready" } }), "ready");
  record(http.get(`${BASE}/api/v1/version`, { tags: { endpoint: "version" } }), "version");
  sleep(0.02);
}

export function handleSummary(data) {
  return {
    "/out/k6-break-summary.json": JSON.stringify(data, null, 2),
  };
}
