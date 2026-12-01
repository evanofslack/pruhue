// Practice Prudle on a phone. Signed out: the home card says what the game is
// and leads to /prudle: how to play, then rounds built ahead (4 or 5 past nights
// in date order, never a December 2026 cause), the easiest unplayed on top with
// the sticker. A right first guess is Called it; Show me is 0; six wrong guesses
// lose. The round ends on its total, the same nights for anyone else, kept over
// a reload. Signing in sends the round to the server: its card has your total
// and the round shows everyone's guesses. The December server has no practice card.
import { URL, btn, check, finish, launch, open, shot, sideways, views } from "./lib.mjs";

const DECEMBER = process.env.PRUDLE_URL || "http://localhost:8097";
const browser = await launch();
const p = await open(browser, views.phone);
const get = async (path) => (await p.request.get(`${URL}/api/v1${path}`)).json();

const tonight = (await get("/tonight")).date;
const palette = (await get("/palette")).colors;
const label = (k) => palette.find((c) => c.key === k).label;
const december = (await get("/lightings?from=2026-12-01&to=2026-12-31&fill=false")).lightings.map((l) =>
    l.cause.toLowerCase(),
);
const board = "p:has-text('Practice ·')";

// the night on the board: "Practice · Mar 1 – 5, 2026 · Night 2 of 5 · March 2, 2026"
async function dealt() {
    const head = await p.locator(board).first().textContent();
    const parts = head.split("·").map((s) => s.trim());
    const date = new Date(`${parts.at(-1)} 12:00 UTC`).toISOString().slice(0, 10);
    return { head, ...(await get(`/lightings/${date}`)) };
}
async function next(button) {
    const before = await p.locator(board).first().textContent();
    await p.click(btn(button));
    await p.waitForFunction((t) => {
        const head = [...document.querySelectorAll("p")].find((e) => e.textContent.startsWith("Practice ·"));
        return head && head.textContent !== t;
    }, before);
    return dealt();
}
const points = async () => p.locator("[aria-label=Points]").textContent();
// roundCard waits for a round's card on /prudle, showing more until it's there
async function roundCard(r) {
    const link = p.locator(`#rounds a[href='/prudle/play?r=${r}']`);
    await p.waitForSelector("#rounds a[href^='/prudle/play']");
    while (!(await link.count()) && (await p.locator(btn("Show more")).count())) await p.click(btn("Show more"));
    return link;
}

// home: Prudle, what it is, Play now!
await p.goto(URL);
await p.waitForSelector("#week");
const card = p.locator("section[aria-label=Prudle]");
await card.locator("a[href^='/prudle/play']").waitFor();
check("home has the Prudle card outside December", await card.isVisible());
check("the card says what the game is", (await card.textContent()).includes("31 Nights of Light"));
check("the card doesn't count the rounds", !/rounds (to play|left)/.test(await card.textContent()), await card.textContent());
check("the card wears Play now!", await card.locator("text=Play now!").isVisible());
const firstRound = await card.locator("a[href^='/prudle/play']").getAttribute("href");
await shot(p, "practice-card");

// the Prudle page: how to play open, then the rounds, the easiest unplayed on top with the sticker
await card.locator("text=Learn more").click();
await p.waitForSelector("#rounds a[href^='/prudle/play']");
check("practice has no sideways scroll", !(await sideways(p)));
check("how to play is open before you've played", await p.locator("details[open] >> text=How to play").isVisible());
const rounds = (await get("/prudle/practice/rounds")).rounds;
check("rounds are built ahead", rounds.length >= 2, String(rounds.length));
check(
    "rounds are 4 or 5 nights in date order",
    rounds.every((r) => (r.nights.length === 4 || r.nights.length === 5) && r.nights.every((n, i, a) => !i || a[i - 1].date < n.date)),
);
const easiest = Math.min(...rounds.map((r) => r.possible));
const top = p.locator("#rounds a[href^='/prudle/play']").first();
const pick = Number((await top.getAttribute("href")).split("r=")[1]);
check("the top round is the easiest", rounds.find((r) => r.round === pick).possible === easiest, String(pick));
check("the top round wears the sticker", await top.locator("text=Play now!").isVisible());
check("the home card plays the same round", firstRound === `/prudle/play?r=${pick}`, firstRound);
await shot(p, "practice-hub");

// play it: night 1, the right guess first time is Called it
await top.click();
await p.waitForSelector(board);
const round = await (await p.request.get(`${URL}/api/v1/prudle/practice/rounds/${pick}`)).json();
const count = round.nights.length;
const nights = [await dealt()];
check(`night 1 of ${count}`, nights[0].head.includes(`Night 1 of ${count}`), nights[0].head);
check("a past night", nights[0].date < tonight, nights[0].date);
check("no skipping inside a round", (await p.locator(btn("Skip")).count()) === 0);
await shot(p, "practice-board");
for (const k of nights[0].colors) await p.click(`button[aria-label="${label(k)}"]`);
await p.click("button:has-text('Guess')");
await p.waitForSelector("text=★ Called it");
check("right first time is Called it", (await points()).includes("★ Called it"), await points());
await shot(p, "practice-won");

