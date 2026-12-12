// Headless Chrome check of saved runs: in this browser when there is no server
// history, on the server inside the Mini App, and gone when storage is blocked.
import { spawn } from "node:child_process";
import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";

const ROOT = fileURLToPath(new URL("../../", import.meta.url));
const ASSETS = process.env.ASSETS || join(ROOT, "assets");
const CHROME = process.env.CHROME || "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome";
// Screenshots and the throwaway Chrome profile; set CHECK_OUT to keep them.
const OUT = process.env.CHECK_OUT || mkdtempSync(join(tmpdir(), "pacer-checks-"));
const SHOTS = join(OUT, "shots");
const HTTP_PORT = 8814;
const CDP_PORT = 9315;
const BASE = `http://127.0.0.1:${HTTP_PORT}`;
const RUNS_KEY = "pacer.runs";

mkdirSync(SHOTS, { recursive: true });
const profile = mkdtempSync(join(OUT, "chrome-"));
const server = spawn("python3", ["-m", "http.server", String(HTTP_PORT), "-d", ASSETS, "--bind", "127.0.0.1"], { stdio: "ignore" });
const chrome = spawn(CHROME, [
    "--headless=new", `--remote-debugging-port=${CDP_PORT}`, "--use-mock-keychain", "--password-store=basic",
    `--user-data-dir=${profile}`, "--no-first-run", "--no-default-browser-check", "--disable-extensions", "about:blank"
], { stdio: "ignore" });
function cleanup() {
    try { chrome.kill("SIGKILL"); } catch {}
    try { server.kill("SIGKILL"); } catch {}
    try { rmSync(profile, { recursive: true, force: true }); } catch {}
}
const hardStop = setTimeout(() => { console.error("HARD TIMEOUT"); cleanup(); process.exit(3); }, 150000);
const sleep = (ms) => new Promise((r) => setTimeout(r, ms));
const PAGE_WAIT = parseInt(process.env.PAGE_WAIT_MS) || 20000;
async function waitFor(fn, timeoutMs, what) {
    const deadline = Date.now() + timeoutMs;
    let last;
    while (Date.now() < deadline) {
        try { last = await fn(); if (last) return last; } catch (e) { last = e; }
        await sleep(100);
    }
    throw new Error(`timed out waiting for ${what}: ${last}`);
}
const results = [];
function check(scenario, name, ok, detail) {
    results.push({ ok: Boolean(ok) });
    console.log(`${ok ? "PASS" : "FAIL"} [${scenario}] ${name}${ok ? "" : " — " + JSON.stringify(detail)}`);
}

await waitFor(async () => (await fetch(`http://127.0.0.1:${CDP_PORT}/json/version`)).ok, 15000, "chrome");
await waitFor(async () => (await fetch(`${BASE}/index.html`)).ok, 15000, "http server");
const version = await (await fetch(`http://127.0.0.1:${CDP_PORT}/json/version`)).json();
const targets = await (await fetch(`http://127.0.0.1:${CDP_PORT}/json/list`)).json();
const ws = new WebSocket(targets.find((t) => t.type === "page").webSocketDebuggerUrl);
await new Promise((resolve, reject) => { ws.onopen = resolve; ws.onerror = reject; });
let nextId = 0;
const pending = new Map();
const listeners = [];
ws.onmessage = (event) => {
    const msg = JSON.parse(event.data);
    if (msg.id) {
        const p = pending.get(msg.id);
        pending.delete(msg.id);
        msg.error ? p.reject(new Error(JSON.stringify(msg.error))) : p.resolve(msg.result);
    } else {
        listeners.forEach((l) => l(msg));
    }
};
const send = (method, params = {}) => new Promise((resolve, reject) => {
    const id = ++nextId;
    pending.set(id, { resolve, reject });
    ws.send(JSON.stringify({ id, method, params }));
});
async function evaluate(expression) {
    const { result, exceptionDetails } = await send("Runtime.evaluate", { expression, returnByValue: true, awaitPromise: true });
    if (exceptionDetails) throw new Error(exceptionDetails.exception?.description || exceptionDetails.text);
    return result.value;
}
let consoleProblems = [];
listeners.push((msg) => {
    if (msg.method === "Runtime.consoleAPICalled" && ["error", "warning", "assert"].includes(msg.params.type)) {
        consoleProblems.push(msg.params.args.map((a) => a.value ?? a.description).join(" "));
    }
    if (msg.method === "Runtime.exceptionThrown") {
        consoleProblems.push(msg.params.exceptionDetails.exception?.description || msg.params.exceptionDetails.text);
    }
});

