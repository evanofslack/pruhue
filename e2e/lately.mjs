// Lately and everyone else when a lot of people saw a night (two nights ago,
// which no other script logs): five people log it, and a sixth finds them in
// Lately as one row that scrolls on its own (the page never scrolls
// sideways), and under the night as four rows and "N more people", which a
// link to one of the hidden ones opens.
import { execFileSync } from "node:child_process";
import { URL, btn, check, finish, launch, open, shot, sideways } from "./lib.mjs";

const invite = () =>
    "/invite?" +
    execFileSync(process.env.BIN, ["invite", "-no-qr"], { encoding: "utf8" })
        .trim()
        .split("\n")
        .pop()
        .split("?")[1];

async function person(browser, name) {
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
    await p.goto(URL + invite());
    await p.fill("input[autocomplete=given-name]", name);
    await p.click(btn("Create passkey"));
    await p.waitForSelector("[aria-label=Account]");
    return p;
}

const browser = await launch();
const addDays = (d, n) => {
    const t = new Date(`${d}T12:00:00Z`);
    t.setUTCDate(t.getUTCDate() + n);
    return t.toISOString().slice(0, 10);
};
let night;
const names = ["Lark", "Moss", "Nell", "Oren", "Pia"];
for (const name of names) {
    const p = await person(browser, name);
    night ??= `${URL}/night?d=${addDays((await (await p.request.get(`${URL}/api/v1/meta`)).json()).tonight, -2)}`;
    await p.goto(night);
    await p.click(btn("I saw it"));
    await p.waitForSelector("text=You saw it");
    check(`${name} logs the night without the page going sideways`, !(await sideways(p)));
    await p.context().close();
}

const viewer = await person(browser, "Quin");
await viewer.goto(URL);
await viewer.waitForSelector("#lately >> text=Pia saw it");
const chips = viewer.locator("#lately li");
const tops = await chips.evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)));
check("Lately is one row", tops.length >= names.length && new Set(tops).size === 1, tops.join(" "));
check("it scrolls on its own, not the page", !(await sideways(viewer)));
await shot(viewer, "lately-row");

await viewer.goto(night);
const everyone = viewer.locator('[aria-label="Everyone else"] li');
await everyone.first().waitFor();
check("the night shows four of everyone else", (await everyone.count()) === 4);
const more = viewer.getByRole("button", { name: /^\d+ more (person|people)$/ });
check("and how many more", (await more.count()) === 1);
await more.click();
check("which opens them all", (await everyone.count()) >= names.length);

// a link to someone past the fourth (the bell's #s-{id}) opens the list itself
const ids = await everyone.evaluateAll((els) => els.map((e) => e.id));
await viewer.goto(`${night}#${ids[ids.length - 1]}`);
await viewer.locator(`#${ids[ids.length - 1]}`).waitFor();
check("a link to the last of them opens the list", (await everyone.count()) === ids.length);

await browser.close();
finish();
