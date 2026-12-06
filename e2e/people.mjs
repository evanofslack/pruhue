// People and what they say to each other: Iris logs a night with a note, Otto
// finds her row under it, reacts and replies (Iris's bell shows it, she answers, and is warned before undoing it),
// tags her with @ (the reply links to her page; her bell says he mentioned her), opens her page from her name and
// sees her night there; Iris finds her own page from the menu.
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

// Otto replies, then fixes a word
await row.locator(btn("Reply")).click();
await otto.fill('[aria-label="Reply to Iris"]', "Beautifull");
await otto.click(btn("Send"));
const replies = row.locator('[aria-label="Replies"]');
await replies.locator("text=Beautifull").waitFor();
check("Otto's reply shows under Iris's night", true);
await replies.locator('button[aria-label="Edit"]').click();
await otto.fill('[aria-label="Your reply"]', "Beautiful");
await otto.click(btn("Save"));
await replies.locator("text=(edited)").waitFor();
check("he can fix it", (await replies.locator("li").first().textContent()).includes("Beautiful (edited)"));
await shot(otto, "people-replies");

// Iris's bell has a dot; it lists both and opens her night at them
await iris.goto(URL);
const bell = iris.locator('button[aria-label^="Activity"]');
await iris.waitForSelector('button[aria-label="Activity, 2 new"]');
check("Iris's bell says 2 new", true);
await bell.click();
const feed = iris.locator('[role=dialog] [aria-label="Activity"]');
await feed.locator("li", { hasText: "Beautiful" }).waitFor();
check("it lists Otto's reply and reaction", (await feed.locator("li").count()) === 2);
await shot(iris, "people-activity");
await feed.locator("li", { hasText: "Beautiful" }).click();
await iris.waitForURL(/\/night\?d=.*#s-\d+/);
await iris.waitForSelector('button[aria-label="Activity"]');
check("opening it clears the dot", (await iris.locator("[data-unread]").count()) === 0);

// Iris sees both; she answers; undoing the night warns it takes them too
await iris.locator('button[aria-label^="Sparkles:"]').waitFor();
await iris.locator('[aria-label="Replies"] >> text=Beautiful').waitFor();
await iris.locator(btn("Reply")).click();
await iris.fill('[aria-label="Reply to your night"]', "Thanks Otto!");
await iris.click(btn("Send"));
await iris.locator('[aria-label="Replies"] >> text=Thanks Otto!').waitFor();
check("Iris answers under her own night", true);
await iris.click('button[aria-label="Undo"]');
check(
    "undo warns about the replies and reaction",
    await iris.locator("text=It also removes 2 replies and 1 reaction").isVisible(),
);
await iris.click(btn("Keep it"));
await iris.locator("text=It also removes").waitFor({ state: "detached" });

// Otto tags Iris: @Ir offers her above the box, picking her writes her name
await row.locator(btn("Reply")).click();
const box = otto.locator('[aria-label="Reply to Iris"]');
await box.pressSequentially("So bright @Ir");
const pickIris = otto.locator('[aria-label="People to tag"] [aria-label="Tag Iris"]');
await pickIris.waitFor();
const [boxAt, listAt] = [await box.boundingBox(), await pickIris.boundingBox()];
check("the @ list opens above the box", listAt.y + listAt.height <= boxAt.y + 1);
check("with a big row to tap", listAt.height >= 44);
await shot(otto, "people-mention-picker");
await pickIris.click();
check("picking her writes her name", (await box.inputValue()) === "So bright @Iris ");
await box.pressSequentially("look");
await otto.click(btn("Send"));
const tagLink = replies.locator('a:text-is("@Iris")');
await tagLink.waitFor();
check("the reply links to Iris's page", /\/person\?id=\d+$/.test(await tagLink.getAttribute("href")));
await shot(otto, "people-mention");

// (no "1 new" here: times are kept to the second, and she opened the bell moments ago)
await iris.goto(URL);
await bell.click();
const mention = feed.locator("li", { hasText: "mentioned you" });
await mention.waitFor();
check("Iris's bell says Otto mentioned her", (await mention.textContent()).includes("Otto"));
check("and shows it once, not as a reply too", (await feed.locator("li", { hasText: "So bright" }).count()) === 1);
check("with her name written out", (await mention.textContent()).includes("So bright @Iris look"));
await shot(iris, "people-mention-activity");
await mention.click();
await iris.waitForURL(/\/night\?d=.*#s-\d+/);
await iris.locator('[aria-label="Replies"] a:text-is("@Iris")').waitFor();
check("it opens the night at the reply", true);

await row.locator('a:text-is("Iris")').first().click(); // her name; her reply under it links too
await otto.waitForURL(/\/person\?id=\d+/);
await otto.waitForSelector('h1:text-is("Iris")');
check("Otto opens Iris's page from her name", true);
check("her page shows her note", await otto.locator("text=Like a lantern tonight").isVisible());
check("and her nights seen, in the header", await otto.locator('header p:text-is("1 night")').isVisible());
check("and no practice link", (await otto.locator('main a[href="/prudle"]').count()) === 0);
await shot(otto, "people-person");

// Iris's own page is in the menu
await iris.click("[aria-label=Account]");
await iris.click("text=Your page");
await iris.waitForSelector('h1:text-is("You")');
check("Iris finds her own page in the menu", await iris.locator('header p:text-is("1 night")').isVisible());

for (const [who, p] of [
    ["Iris", iris],
    ["Otto", otto],
]) {
    check(`no page errors for ${who}`, p.errors.length === 0, p.errors.join("; "));
}
await browser.close();
finish();
