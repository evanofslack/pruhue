// People and what they say to each other: Iris logs a night with a note, Otto
// finds her row under it, reacts (Iris is warned before undoing it), opens her page from her name and sees her
// night there; Iris finds her own page from the menu.
import { execFileSync } from "node:child_process";
import { URL, btn, check, finish, launch, open, shot } from "./lib.mjs";

const invite = (...args) => {
    const out = execFileSync(process.env.BIN, ["invite", "-no-qr", ...args], { encoding: "utf8" });
    return "/invite?" + out.trim().split("\n").pop().split("?")[1];
};

async function person(browser, name, ...inviteArgs) {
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
    await p.goto(URL + invite(...inviteArgs));
    await p.fill("input[autocomplete=given-name]", name);
    await p.click(btn("Create passkey"));
    await p.waitForSelector("[aria-label=Account]");
    return p;
}

const addDays = (d, n) => {
    const t = new Date(`${d}T12:00:00Z`);
    t.setUTCDate(t.getUTCDate() + n);
    return t.toISOString().slice(0, 10);
};

const browser = await launch();
const iris = await person(browser, "Iris");
const otto = await person(browser, "Otto");
// a night inside the log window that the other scripts don't count
const tonight = (await (await iris.request.get(`${URL}/api/v1/meta`)).json()).tonight;
const night = `${URL}/night?d=${addDays(tonight, -4)}`;

// Iris saw it, with a note
await iris.goto(night);
await iris.click(btn("I saw it"));
await iris.waitForSelector("text=You saw it");
await iris.fill('[aria-label="Your note"]', "Like a lantern tonight");
await iris.click(btn("Save note"));
await iris.waitForSelector(btn("Save note"), { state: "detached" });

// Otto sees her under the night and reacts: a sheet of emoji on a phone
await otto.goto(night);
const row = otto.locator('[aria-label="Everyone else"] li', { hasText: "Iris" });
await row.waitFor();
await row.locator('button[aria-label="Add a reaction"]').click();
await otto.click('[role=dialog] button[aria-label="Sparkles"]');
const chip = row.locator('button[aria-label^="Sparkles:"]');
await chip.waitFor();
check("Otto's sparkles land on Iris's night", (await chip.getAttribute("aria-label")) === "Sparkles: Otto");
check("and show as his", (await chip.getAttribute("aria-pressed")) === "true");
await row.locator('button[aria-label="Add a reaction"]').click();
await otto.click('[role=dialog] button[aria-label="Red"]');
await row.locator('button[aria-label^="Red:"]').waitFor();
await shot(otto, "people-reactions");
await row.locator('button[aria-label^="Red:"]').click();
await row.locator('button[aria-label^="Red:"]').waitFor({ state: "detached" });
check("tapping his own chip takes it back", true);

// Iris sees it; undoing the night warns it takes the reaction too
await iris.reload();
await iris.locator('button[aria-label^="Sparkles:"]').waitFor();
await iris.click('button[aria-label="Undo"]');
check("undo warns about the reaction", await iris.locator("text=It also removes 1 reaction").isVisible());
await iris.click(btn("Keep it"));
await iris.locator("text=It also removes").waitFor({ state: "detached" });

await row.locator('a:text-is("Iris")').click();
await otto.waitForURL(/\/person\?id=\d+/);
await otto.waitForSelector('h1:text-is("Iris")');
check("Otto opens Iris's page from her name", true);
check("her page shows her note", await otto.locator("text=Like a lantern tonight").isVisible());
check(
    "and her nights seen",
    (await otto.locator("dt:text-is('Nights seen') + dd").textContent()) === "1",
);
await shot(otto, "people-person");

// Iris's own page is in the menu
await iris.click("[aria-label=Account]");
await iris.click("text=Your page");
await iris.waitForSelector('h1:text-is("You")');
check("Iris finds her own page in the menu", await iris.locator("text=Your colors").isVisible());

for (const [who, p] of [
    ["Iris", iris],
    ["Otto", otto],
]) {
    check(`no page errors for ${who}`, p.errors.length === 0, p.errors.join("; "));
}
await browser.close();
finish();
