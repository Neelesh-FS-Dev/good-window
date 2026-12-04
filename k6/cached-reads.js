// Load test for cached forecast reads. Target: p95 < 200 ms at 50 req/s.
// Real traffic comes from many users, so setup() creates a pool of accounts, each with its own
// address (X-Forwarded-For, requires the loadtest compose override) and one place. All places share
// one coordinate, so the reads exercise the shared forecast cache.
// Run: k6 run -e BASE_URL=http://localhost:8090 -e USERS=40 k6/cached-reads.js
import http from "k6/http";
import { check, fail } from "k6";

const base = __ENV.BASE_URL || "http://localhost:8080";
const users = Number(__ENV.USERS || 40);
const json = { "Content-Type": "application/json" };

export const options = {
  scenarios: {
    forecast: {
      executor: "constant-arrival-rate",
      rate: 50,
      timeUnit: "1s",
      duration: "2m",
      preAllocatedVUs: 50,
      maxVUs: 200,
    },
  },
  thresholds: {
    http_req_failed: ["rate<0.01"],
    "http_req_duration{name:forecast}": ["p(95)<200"],
  },
};

export function setup() {
  const pool = [];
  for (let i = 0; i < users; i++) {
    const headers = { ...json, "X-Forwarded-For": `10.20.${Math.floor(i / 250)}.${(i % 250) + 1}` };
    const auth = http.post(`${base}/v1/auth/anonymous`, null, { headers });
    if (auth.status !== 201) fail(`sign-up ${i} returned ${auth.status}`);
    const token = auth.json("access_token");
    const place = http.post(
      `${base}/v1/locations`,
      JSON.stringify({ label: `Load ${i}`, latitude: 18.52, longitude: 73.86, display_name: "Pune, India" }),
      { headers: { ...json, Authorization: `Bearer ${token}` } },
    );
    if (place.status !== 201) fail(`place ${i} returned ${place.status}`);
    pool.push({ token, location: place.json("id") });
  }
  return { pool };
}

export default function (data) {
  const u = data.pool[__VU % data.pool.length];
  const res = http.get(`${base}/v1/locations/${u.location}/forecast?activity=walk`, {
    headers: { Authorization: `Bearer ${u.token}` },
    tags: { name: "forecast" },
  });
  check(res, { "status 200": (r) => r.status === 200 });
}
