// Usage: node cdp.mjs <outDir> ; drives headless Chrome through scripted steps.
import { spawn } from "node:child_process";
import fs from "node:fs";
const out = process.argv[2];
const chrome = spawn("/Applications/Google Chrome.app/Contents/MacOS/Google Chrome", ["--headless=new", "--disable-gpu", "--remote-debugging-port=9333", "--user-data-dir=" + fs.mkdtempSync("/tmp/cdp-"), "--window-size=1280,860", ...(process.env.CHROME_EXTRA ? process.env.CHROME_EXTRA.split(" ") : []), "about:blank"], { stdio: "ignore" });
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
let targets;
for (let i = 0; i < 40; i++) { try { targets = await (await fetch("http://127.0.0.1:9333/json")).json(); if (targets.find((t) => t.type === "page")) break; } catch {} await sleep(250); }
const ws = new WebSocket(targets.find((t) => t.type === "page").webSocketDebuggerUrl);
await new Promise((r) => (ws.onopen = r));
let id = 0; const pending = new Map();
ws.onmessage = (m) => { const d = JSON.parse(m.data); if (d.id && pending.has(d.id)) { pending.get(d.id)(d); pending.delete(d.id); } };
const send = (method, params = {}) => new Promise((r) => { const i = ++id; pending.set(i, r); ws.send(JSON.stringify({ id: i, method, params })); });
const evalJs = async (expression) => (await send("Runtime.evaluate", { expression, awaitPromise: true, returnByValue: true })).result?.result?.value;
const shot = async (name) => { const r = await send("Page.captureScreenshot", { format: "png" }); fs.writeFileSync(`${out}/${name}.png`, Buffer.from(r.result.data, "base64")); };
const go = async (url) => { await send("Page.navigate", { url }); await sleep(1800); };
const size = async (w, h, mobile = false) => send("Emulation.setDeviceMetricsOverride", { width: w, height: h, deviceScaleFactor: 1, mobile });
await send("Page.enable"); await send("Runtime.enable");
const B = process.env.APP_BASE || "http://127.0.0.1:5199";
const steps = (await import(process.argv[3])).default;
await steps({ send, evalJs, shot, go, sleep, size, B });
ws.close(); chrome.kill();
process.exit(0);
