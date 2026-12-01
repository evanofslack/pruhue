// Groups: Fay joins with the family code, Pete with no code (the public).
// They don't see each other's nights until Fay joins the public; when Pete
// goes private he vanishes for her, still sees her, and can't react or reply.
import { URL, btn, check, finish, launch, open, shot } from "./lib.mjs";

async function join(browser, name, code) {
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
    await p.goto(`${URL}/join`);
    await p.waitForSelector("input[autocomplete=given-name]");
    if (code) {
        await p.click(btn("Have a code?"));
        await p.fill("input[data-signup-code]", code);
    }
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

// settled waits for a switch to finish saving and its thumb to stop moving
const settled = async (sw) => {
    for (let i = 0; i < 50 && !(await sw.isEnabled()); i++) await sw.page().waitForTimeout(100);
    await sw.page().waitForTimeout(300);
};

const browser = await launch();
const fay = await join(browser, "Fay", "back bay lights");
const pete = await join(browser, "Pete", "");
const me = async (p) => await (await p.request.get(`${URL}/api/v1/me`)).json();
check("the family code joins family", (await me(fay)).group === "family");
check("no code joins the public", (await me(pete)).group === "public");

const tonight = (await (await fay.request.get(`${URL}/api/v1/meta`)).json()).tonight;
const night = `${URL}/night?d=${addDays(tonight, -5)}`;
for (const p of [fay, pete]) {
    await p.goto(night);
    await p.click(btn("I saw it"));
    await p.waitForSelector("text=You saw it");
}

// whether p sees name under the night (after a fresh load)
const sees = async (p, name) => {
    await p.goto(night);
    await p.waitForSelector("text=You saw it");
    await p.waitForLoadState("networkidle");
    return (await p.locator('[aria-label="Everyone else"] li', { hasText: name }).count()) > 0;
};
check("Fay doesn't see Pete", !(await sees(fay, "Pete")));
check("Pete doesn't see Fay", !(await sees(pete, "Fay")));

// Fay shows herself to everyone
const everyone = (p) => p.getByRole("switch", { name: "Show me to everyone" });
const photos = (p) => p.getByRole("switch", { name: "Include my photos" });
await fay.goto(`${URL}/settings`);
await everyone(fay).waitFor();
check("family starts off", !(await everyone(fay).isChecked()));
check("with no photos switch while off", (await photos(fay).count()) === 0);
await everyone(fay).click({ force: true });
await fay.waitForSelector("text=and you see theirs");
await settled(everyone(fay));
check("the switch stays on", await everyone(fay).isChecked());
await photos(fay).waitFor();
check("family's photos start in the family", !(await photos(fay).isChecked()));
await fay.waitForSelector("text=Only family sees your photos.");
await photos(fay).click({ force: true });
await fay.waitForSelector("text=Your photos go along with your nights.");
await settled(photos(fay));
check("Include my photos turns on", (await me(fay)).photos === true);
await shot(fay, "visibility-family");
check("Fay sees Pete", await sees(fay, "Pete"));
check("Pete sees Fay", await sees(pete, "Fay"));
const row = pete.locator('[aria-label="Everyone else"] li', { hasText: "Fay" });
check("Pete can react to Fay", (await row.locator('button[aria-label="Add a reaction"]').count()) === 1);

// Pete hides himself
await pete.goto(`${URL}/settings`);
await everyone(pete).waitFor();
check("public starts on", await everyone(pete).isChecked());
check("with photos on", await photos(pete).isChecked());
await everyone(pete).click({ force: true });
await pete.waitForSelector("text=No one sees your nights");
await settled(everyone(pete));
check("off stays off", !(await everyone(pete).isChecked()));
check("and the photos switch goes", (await photos(pete).count()) === 0);
check("off is private", (await me(pete)).private === true);
await shot(pete, "visibility-private");
check("Fay no longer sees Pete", !(await sees(fay, "Pete")));
check("Pete still sees Fay", await sees(pete, "Fay"));
check("but can't react", (await row.locator('button[aria-label="Add a reaction"]').count()) === 0);
check("or reply", (await row.locator(btn("Reply")).count()) === 0);

await browser.close();
finish();
