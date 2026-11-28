// Plik wygenerowany przez sztuczną inteligencję
//
// Load test for requirements N-01 and N-02 (run with k6: https://k6.io).
//
//   k6 run -e BASE_URL=https://your-domain loadtest/k6.js
//
// Before running:
// - fill the database with `go run ./cmd/seed -reset` (the test uses the seeded `demo` account),
// - start the API with RATE_LIMIT_ENABLED=false, otherwise the rate limiter (N-09) rejects most requests,
//   because all virtual users come from one address. Turn it back on afterwards.
//
// Scenario "reads" (N-01): 100 virtual users browse game details and libraries for 2 minutes.
// Scenario "imports" (N-02): one user keeps requesting a Steam import; only the time of the response
// (202 Accepted, or 409 Conflict while an import is already queued) is measured, the import itself runs
// in the background worker.
import http from "k6/http";
import { check, sleep } from "k6";

const BASE_URL = __ENV.BASE_URL || "http://localhost:1323";
const PASSWORD = __ENV.SEED_PASSWORD || "dev-password-2026";

export const options = {
  // k6 clears the cookie jar after every iteration; the import scenario logs in once per VU
  // and needs to keep its session cookie
  noCookiesReset: true,
  scenarios: {
    reads: {
      executor: "constant-vus",
      vus: 100,
      duration: "2m",
      exec: "reads",
    },
    imports: {
      executor: "constant-arrival-rate",
      rate: 1,
      timeUnit: "1s",
      duration: "2m",
      preAllocatedVUs: 2,
      exec: "imports",
    },
  },
  thresholds: {
    // N-01: 95% of reads under 300 ms
    "http_req_duration{endpoint:game_details}": ["p(95)<300"],
    "http_req_duration{endpoint:library}": ["p(95)<300"],
    "http_req_duration{endpoint:popular}": ["p(95)<300"],
    // N-02: the import request is acknowledged in under 500 ms
    "http_req_duration{endpoint:import}": ["max<500"],
    "checks{scenario:reads}": ["rate>0.99"],
  },
  summaryTrendStats: ["avg", "min", "med", "p(90)", "p(95)", "p(99)", "max"],
};

export function setup() {
  const popular = http.get(`${BASE_URL}/api/v1/games/popular`);
  check(popular, { "popular games loaded": (r) => r.status === 200 });
  const gameIds = popular.json().map((g) => g.game_id);
  if (gameIds.length === 0) {
    throw new Error("No games found - seed the database first");
  }
  // the first request fetches the details from IGDB and caches them; the test measures cached reads
  for (const id of gameIds) {
    http.get(`${BASE_URL}/api/v1/games/${id}`);
  }

  const libraryOwners = ["demo", "alice", "bob", "carol", "dave", "erin"];
  return { gameIds, libraryOwners };
}

export function reads(data) {
  const gameId = data.gameIds[Math.floor(Math.random() * data.gameIds.length)];
  const owner =
    data.libraryOwners[Math.floor(Math.random() * data.libraryOwners.length)];

  const details = http.get(`${BASE_URL}/api/v1/games/${gameId}`, {
    tags: { endpoint: "game_details" },
  });
  check(details, { "game details 200": (r) => r.status === 200 });

  const library = http.get(
    `${BASE_URL}/api/v1/profile/${owner}/library?page=1&limit=48`,
    {
      tags: { endpoint: "library" },
    },
  );
  check(library, { "library 200": (r) => r.status === 200 });

  const popular = http.get(`${BASE_URL}/api/v1/games/popular`, {
    tags: { endpoint: "popular" },
  });
  check(popular, { "popular 200": (r) => r.status === 200 });

  // a user reads the page for a moment before the next one
  sleep(1);
}

let loggedIn = false;

export function imports() {
  if (!loggedIn) {
    const login = http.post(
      `${BASE_URL}/api/v1/auth/login`,
      JSON.stringify({ identifier: "demo", password: PASSWORD }),
      {
        headers: { "Content-Type": "application/json" },
        tags: { endpoint: "login" },
      },
    );
    loggedIn = check(login, { "logged in": (r) => r.status === 200 });
    if (!loggedIn) return;
  }

  const res = http.post(`${BASE_URL}/api/v1/me/import/steam`, null, {
    tags: { endpoint: "import" },
  });
  check(res, {
    "import acknowledged": (r) => r.status === 202 || r.status === 409,
  });
  if (res.status !== 202 && res.status !== 409)
    console.warn(`import: ${res.status} ${res.body}`);
}
