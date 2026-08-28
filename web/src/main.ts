import { MSG, decode, frame } from "./net";
import { Render, type Snap } from "./render";

const name = "s" + Math.floor(Math.random() * 10000);
const proto = location.protocol === "https:" ? "wss" : "ws";
const ws = new WebSocket(`${proto}://${location.host}/ws`);
ws.binaryType = "arraybuffer";

let myId = 0;
let prev: Snap | null = null;
let cur: Snap | null = null;
let prevAt = 0;
let curAt = 0;

const sendJoin = () => ws.send(frame(MSG.Join, "Join", { name }));
ws.onopen = sendJoin;

ws.onmessage = (ev) => {
  const f = new Uint8Array(ev.data);
  if (f[0] === MSG.Welcome) {
    myId = decode("Welcome", f.subarray(1)).id;
  } else if (f[0] === MSG.Snapshot) {
    prev = cur;
    prevAt = curAt;
    cur = decode("Snapshot", f.subarray(1));
    curAt = performance.now();
  }
};

let angle = 0;
let boost = false;
addEventListener("mousemove", (e) => {
  angle = Math.atan2(e.clientY - innerHeight / 2, e.clientX - innerWidth / 2);
});
addEventListener("mousedown", () => (boost = true));
addEventListener("mouseup", () => (boost = false));
addEventListener("keydown", (e) => {
  if (e.code === "Space") boost = true;
});
addEventListener("keyup", (e) => {
  if (e.code === "Space") boost = false;
});

const death = document.getElementById("death")!;
death.onclick = () => {
  sendJoin();
  death.style.display = "none";
};

void (async () => {
  const render = new Render();
  await render.init();
  const hud = document.getElementById("hud")!;

  // input at 12.5 Hz — ponytail: fixed-rate input; send-on-change when server load says so
  setInterval(() => {
    if (ws.readyState === 1) ws.send(frame(MSG.Input, "Input", { angle, boost }));
  }, 80);

  render.app.ticker.add(() => {
    if (!cur) return;
    const span = Math.max(curAt - prevAt, 1);
    const alpha = Math.min(1, Math.max(0, (performance.now() - 100 - prevAt) / span));
    render.update(cur, prev, alpha, myId);
    hud.textContent = `length ${Math.floor(cur.me.mass)}`;
    if (!cur.me.alive) death.style.display = "flex";
  });
})();
