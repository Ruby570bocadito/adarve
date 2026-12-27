// capturas.mjs rehace las imágenes de docs/assets con el equipo ficticio de
// scripts/demo: no lee nada del equipo en el que se ejecuta.
//
//   node scripts/demo/capturas.mjs [--out carpeta] [ruta de Chrome, Chromium o Edge]
//
// Necesita Go, Node 22 o posterior y un navegador Chromium.
import { spawn, execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath, pathToFileURL } from "node:url";

const SHOTS = [
  { file: "consola.png", hash: "#/resumen" },
  { file: "consola-oscura.png", hash: "#/resumen", dark: true },
  { file: "consola-plan.png", hash: "#/plan" },
  { file: "consola-exposicion.png", hash: "#/exposicion" },
  { file: "consola-plano.png", hash: "#/resumen", design: "plano" },
  { file: "consola-parte.png", hash: "#/resumen", design: "parte" },
  { file: "informe.png", report: "informe.html" },
];
const SIZE = { width: 1280, height: 860 };

const args = process.argv.slice(2);
const repo = resolve(dirname(fileURLToPath(import.meta.url)), "../..");
const at = args.indexOf("--out");
const out = at < 0 ? join(repo, "docs/assets") : resolve(args.splice(at, 2)[1]);
const chromePath = [
  args[0], process.env.CHROME,
  "C:/Program Files/Google/Chrome/Application/chrome.exe",
  "C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe",
  "/usr/bin/google-chrome", "/usr/bin/chromium", "/usr/bin/chromium-browser",
  "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
].find((c) => c && existsSync(c));
if (!chromePath) throw new Error("no encuentro Chrome: pásalo como argumento o en la variable CHROME");

const work = mkdtempSync(join(tmpdir(), "adarve-capturas-"));
const running = [];
const start = (cmd, params) => {
  const p = spawn(cmd, params, { stdio: ["ignore", "pipe", "pipe"] });
  running.push(p);
  return p;
};
/** Espera a que un programa escriba algo que cumpla re, por cualquiera de sus salidas. */
const says = (p, re) => new Promise((ok, fail) => {
  let text = "";
  const read = (d) => {
    text += d;
    const m = text.match(re);
    if (m) ok(m[1]);
  };
  p.stdout.on("data", read);
  p.stderr.on("data", read);
  p.on("exit", (code) => fail(new Error(`${p.spawnfile} terminó (${code}): ${text}`)));
});

try {
  // Se compila antes: "go run" deja un proceso hijo que no siempre se cierra con él.
  const demo = join(work, process.platform === "win32" ? "demo.exe" : "demo");
  execFileSync("go", ["build", "-o", demo, "./scripts/demo"], { cwd: repo, stdio: "inherit" });
  execFileSync(demo, ["-out", work]);
  const site = await says(start(demo, ["-serve", "127.0.0.1:0"]), /(http:\/\/127\.0\.0\.1:\d+\/\S*)/);

  // Un navegador sin ventana, manejado por su protocolo de depuración.
  const address = await says(start(chromePath, [
    "--headless=new", "--remote-debugging-port=0", `--user-data-dir=${join(work, "perfil")}`,
    "--hide-scrollbars", "--no-first-run", "--no-default-browser-check", "about:blank",
  ]), /DevTools listening on (ws:\S+)/);
  const ws = new WebSocket(address);
  await new Promise((ok, fail) => { ws.onopen = ok; ws.onerror = fail; });
  const waiting = new Map(), loaded = new Map();
  ws.onmessage = ({ data }) => {
    const msg = JSON.parse(data);
    if (msg.method === "Page.loadEventFired") loaded.get(msg.sessionId)?.();
    const call = waiting.get(msg.id);
    waiting.delete(msg.id);
    if (call) msg.error ? call.fail(new Error(msg.error.message)) : call.ok(msg.result);
  };
  let id = 0;
  const send = (method, params = {}, sessionId) => new Promise((ok, fail) => {
    waiting.set(++id, { ok, fail });
    ws.send(JSON.stringify({ id, method, params, sessionId }));
  });

  // Cada imagen en su pestaña, todas a la vez.
  mkdirSync(out, { recursive: true });
  await Promise.all(SHOTS.map(async ({ file, hash, report, dark, design }) => {
    const { targetId } = await send("Target.createTarget", { url: "about:blank" });
    const { sessionId } = await send("Target.attachToTarget", { targetId, flatten: true });
    const tab = (method, params) => send(method, params, sessionId);
    await tab("Page.enable");
    await tab("Emulation.setDeviceMetricsOverride", { ...SIZE, deviceScaleFactor: 2, mobile: false });
    await tab("Emulation.setEmulatedMedia", { features: [
      { name: "prefers-color-scheme", value: dark ? "dark" : "light" }, { name: "prefers-reduced-motion", value: "reduce" },
    ] });
    // El diseño lo escribe el servidor en la página; aquí se cambia al vuelo, solo en esta pestaña.
    if (design) await tab("Page.addScriptToEvaluateOnNewDocument", { source: `new MutationObserver((_, o) => {
      if (document.documentElement) { document.documentElement.dataset.design = ${JSON.stringify(design)}; o.disconnect(); }
    }).observe(document, { childList: true })` });
    const done = new Promise((ok) => loaded.set(sessionId, ok));
    await tab("Page.navigate", { url: report ? pathToFileURL(join(work, report)).href : site + hash });
    await done;
    await new Promise((ok) => setTimeout(ok, 2500)); // los datos y los tipos de letra
    const { data } = await tab("Page.captureScreenshot", { format: "png" });
    writeFileSync(join(out, file), Buffer.from(data, "base64"));
    console.log(join(out, file));
  }));
  ws.close();
} finally {
  for (const p of running) {
    p.removeAllListeners("exit");
    p.kill();
  }
  // En Windows, el navegador tarda un poco en soltar sus ficheros.
  try { rmSync(work, { recursive: true, force: true, maxRetries: 20, retryDelay: 100 }); } catch { /* quedará en la carpeta temporal */ }
}
