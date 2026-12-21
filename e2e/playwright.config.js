// Playwright tests for the game flow and the pages.
//
// Without BASE_URL, Playwright starts a local referee from this checkout on PORT (8095 by
// default) with a fresh game, a join code and its snapshot in a temporary folder, and stops
// it after the run. With BASE_URL, nothing is started and the tests run against that
// address: the live referee is read only unless SMOKE_JOIN=1 (tests/game.spec.js).
//
// Run it with ../e2e/run.sh, which docs/hosting.md documents.
const { defineConfig } = require('@playwright/test');
const fs = require('node:fs');
const os = require('node:os');
const path = require('node:path');

const PORT = process.env.PORT || '8095';
const local = !process.env.BASE_URL;
const baseURL = process.env.BASE_URL || `http://localhost:${PORT}`;
// The local referee's join code; against a given BASE_URL, JOIN_CODE must be that room's.
if (local && !process.env.JOIN_CODE) process.env.JOIN_CODE = 'e2e';
// The local referee's host key (tests/questions.spec.js): the tests' own, never a deployed one.
if (local && !process.env.HOST_KEY) process.env.HOST_KEY = 'e2e-host-key';

let webServer;
if (local) {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'rush-e2e-'));
  const repo = path.resolve(__dirname, '..');
  // The hosted-taxi service (cmd/hosted) on loopback, so a taxi joined with no URL drives as it
  // does on the day. HOSTED_PORT, or the port after PORT.
  const hostedPort = process.env.HOSTED_PORT || String(Number(PORT) + 1);
  // -local-brains lets the game test's players, on http://localhost, join; it is never set
  // on a deploy. No Routes key, even when the caller's environment has one: the tests are
  // timed for straight-line streets, and real routes (longer drives) would starve their
  // scoring thresholds. No Maps key unless the caller sets it: the big screen shows its
  // "No Maps key" notice in place of the map.
  // The session's day, zone, starts and lunch are the tests' own (tests/agenda.spec.js and
  // tests/lunch.spec.js are timed to them): a fixed day long past, in a zone an hour ahead of UTC.
  webServer = [{
    // PORT is blanked so the service takes its -addr: loopback only.
    command: `go build -o "${tmp}/hosted" ./cmd/hosted && "${tmp}/hosted" -addr 127.0.0.1:${hostedPort}`,
    cwd: repo,
    env: { ...process.env, PORT: '' },
    port: Number(hostedPort), // it answers no GET, so the port is the sign it is up
    reuseExistingServer: false,
    timeout: 120_000,
    stdout: 'ignore',
    stderr: 'pipe',
  }, {
    command: [
      `go build -o "${tmp}/referee" ./cmd/referee &&`,
      `"${tmp}/referee" -addr :${PORT} -fresh -local-brains -join-code "${process.env.JOIN_CODE}" -host-key "${process.env.HOST_KEY}"`,
      `-hosted-url http://127.0.0.1:${hostedPort}`,
      `-event-day 2026-12-12 -event-zone Europe/Belgrade -event-starts 12:00 -lunch 12:45`,
      `-cache "${tmp}/routes.json" -snapshot "${tmp}/state.json"`,
      `-game "${process.env.RUSH_GAME || 'City Rush'}" ${process.env.REFEREE_ARGS || ''}`,
    ].join(' '),
    cwd: repo,
    env: { ...process.env, GOOGLE_ROUTES_API_KEY: '' },
    url: `${baseURL}/state`,
    reuseExistingServer: false,
    timeout: 120_000,
    stdout: 'ignore',
    stderr: 'pipe',
  }];
}

module.exports = defineConfig({
  testDir: './tests',
  outputDir: './test-results',
  // The game test and the page test share one referee, so they run one after the other.
  workers: 1,
  fullyParallel: false,
  retries: 0,
  timeout: 60_000,
  reporter: [['list']],
  use: {
    baseURL,
    // The Chromium build that the pinned Playwright version names; `npx playwright install chromium` fetches it.
    browserName: 'chromium',
    headless: true,
  },
  webServer,
});
