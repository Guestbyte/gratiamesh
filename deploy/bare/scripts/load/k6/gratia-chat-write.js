import http from "k6/http";
import { check, sleep } from "k6";
import { Rate, Counter } from "k6/metrics";

const BASE = __ENV.GRATIA_BASE_URL || "https://gratiamesh.com";
const TOKEN = __ENV.GRATIA_LOAD_API_KEY || "";
const AGENT_MEM_READ =
  __ENV.GRATIA_LOAD_AGENT_ID || "bce04ca4-a35e-456c-a67a-d3250392d895";
const authHeaders = {
  Authorization: `Bearer ${TOKEN}`,
  "Content-Type": "application/json",
};
const errRate = new Rate("errors");

export const options = {
  stages: [
    { duration: "30s", target: 5 },
    { duration: "30s", target: 10 },
    { duration: "30s", target: 15 },
    { duration: "90s", target: 15 },
    { duration: "15s", target: 0 },
  ],
  thresholds: { http_req_failed: ["rate<0.02"] },
};

export function setup() {
  if (!TOKEN) throw new Error("GRATIA_LOAD_API_KEY required");
}

let n = 0;
export default function () {
  n += 1;
  const title = `load-pg-${__VU}-${n}-${Date.now()}`;
  let r = http.post(
    `${BASE}/api/v1/chat/sessions`,
    JSON.stringify({ title, agent_id: AGENT_MEM_READ }),
    { headers: authHeaders },
  );
  let ok = check(r, { create: (x) => x.status === 201 || x.status === 200 });
  if (!ok) {
    errRate.add(true);
    return;
  }
  const sid = JSON.parse(r.body).session_id;
  r = http.post(
    `${BASE}/api/v1/playground/sessions/${sid}/messages`,
    JSON.stringify({ content: "load pg write" }),
    { headers: authHeaders },
  );
  ok = check(r, { message: (x) => x.status === 201 });
  errRate.add(!ok);
  sleep(0.08);
}