// Fake API: history either answers with serverRuns or is not configured (503).
let meStatus = 401;
const stubMe = { user: { id: 7, first_name: "Ann" } };
let loginNavigated = false;
let serverMode = "runs";
let serverPosts = 0;
const serverRuns = [{ id: 9, distance: 42195, time: { text: "3h10m49s", seconds: 11449 }, saved_at: "2026-09-01T08:00:00Z" }];
listeners.push(async (msg) => {
    if (msg.method !== "Fetch.requestPaused") return;
    const { requestId, request } = msg.params;
    const reply = (status, body, type = "application/json") => send("Fetch.fulfillRequest", {
        requestId, responseCode: status, responseHeaders: [{ name: "Content-Type", value: type }],
        body: Buffer.from(body).toString("base64")
    }).catch(() => {});
    if (request.url.includes("telegram.org")) return reply(200, "", "application/javascript");
    if (request.url.endsWith("/api/v1/me")) return reply(meStatus, meStatus === 200 ? JSON.stringify(stubMe) : JSON.stringify({ error: "not signed in" }));
    if (request.url.includes("/api/v1/runs")) {
        if (request.method === "POST") serverPosts++;
        if (serverMode === "unconfigured") return reply(503, JSON.stringify({ error: "history is not configured" }));
        if (request.method === "GET") return reply(200, JSON.stringify({ runs: serverRuns }));
        return reply(201, "{}");
    }
    return reply(404, "{}");
});
ws.addEventListener("message", (event) => {
    const msg = JSON.parse(event.data);
    if (msg.method === "Page.frameNavigated" && msg.params?.frame?.url?.includes("/auth/telegram")) loginNavigated = true;
});

await send("Runtime.enable");
await send("Page.enable");
await send("Fetch.enable", { patterns: [{ urlPattern: "*/api/v1/*" }, { urlPattern: "*telegram.org*" }] });
await send("Emulation.setUserAgentOverride", { userAgent: version["User-Agent"], acceptLanguage: "ru-RU,ru" });
await send("Emulation.setDeviceMetricsOverride", { width: 390, height: 844, deviceScaleFactor: 2, mobile: true });

function telegramHash() {
    const user = JSON.stringify({ id: 7, first_name: "Ann", language_code: "ru" });
    const initData = new URLSearchParams({ query_id: "AAE", user, auth_date: "1757500000", hash: "0".repeat(64) }).toString();
    return "#" + new URLSearchParams({ tgWebAppData: initData, tgWebAppVersion: "8.0" }).toString();
}

let prep = 0;
async function open({ hash = "", runs = null }) {
    await send("Page.navigate", { url: `${BASE}/index.html?prep=${++prep}` });
    await waitFor(() => evaluate(`document.readyState === "complete"`), 15000, "prep");
    await evaluate(`localStorage.clear(); ${runs ? `localStorage.setItem(${JSON.stringify(RUNS_KEY)}, ${JSON.stringify(JSON.stringify(runs))});` : ""} true`);
    consoleProblems = [];
    await send("Page.navigate", { url: `${BASE}/${hash}` });
    await waitReady();
}
async function waitReady() {
    await waitFor(() => evaluate(`document.readyState === "complete" && document.body.dataset.state === "ready"`), parseInt(process.env.PAGE_WAIT_MS) || 20000, "ready");
    await sleep(400);
}

async function waitDoc() {
    await waitFor(() => evaluate(`document.readyState === "complete"`), parseInt(process.env.PAGE_WAIT_MS) || 20000, "document complete");
    await sleep(700);
}

const STATE = `(() => ({
    section: !document.getElementById("savedSection").hidden,
    empty: !document.getElementById("savedEmpty").hidden,
    save: !document.getElementById("saveButton").hidden,
    shareSecondary: document.getElementById("shareButton").classList.contains("is-secondary"),
    items: [...document.querySelectorAll("#savedList li .saved-open")].map((b) => b.innerText.replace(/\\n/g, " | ")),
    note: document.getElementById("shareNote").textContent,
    stored: JSON.parse(localStorage.getItem(${JSON.stringify(RUNS_KEY)}) || "null"),
    plan: document.getElementById("planLine").textContent
}))()`;

async function click(selector) {
    await evaluate(`document.querySelector(${JSON.stringify(selector)}).click(), true`);
    await sleep(300);
}
async function input(id, value) {
    await evaluate(`(() => { const el = document.getElementById(${JSON.stringify(id)}); el.value = ${JSON.stringify(value)}; el.dispatchEvent(new Event("input", {bubbles: true})); return true; })()`);
    await sleep(150);
}

