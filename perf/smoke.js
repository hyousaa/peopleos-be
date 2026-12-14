import http from "k6/http";
import { check, sleep } from "k6";

export const options = {
  scenarios: {
    reads: { executor: "constant-arrival-rate", rate: 50, timeUnit: "1s", duration: "2m", preAllocatedVUs: 20, maxVUs: 50 },
  },
  thresholds: {
    http_req_duration: ["p(95)<500"],
    http_req_failed: ["rate<0.01"],
  },
};

const BASE = __ENV.BASE_URL || "http://localhost:8080";

export default function () {
  const ready = http.get(`${BASE}/readyz`);
  check(ready, { "readyz 200": (r) => r.status === 200 });

  const login = http.post(`${BASE}/api/v1/auth/login`, JSON.stringify({
    email: "manager@acme.test",
    password: __ENV.SEED_PASSWORD || "demo-pass-123",
  }), { headers: { "Content-Type": "application/json" } });
  check(login, { "login 200": (r) => r.status === 200 });

  if (login.status === 200) {
    const jar = http.cookieJar();
    const cookies = login.cookies["peopleos_session"];
    if (cookies && cookies.length > 0) {
      jar.set(BASE, "peopleos_session", cookies[0].value);
    }
    const pending = http.get(`${BASE}/api/v1/approvals/pending`);
    check(pending, { "pending 200": (r) => r.status === 200 });
    const employees = http.get(`${BASE}/api/v1/employees?per_page=20`);
    check(employees, { "employees 200": (r) => r.status === 200 });
  }
  sleep(0.2);
}
