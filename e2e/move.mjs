// Moving to a new address (MOVED_FROM): someone signs up on the old address,
// the server restarts with BASE_URL on the new one, and the old address's
// "Move my account" gives them a passkey there, as the same person. Runs its
// own server on :8096; old.localhost is loopback in Chrome, a second site.
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { btn, check, finish, launch, open } from "./lib.mjs";

const PORT = "8096";
const OLD = `http://old.localhost:${PORT}`;
const NEW = `http://localhost:${PORT}`;
const db = join(mkdtempSync(join(tmpdir(), "prulights-move-")), "move.db");
const base = {
    ...process.env,
    DATABASE_PATH: db,
    PORT,
    METRICS_ADDR: "",
    SCRAPE_ENABLED: "false",
    LLM_API_KEY: "",
    SIGNUP_CODE: "",
    STATIC_DIR: "../web/out",
};

let server;
process.on("exit", () => server?.kill());
async function serve(env) {
    if (server) {
        const done = new Promise((r) => server.once("exit", r));
        server.kill();
        await done;
    }
    server = spawn(process.env.BIN, ["serve"], { env: { ...base, ...env }, stdio: "ignore" });
    for (let i = 0; i < 50; i++) {
        try {
            if ((await fetch(`${NEW}/readyz`)).ok) return;
        } catch {}
        await new Promise((r) => setTimeout(r, 200));
    }
    throw new Error("server didn't start");
}

// before: the site lives at the old address
await serve({ BASE_URL: OLD });
const out = execFileSync(process.env.BIN, ["invite", "-no-qr"], {
    encoding: "utf8",
    env: { ...base, BASE_URL: OLD },
});
const invite = out.trim().split("\n").pop();

const browser = await launch();
const p = await open(browser, { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true });
const cdp = await p.context().newCDPSession(p);
await cdp.send("WebAuthn.enable");
await cdp.send("WebAuthn.addVirtualAuthenticator", {
    options: {
        protocol: "ctap2",
        transport: "internal",
        hasResidentKey: true,
        hasUserVerification: true,
        isUserVerified: true,
        automaticPresenceSimulation: true,
    },
});
const me = async () =>
    await p.evaluate(() => fetch("/api/v1/me").then((r) => (r.status === 200 ? r.json() : null)));

await p.goto(invite);
await p.fill("input[autocomplete=given-name]", "Nana");
await p.click(btn("Create passkey"));
await p.waitForURL(`${OLD}/`);
const before = await me();
check("signs up on the old address", before?.name === "Nana");

// after: BASE_URL is the new address and the old one is MOVED_FROM
await serve({ BASE_URL: NEW, MOVED_FROM: OLD });
// /meta is cached for a minute; a real move waits that out
await cdp.send("Network.enable");
await cdp.send("Network.clearBrowserCache");
await p.goto(`${NEW}/`);
await p.waitForLoadState("networkidle");
check("the old passkey isn't signed in on the new address", (await me()) === null);
check("no banner on the new address", (await p.locator("[aria-label='We moved']").count()) === 0);

await p.goto(`${OLD}/`);
await p.waitForSelector("[aria-label='We moved']");
check("the old address is still signed in", (await me())?.id === before.id);
// sign out to move from a fresh sign-in with the old passkey
await p.evaluate(() =>
    fetch("/api/v1/auth/logout", { method: "POST", headers: { "Content-Type": "application/json" } }),
);
await p.reload();
await p.click(`[aria-label='We moved'] ${btn("Sign in")}`);
await p.waitForSelector(btn("Move my account"));
check("signs in with the old passkey on the old address", (await me())?.id === before.id);

await p.click(btn("Move my account"));
await p.waitForURL(`${NEW}/invite?t=*`);
await p.click(btn("Create passkey"));
await p.waitForURL(`${NEW}/`);
const after = await me();
check("moved to the new address as the same person", after?.id === before.id && after?.name === "Nana");

// and the new passkey signs in there again
await p.evaluate(() =>
    fetch("/api/v1/auth/logout", { method: "POST", headers: { "Content-Type": "application/json" } }),
);
await p.goto(`${NEW}/login`);
await p.click(btn("Sign in with passkey"));
await p.waitForURL(`${NEW}/`);
check("the new passkey signs in on the new address", (await me())?.id === before.id);

await browser.close();
server.kill();
finish();