// night 2: Show me is 0
nights.push(await next("Next night"));
check(`night 2 of ${count}`, nights[1].head.includes(`Night 2 of ${count}`) && nights[1].date !== nights[0].date, nights[1].head);
await p.click("text=Show me");
await p.waitForSelector("p:text-is('Peeked')");
check("show me is 0", /Peeked\s*−(10|20|30)\s*Points\s*0$/.test(await points()), await points());

// night 3: six wrong guesses lose and show the answer
nights.push(await next("Next night"));
const wrong = palette.map((c) => c.key).filter((k) => !nights[2].colors.includes(k));
for (let i = 0; i < 6; i++) {
    await p.click(`button[aria-label="${label(wrong[i])}"]`);
    await p.click(btn("Guess 1 color"));
    await p.waitForSelector(`text=${i + 1}/6 guesses`, { timeout: 3000 }).catch(() => {});
}
await p.waitForSelector("text=Out of guesses");
const shown = await p.locator("ul li").allTextContents();
check("losing shows the colors", nights[2].colors.every((k) => shown.some((t) => t.includes(label(k)))), shown.join("|"));
check("the guesses are lamps", (await p.locator("[aria-label=Guesses] [role=img]").count()) === 6);
await shot(p, "practice-lost");

// the rest, then the round's total
for (let i = 3; i < count; i++) {
    nights.push(await next("Next night"));
    await p.click("text=Show me");
    await p.waitForSelector("p:text-is('Peeked')");
}
check(
    "no night is a December cause",
    !nights.some((n) => december.includes(n.cause.toLowerCase())),
    nights.map((n) => n.cause).join(" | "),
);
await p.click(btn("See the round"));
await p.waitForSelector("text=done");
const done = await p.locator("[aria-label='Round done']").textContent();
const total = done.match(/(\d+) of (\d+)/);
check("the round ends on its total", total && Number(total[1]) > 0 && Number(total[1]) <= Number(total[2]), done);
check("the next round wears the sticker", await p.locator("[aria-label='Round done'] >> text=Play now!").isVisible());
await shot(p, "practice-round");

// anyone else gets the same nights
const other = await open(browser, views.phone);
const theirs = await (await other.request.get(`${URL}/api/v1/prudle/practice/rounds/${pick}`)).json();
check(
    "a round is the same for everyone",
    theirs.nights.map((n) => n.date).join() === nights.map((n) => n.date).join(),
    JSON.stringify(theirs.nights.map((n) => n.date)),
);

// kept over a reload, and the hub knows it's played
await p.reload();
await p.waitForSelector("[aria-label='Round done']");
check("the round is kept", true);
await p.goto(`${URL}/prudle`);
await p.waitForSelector("#rounds a[href^='/prudle/play']");
check("the list shows a few rounds at a time", (await p.locator("#rounds a[href^='/prudle/play']").count()) < rounds.length);
check("the hub marks it played", (await (await roundCard(pick)).textContent()).includes("Played"));
check("how to play is closed once you've played", (await p.locator("details[open]").count()) === 0);
check("no console errors", p.errors.length === 0, p.errors.join(" | "));

// signing in sends the round: its card has your total, and it shows everyone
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
await p.goto(`${URL}/join?code=back%20bay%20lights`);
await p.waitForSelector("input[data-signup-code]");
await p.fill("input[autocomplete=given-name]", "Practicer");
await p.click(btn("Create passkey"));
await p.waitForSelector("[aria-label=Account]");
await p.goto(`${URL}/prudle`);
await p.waitForSelector("[aria-label='Your Prudle record']");
const mineCard = await roundCard(pick);
await mineCard.locator("text=You:").waitFor();
check("signed in, the round has your total", (await mineCard.textContent()).includes(`You: ${total[1]} of ${total[2]}`));
check("signed in, your record", await p.locator("[aria-label='Your Prudle record'] >> text=Rounds played").isVisible());
await p.goto(`${URL}/prudle/play?r=${pick}`);
await p.waitForSelector("[aria-label=Everyone] >> text=You");
check("a finished round shows everyone's guesses", (await p.locator("[aria-label=Everyone] [role=img]").count()) > 0);
await shot(p, "practice-everyone");

// signed in: Prudle in the menu, and the card comes before Your nights with your points
await p.click("[aria-label=Account]");
const menuPrudle = await p.locator("[role=menuitem]:has-text('Prudle')").waitFor({ timeout: 5000 }).then(() => true, () => false);
check("the menu has Prudle", menuPrudle);
await p.keyboard.press("Escape");
await p.goto(URL);
await p.waitForSelector("#nights");
await p.waitForSelector("section[aria-label=Prudle] a[href^='/prudle/play']");
check(
    "signed in, the card comes before Your nights",
    await p.evaluate(() => document.querySelector("#nights")?.previousElementSibling?.matches("section[aria-label=Prudle]")),
);
const pts = await p
    .locator(`section[aria-label=Prudle] >> text=${total[1]} practice points`)
    .waitFor({ timeout: 5000 })
    .then(() => true, () => false);
check("signed in, the card has your practice points", pts, await p.locator("section[aria-label=Prudle]").textContent());
await shot(p, "practice-card-signed-in");

// December: the card is still there, past nights and all
const dec = await open(browser, views.phone, process.env.DECEMBER_NOW);
await dec.goto(DECEMBER);
await dec.waitForSelector("#week");
await dec.waitForSelector("section[aria-label=Prudle] a[href^='/prudle/play']");
check("in December the card still plays past nights", true);

await browser.close();
finish();