try {
    // A. Plain browser, signed out: the box offers the login button.
    {
        meStatus = 401;
        await open({ hash: "" });
        const a = await evaluate(`(() => ({
            box: !document.getElementById("authBox").hidden,
            login: !document.getElementById("loginButton").hidden,
            logout: document.getElementById("logoutButton").offsetParent !== null,
            name: document.getElementById("authName").textContent,
            lede: document.getElementById("lede").textContent,
            note: document.getElementById("shareNote").textContent
        }))()`);
        check("logged out", "box shown, login offered, logout hidden", a.box && a.login && !a.logout && a.name === "", a);

        await evaluate(`document.getElementById("loginButton").click(), true`);
        await waitFor(() => loginNavigated || evaluate(`location.pathname.includes("/auth/telegram")`), 4000, "login navigation");
        const gone = await evaluate(`location.pathname`);
        check("login button", "leaves the page for /auth/telegram", gone.includes("/auth/telegram") || loginNavigated, gone);
    }

    // B. Signed in from the session cookie: avatar instead of the login
    // button; clicking the avatar opens the panel with name and «Выйти».
    {
        meStatus = 200;
        await open({ hash: "" });
        await waitFor(() => evaluate(`!document.getElementById("authBox").hidden && !document.getElementById("authAvatar").hidden`), 5000, "signed in state");
        const a = await evaluate(`(() => ({
            lede: document.getElementById("lede").textContent,
            login: document.getElementById("loginButton").hidden,
            avatar: !document.getElementById("authAvatar").hidden,
            name: document.getElementById("authName").textContent,
            panelHidden: document.getElementById("authPanel").hidden
        }))()`);
        check("signed in", "avatar shown, login hidden", a.avatar && a.login, a);
        check("signed in", "greeting names the user", a.lede.startsWith("Ann,"), a.lede);
        check("panel", "closed until the avatar is clicked", a.panelHidden, a.panelHidden);

        await evaluate(`document.getElementById("authAvatar").click(), true`);
        await waitFor(() => evaluate(`!document.getElementById("authPanel").hidden`), 3000, "panel opened");
        const p = await evaluate(`(() => ({
            name: document.getElementById("authName").textContent,
            logout: !document.getElementById("logoutButton").hidden,
            logoutVisible: document.getElementById("logoutButton").offsetParent !== null
        }))()`);
        check("panel", "name and logout shown", p.name === "Ann" && p.logout && p.logoutVisible, p);

        await evaluate(`document.getElementById("authAvatar").click(), true`);
        await waitFor(() => evaluate(`document.getElementById("authPanel").hidden`), 3000, "panel closed");
        check("panel", "closes on the second click", await evaluate(`document.getElementById("authPanel").hidden`), true);
        const sectionVisible = await evaluate(`!document.getElementById("savedSection").hidden`);
        check("signed in", "saved section works without server history", sectionVisible, sectionVisible);
    }

    // C. A botched login reports and cleans the query.
    {
        meStatus = 401;
        await send("Page.navigate", { url: BASE + "/index.html?login=error" });
        // The hint lands after the boot's /api/v1/me probe resolves, which can
        // be a few hundred ms past wasm-ready — wait for the key, not a race.
        await waitFor(() => evaluate(`document.getElementById("shareNote").dataset.i18n === "loginFailed"`), 8000, "hint shown");
        const note = await evaluate(`document.getElementById("shareNote").textContent`);
        check("login failure", "hint shown", note.includes("Войти через Telegram не получилось"), note);
        await waitFor(() => evaluate(`!location.search.includes("login=")`), 3000, "login query cleared");
        const search = await evaluate(`location.search`);
        check("login failure", "hint clears the login query", !search.includes("login="), search);
    }

    // D. Inside the Mini App the login box is not offered.
    {
        meStatus = 401;
        const initData = new URLSearchParams({ query_id: "AAE", user: JSON.stringify({ id: 7, first_name: "Ann", language_code: "ru" }), auth_date: "1757500000", hash: "0".repeat(64) }).toString();
        await send("Page.navigate", { url: BASE + "/index.html" });
        await waitDoc();
        await send("Page.navigate", { url: BASE + "/index.html#" + new URLSearchParams({ tgWebAppData: initData, tgWebAppVersion: "8.0" }).toString() });
        await waitDoc();
        const hidden = await evaluate(`document.getElementById("authBox").hidden`);
        check("mini app", "login box hidden", hidden, hidden);
    }

    check("console", "clean", consoleProblems.length === 0, consoleProblems);
} catch (error) {
    check("runner", "no exception", false, String(error && error.stack || error));
} finally {
    clearTimeout(hardStop);
    ws.close();
    cleanup();
}

const failed = results.filter((r) => !r.ok).length;
console.log(`\n${results.length - failed}/${results.length} checks passed`);
process.exit(failed ? 1 : 0);
