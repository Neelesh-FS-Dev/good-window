#!/usr/bin/env node
// Records the three live-app flows with Playwright (Chromium): 390 x 844 viewport, deviceScaleFactor 2,
// video on. One continuous session, so the cursor path and the clips share one clock.
//
// Real interactions only: every tap is a mouse move along an eased curve, a 150 ms hover, then a click.
// Nothing is faked; if a state never appears the run fails and nothing is written.
//
// Usage:  LIVE_WEB_URL=https://<public-app-url> node tools/record.mjs [promo_dir]
// Writes: promo/raw/session.webm, promo/raw/<flow-id>.mp4 (cut from the session),
//         promo/cursor-path.json (recorded: true, per-flow events with t in seconds from the clip start).
import { chromium } from "playwright";
import fs from "node:fs";
import path from "node:path";
import { execFileSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const url = process.env.LIVE_WEB_URL;
if (!url) {
  console.error("LIVE_WEB_URL is not set. Nothing was recorded. Give the public web app URL and run again.");
  process.exit(2);
}

const here = path.dirname(fileURLToPath(import.meta.url));
const PROMO = path.resolve(process.argv[2] ?? path.join(here, ".."));
const RAW = path.join(PROMO, "raw");
const VIEW = { width: 390, height: 844 };
const CITY = process.env.PROMO_CITY ?? "Pune"; // the placeholder example in mobile/app/add-place.tsx
const DEBUG_CURSOR = process.argv.includes("--debug-cursor"); // draws a DOM cursor into the clip (review only)
const LEAD_IN = 0.5; // seconds of settled screen before each flow's first action

fs.mkdirSync(RAW, { recursive: true });

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const round1 = (n) => Math.round(n * 10) / 10;
const rect = (b) => ({ x: round1(b.x), y: round1(b.y), w: round1(b.width), h: round1(b.height) });
const easeInOutCubic = (t) => (t < 0.5 ? 4 * t * t * t : 1 - Math.pow(-2 * t + 2, 3) / 2);

// Cubic Bezier from `from` to `to` with a gentle side bend, sampled at `steps` points.
function curve(from, to, steps) {
  const dx = to.x - from.x;
  const dy = to.y - from.y;
  const len = Math.max(1, Math.hypot(dx, dy));
  const nx = -dy / len;
  const ny = dx / len;
  const bend = Math.min(48, len * 0.16) * (len > 40 ? 1 : 0);
  const c1 = { x: from.x + dx * 0.3 + nx * bend, y: from.y + dy * 0.3 + ny * bend };
  const c2 = { x: from.x + dx * 0.7 + nx * bend * 0.5, y: from.y + dy * 0.7 + ny * bend * 0.5 };
  const pts = [];
  for (let i = 0; i <= steps; i++) {
    const t = easeInOutCubic(i / steps);
    const m = 1 - t;
    pts.push({
      x: m * m * m * from.x + 3 * m * m * t * c1.x + 3 * m * t * t * c2.x + t * t * t * to.x,
      y: m * m * m * from.y + 3 * m * m * t * c1.y + 3 * m * t * t * c2.y + t * t * t * to.y,
    });
  }
  return pts;
}

async function main() {
  // Playwright 1.65.2 pairs with Chromium 159 (revision 1255) via `npx playwright install chromium`.
  const browser = await chromium.launch({ headless: true });
  const context = await browser.newContext({
    viewport: VIEW,
    deviceScaleFactor: 2,
    isMobile: true,
    hasTouch: false,
    // The video records at CSS size. A 2x video size pads the page into a corner of the frame, so use the viewport.
    recordVideo: { dir: RAW, size: { width: VIEW.width, height: VIEW.height } },
  });
  const page = await context.newPage();
  const videoStartWall = Date.now(); // the clip starts when the page is created

  if (DEBUG_CURSOR) {
    await page.addInitScript(() => {
      window.addEventListener("DOMContentLoaded", () => {
        const dot = document.createElement("div");
        dot.style.cssText =
          "position:fixed;width:18px;height:18px;border-radius:50%;background:rgba(7,94,117,.5);border:2px solid #075e75;pointer-events:none;z-index:99999;transform:translate(-50%,-50%);";
        document.body.appendChild(dot);
        window.addEventListener("mousemove", (e) => {
          dot.style.left = e.clientX + "px";
          dot.style.top = e.clientY + "px";
        });
      });
    });
  }

  const cursor = { pos: { x: VIEW.width / 2, y: VIEW.height / 2 }, startWall: null };
  const flows = [];
  let current = null;

  // Seconds from the current flow's clip start, read just before the input is sent. Stamping before the
  // Playwright call (not after it returns) keeps the log within a few ms of the event on screen.
  const clipTime = () => (current ? Math.round(((Date.now() - current.clipWall) / 1000) * 1000) / 1000 : 0);
  const logEvent = (t, ev) => {
    if (!current) return;
    current.events.push({ t, ...ev });
  };

  async function glideTo(target, ms = 650) {
    const steps = Math.max(24, Math.round(ms / 16));
    const pts = curve(cursor.pos, target, steps);
    const stepMs = ms / steps;
    for (let i = 1; i < pts.length; i++) {
      const p = pts[i];
      const began = Date.now();
      const t = clipTime();
      await page.mouse.move(p.x, p.y);
      logEvent(t, { type: "move", x: round1(p.x), y: round1(p.y) });
      const spent = Date.now() - began;
      if (spent < stepMs) await sleep(stepMs - spent);
    }
    cursor.pos = target;
  }

  // Real tap: glide onto the element, hover 150 ms, then click.
  async function tap(locator, what) {
    await locator.first().waitFor({ state: "visible", timeout: 20000 });
    await locator.first().scrollIntoViewIfNeeded();
    const box = await locator.first().boundingBox();
    if (!box) throw new Error(`no box for ${what}`);
    const target = { x: box.x + box.width / 2, y: box.y + box.height / 2 };
    await glideTo(target);
    await sleep(150);
    logEvent(clipTime(), { type: "move", x: round1(target.x), y: round1(target.y) }); // the hover sample
    const tClick = clipTime();
    await page.mouse.click(target.x, target.y);
    logEvent(tClick, { type: "click", x: round1(target.x), y: round1(target.y), target: rect(box), label: what });
  }

  // A flow's clip starts now and runs until endFlow(). The first action comes LEAD_IN seconds later,
  // so the screen is settled when the cursor starts to move.
  async function startFlow(id) {
    const clipWall = Date.now();
    current = { id, clipWall, startOnVideo: (clipWall - videoStartWall) / 1000, events: [] };
    // First sample at the clip start: the cursor is where the previous action left it.
    current.events.push({ t: 0, type: "move", x: round1(cursor.pos.x), y: round1(cursor.pos.y) });
    await sleep(LEAD_IN * 1000);
  }

  function endFlow() {
    flows.push({
      id: current.id,
      clip_start_seconds: Math.round(current.startOnVideo * 1000) / 1000,
      clip_end_seconds: Math.round(((Date.now() - videoStartWall) / 1000) * 1000) / 1000,
      events: current.events,
    });
    current = null;
  }

  // Flow 1: add a place (Places screen -> Add a place -> search -> pick a result -> forecast opens).
  await page.goto(url, { waitUntil: "networkidle", timeout: 60000 });
  await page.getByRole("button", { name: "Add a place" }).first().waitFor({ state: "visible", timeout: 60000 });
  await startFlow("flow-1-add-place");
  await tap(page.getByRole("button", { name: "Add a place" }), "Add a place");
  await page.getByPlaceholder("For example, Pune").waitFor({ state: "visible", timeout: 20000 });
  await sleep(400);
  await tap(page.getByPlaceholder("For example, Pune"), "search input");
  await page.keyboard.type(CITY, { delay: 110 });
  await page.getByRole("button", { name: new RegExp(CITY, "i") }).first().waitFor({ state: "visible", timeout: 30000 });
  await sleep(600);
  await tap(page.getByRole("button", { name: new RegExp(CITY, "i") }), `result ${CITY}`);
  await page.getByText("Best window", { exact: true }).waitFor({ state: "visible", timeout: 30000 });
  await sleep(1200);
  endFlow();

  // Flow 2: the forecast for the place: switch activities (tabs).
  await startFlow("flow-2-forecast-activities");
  for (const tab of ["Run", "Cycle", "Outdoor dining", "Walk"]) {
    await tap(page.getByRole("tab", { name: tab }), `${tab} tab`);
    await sleep(900);
  }
  await sleep(400);
  endFlow();

  // Flow 3: alert for this place, from the forecast screen.
  await startFlow("flow-3-alert");
  await tap(page.getByRole("button", { name: new RegExp(`^Alerts for ${CITY}`, "i") }), `Alerts for ${CITY}`);
  await tap(page.getByRole("button", { name: "Alert me for Walking" }), "Alert me for Walking");
  await page.getByText(/Alert created for walking\./).waitFor({ state: "visible", timeout: 20000 });
  await sleep(1200);
  endFlow();

  const video = page.video();
  await context.close();
  await browser.close();

  const sessionWebm = await video.path();
  const session = path.join(RAW, "session.webm");
  fs.renameSync(sessionWebm, session);

  // Cut each flow's clip from the session and transcode to H.264 30 fps (no audio).
  for (const f of flows) {
    const out = path.join(RAW, `${f.id}.mp4`);
    const dur = f.clip_end_seconds - f.clip_start_seconds;
    execFileSync("ffmpeg", [
      "-y", "-loglevel", "error", "-ss", String(f.clip_start_seconds), "-i", session, "-t", dur.toFixed(3),
      "-an", "-r", "30", "-c:v", "libx264", "-pix_fmt", "yuv420p", "-crf", "18", "-preset", "medium", out,
    ]);
    f.clip_file = path.basename(out);
    f.clip_seconds = round1(dur * 1000) / 1000;
  }

  const out = {
    recorded: true,
    source: "Playwright Chromium, live app at LIVE_WEB_URL (URL not stored here)",
    viewport: VIEW,
    device_scale_factor: 2,
    flows: flows.map((f) => ({ id: f.id, clip: f.clip_file, clip_seconds: f.clip_seconds, events: f.events })),
  };
  fs.writeFileSync(path.join(PROMO, "cursor-path.json"), JSON.stringify(out, null, 2));
  console.log(`recorded ${flows.length} flows -> raw/*.mp4, cursor-path.json`);
  for (const f of flows) console.log(`  ${f.id}: ${f.clip_seconds}s, ${f.events.length} events`);
}

main().catch((err) => {
  console.error("Recording failed:", err.message);
  process.exit(1);
});
