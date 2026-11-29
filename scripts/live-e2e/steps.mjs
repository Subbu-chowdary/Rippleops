import fs from "node:fs";
const b64 = (f) => fs.readFileSync(new URL(`./speech/${f}`, import.meta.url)).toString("base64");
export default async function ({ send, evalJs, shot, go, sleep, size, B }) {
  const realClick = async (selector) => {
    const r = await evalJs(`(()=>{const e=document.querySelector(${JSON.stringify(selector)});if(!e)return null;const b=e.getBoundingClientRect();return {x:b.x+b.width/2,y:b.y+b.height/2}})()`);
    if (!r) return false;
    for (const type of ["mouseMoved", "mousePressed", "mouseReleased"]) await send("Input.dispatchMouseEvent", { type, x: r.x, y: r.y, button: "left", clickCount: 1 });
    return true;
  };
  // The microphone: silence until window.__say(i) plays real speech (macOS `say`, 16 kHz) into the stream.
  const MIC = `(() => {
    const clips = ${JSON.stringify([b64("q1.wav"), b64("q2.wav"), b64("q4.wav")])};
    const real = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
    navigator.mediaDevices.getUserMedia = async (c) => {
      if (!c || !c.audio) return real(c);
      const ctx = new AudioContext(); await ctx.resume();
      const dest = ctx.createMediaStreamDestination();
      window.__say = async (i) => {
        const bin = atob(clips[i]); const u8 = new Uint8Array(bin.length); for (let k = 0; k < bin.length; k++) u8[k] = bin.charCodeAt(k);
        const buf = await ctx.decodeAudioData(u8.buffer);
        const src = ctx.createBufferSource(); src.buffer = buf; src.connect(dest);
        window.__speechStart = performance.now();
        src.onended = () => { window.__speechEnd = performance.now(); };
        src.start();
        return buf.duration;
      };
      return dest.stream;
    };
  })();`;
  await send("Page.addScriptToEvaluateOnNewDocument", { source: MIC });
  const log = (k, v) => console.log(k.padEnd(34), typeof v === "string" ? v : JSON.stringify(v));
  const status = () => evalJs(`document.querySelector('form [role=status]')?.innerText`);
  await size(1280, 900);
  await go(`${B}/login`);
  await evalJs(`(async()=>{const r=await fetch('/api/auth/login',{method:'POST',headers:{'Content-Type':'application/json','X-API-Key':'rippleops-dev-key'},body:JSON.stringify({email:'demo@rippleops.dev',password:'rippleops-demo'})});const d=await r.json();localStorage.setItem('rippleops.auth',JSON.stringify({token:d.token,user:d.user,org:d.org}));localStorage.setItem('rippleops.theme','light');sessionStorage.clear()})()`);
  await go(`${B}/app/ask`);
  for (let i = 0; i < 60; i++) { if (await evalJs(`!!document.querySelector('button[aria-label="Start Gemini Live"]')`)) break; await sleep(250); }
  log("engine radio present", await evalJs(`!!document.querySelector('[role=radiogroup][aria-label="Voice engine"]')`));
  log("start live (real click)", await realClick('button[aria-label="Start Gemini Live"]'));
  for (let i = 0; i < 40; i++) { const s = await status(); if (/Listening/.test(s || "")) break; await sleep(250); }
  log("status after start", await status());

  // Instrument: when does the reply start (UI shows 'Speaking') relative to the end of the spoken question?
  await evalJs(`window.__marks = {}; setInterval(() => { const s = document.querySelector('form [role=status]')?.innerText || ''; const t = performance.now(); if (/Thinking/.test(s) && !__marks.thinking) __marks.thinking = t; if (/Speaking/.test(s) && !__marks.speaking) __marks.speaking = t; }, 20);`);
  await evalJs(`window.__n0 = document.querySelectorAll('[role=log] article').length`);
  log("articles before (must be 0)", await evalJs(`__n0`));
  const dur = await evalJs(`__say(0)`);
  log("question spoken (s)", dur);
  let answered = false;
  for (let i = 0; i < 160 && !answered; i++) { await sleep(250); answered = await evalJs(`document.querySelectorAll('[role=log] article').length > __n0`); }
  for (let i = 0; i < 80; i++) { await sleep(250); if (/Listening/.test((await status()) || "")) break; }  // let the reply finish playing
  await sleep(1000);
  const m = await evalJs(`({ end: window.__speechEnd, thinking: __marks.thinking, speaking: __marks.speaking })`);
  log("speech end -> 'Thinking' (ms)", m.thinking && m.end ? Math.round(m.thinking - m.end) : "n/a");
  log("speech end -> 'Speaking' (ms)", m.speaking && m.end ? Math.round(m.speaking - m.end) : "n/a");
  log("answer card appeared", answered);
  log("heard (query card)", await evalJs(`document.querySelector('[role=log] section p')?.innerText`));
  log("answer text", await evalJs(`document.querySelector('[role=log] article p')?.innerText?.slice(0,260)`));
  log("source chips", await evalJs(`document.querySelectorAll('[role=log] article ul[aria-label=Sources] li').length`));
  log("Gemini Live chip", await evalJs(`/Gemini Live/.test(document.querySelector('[role=log] article')?.innerText||'')`));
  log("latency strip", await evalJs(`document.querySelector('[role=log] article')?.innerText.match(/Total[^\\n]*/)?.[0]`));
  await shot("100-real-answer");

  // Barge-in: ask again, then talk over the reply once it starts speaking.
  await evalJs(`window.__n1 = document.querySelectorAll('[role=log] article').length`);
  await evalJs(`__say(0)`);
  for (let i = 0; i < 120; i++) { await sleep(100); if (/Speaking/.test((await status()) || "")) break; }
  log("status when barging in", await status());
  await sleep(1200);
  await evalJs(`__say(2)`);
  for (let i = 0; i < 160; i++) { await sleep(250); if (await evalJs(`document.querySelectorAll('[role=log] article').length >= __n1 + 2`)) break; }
  for (let i = 0; i < 80; i++) { await sleep(250); if (/Listening/.test((await status()) || "")) break; }
  log("interrupted chip on a card", await evalJs(`/Interrupted/.test(document.querySelector('[role=log]')?.innerText||'')`));
  log("answer to the barge-in", await evalJs(`[...document.querySelectorAll('[role=log] article p')].at(-1)?.innerText?.slice(0,200)`));
  await shot("100b-real-bargein");

  // Second utterance: ask for a work order, confirm with the real button.
  await evalJs(`__say(1)`);
  let card = false;
  for (let i = 0; i < 160 && !card; i++) { await sleep(250); card = await evalJs(`!!document.querySelector('[aria-label="Work order awaiting confirmation"]')`); }
  log("work order card (real model)", card);
  log("card text", await evalJs(`document.querySelector('[aria-label="Work order awaiting confirmation"]')?.innerText.replace(/\\n+/g,' | ').slice(0,200)`));
  await shot("101-real-proposal");
  if (card) {
    await evalJs(`[...document.querySelectorAll('button')].find(b=>/^Create work order$/.test(b.textContent)&&!b.disabled)?.click()`); await sleep(400);
    await evalJs(`[...document.querySelectorAll('button')].find(b=>/Yes, create it/.test(b.textContent))?.click()`); await sleep(900);
    log("buttons right after confirm", await evalJs(`[...document.querySelectorAll('[aria-label="Work order awaiting confirmation"] button')].map(b=>b.textContent.trim()+(b.disabled?' (disabled)':' (enabled)')).join(', ')`));
    for (let i = 0; i < 120; i++) { await sleep(250); if (!(await evalJs(`!!document.querySelector('[aria-label="Work order awaiting confirmation"]')`))) break; }
    log("card gone after the reply ended", await evalJs(`!document.querySelector('[aria-label="Work order awaiting confirmation"]')`));
    log("confirmation text", await evalJs(`document.body.innerText.match(/Work order[^\\n]*(created|recorded)[^\\n]*/i)?.[0]`));
  }
  await shot("102-real-confirmed");
  log("console errors", await evalJs(`document.querySelector('[role=alert]')?.innerText || 'none'`));
}
