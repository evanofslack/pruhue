// Practice Prudle (/prudle) on a phone. Signed out: the home card says what
// the game is and leads to Round 1, five past nights ramped by size (1, 1, 2,
// 2, 3 colors), never a December 2026 cause. A right first guess is Called it;
// Show me is 0; six wrong guesses lose. The round ends on its total, the same
// five nights for anyone else, kept over a reload. Signing in sends the round
// to the server: "Your rounds" lists it and the next round is Round 2. The
// December server has no practice card.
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

// the night on the board: "Practice · Round 1 · Night 2 of 5 · March 14, 2026"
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

// home: Prudle, what it is, Play now!
await p.goto(URL);
await p.waitForSelector("#week");
const card = p.locator("a[href='/prudle']");
check("home has the Prudle card outside December", await card.isVisible());
check("the card says what the game is", (await card.textContent()).includes("Guess the tower"));
check("the card says Play now!", await card.locator("text=Play now!").isVisible());
await shot(p, "practice-card");

// Round 1, night 1: one color; the right guess first time is Called it
await card.click();
await p.waitForSelector(board);
check("practice has no sideways scroll", !(await sideways(p)));
const nights = [await dealt()];
check("round 1, night 1 of 5", nights[0].head.includes("Round 1 · Night 1 of 5"), nights[0].head);
check(
    "a past night, not in December",
    nights[0].date < tonight && nights[0].date.slice(5, 7) !== "12",
    nights[0].date,
);
check("no skipping inside a round", (await p.locator(btn("Skip")).count()) === 0);
await shot(p, "practice-board");
for (const k of nights[0].colors) await p.click(`button[aria-label="${label(k)}"]`);
await p.click(btn("Guess 1 color"));
await p.waitForSelector("text=Got it in 1 guess");
check("right first time is Called it", (await points()).includes("★ Called it"), await points());
await shot(p, "practice-won");

// night 2: Show me is 0
nights.push(await next("Next night"));
check(
    "night 2 of 5",
    nights[1].head.includes("Night 2 of 5") && nights[1].date !== nights[0].date,
    nights[1].head,
);
await p.click("text=Show me");
await p.waitForSelector("p:text-is('The colors')");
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
check(
    "losing shows the colors",
    nights[2].colors.every((k) => shown.some((t) => t.includes(label(k)))),
    shown.join("|"),
);
await shot(p, "practice-lost");

// nights 4 and 5, then the round's total
for (let i = 3; i < 5; i++) {
    nights.push(await next("Next night"));
    await p.click("text=Show me");
    await p.waitForSelector("p:text-is('The colors')");
}
check(
    "the nights ramp 1, 1, 2, 2, 3",
    nights.map((n) => n.colors.length).join() === "1,1,2,2,3",
    nights.map((n) => n.colors.length).join(),
);
check(
    "no dealt night is a December cause",
    !nights.some((n) => december.includes(n.cause.toLowerCase())),
    nights.map((n) => n.cause).join(" | "),
);
await p.click(btn("See the round"));
await p.waitForSelector("text=Round 1 done");
const done = await p.locator("[aria-label='Round done']").textContent();
const total = done.match(/(\d+) of (\d+)/);
check(
    "the round ends on its total",
    total && Number(total[1]) > 0 && Number(total[1]) <= Number(total[2]),
    done,
);
await shot(p, "practice-round");

// anyone else gets the same five nights
const other = await open(browser, views.phone);
const theirs = await (await other.request.get(`${URL}/api/v1/prudle/practice/rounds/1`)).json();
check(
    "round 1 is the same for everyone",
    theirs.nights.map((n) => n.date).join() === nights.map((n) => n.date).join(),
    JSON.stringify(theirs.nights.map((n) => n.date)),
);

// kept over a reload
await p.reload();
await p.waitForSelector("text=Round 1 done");
check("the round is kept", true);
check("no console errors", p.errors.length === 0, p.errors.join(" | "));

// signing in sends the round: Your rounds lists it, and Round 2 is next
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
await p.waitForSelector("[aria-label='Your rounds'] >> text=Round 1");
check(
    "signed in, your rounds list round 1",
    (await p.locator("[aria-label='Your rounds']").textContent()).includes(`${total[1]} of ${total[2]}`),
);
await p.waitForSelector(board);
check(
    "signed in, round 2 is next",
    (await p.locator(board).first().textContent()).includes("Round 2 · Night 1 of 5"),
);
await p.click("[aria-label='Your rounds'] button");
await p.waitForSelector("[aria-label='Your rounds'] >> text=You");
check("a round opens to everyone's nights", true);
await shot(p, "practice-your-rounds");

// signed in, the card comes before Your nights
await p.goto(URL);
await p.waitForSelector("#nights");
await p.waitForSelector("a[href='/prudle']");
check(
    "signed in, the card comes before Your nights",
    await p.evaluate(() =>
        document.querySelector("#nights")?.previousElementSibling?.matches("a[href='/prudle']"),
    ),
);
await shot(p, "practice-card-signed-in");

// December has the real game: no practice card
const dec = await open(browser, views.phone, process.env.DECEMBER_NOW);
await dec.goto(DECEMBER);
await dec.waitForSelector("#week");
check("no practice card in December", (await dec.locator("a[href='/prudle']").count()) === 0);

await browser.close();
finish();
