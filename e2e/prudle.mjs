// Prudle end to end, on its own server whose clock says Dec 10, 2026 (Red,
// for Dress for Success): signed out tonight is a game played in the browser,
// sent on sign-up, or "every night" shows the colors; signed in tonight is a game and December's colors are hidden; red and pink
// doesn't win, red alone does and shows them; someone else peeks and sees the
// first player's marks, never colors; turning Prudle off shows the rest of
// December.
import { btn, check, finish, launch, open, shot } from "./lib.mjs";

const URL = process.env.PRUDLE_URL || "http://localhost:8097";
const night = (d) => `a[href^="/night?d=${d}"]`;

async function person(browser, name) {
    const p = await open(
        browser,
        { viewport: { width: 390, height: 844 }, isMobile: true, hasTouch: true },
        process.env.DECEMBER_NOW,
    );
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
    if (!name) return p;
    await p.goto(`${URL}/join?code=back%20bay%20lights`);
    await p.waitForSelector("input[data-signup-code]");
    await p.fill("input[autocomplete=given-name]", name);
    await p.click(btn("Create passkey"));
    await p.waitForSelector("[aria-label=Account]");
    return p;
}

const browser = await launch();

// Wren plays: the game stands in for tonight
const wren = await person(browser, "Wren");
await wren.goto(URL);
await wren.waitForSelector("[aria-label=\"Tonight's Prudle\"]");
check("tonight is a game, its cause the clue", (await wren.locator("h1").first().textContent()).includes("Dress for Success"));
const fresh = await (await wren.request.get(`${URL}/api/v1/me/prudle/2026-12-10`)).json();
check("the server keeps the answer", fresh.answer === undefined && fresh.can_play, JSON.stringify(fresh));
await wren.waitForSelector(`${night("2026-12-11")} [data-mark=hidden]`);
check("later nights are hidden on the calendar", true);
check("no colors named in the week", !(await wren.locator("#week").textContent()).includes("Red"));
await shot(wren, "prudle-board");
const wrapped = wren.locator("section[aria-label='Pruhue Wrapped']");
check("Wrapped is coming soon", (await wrapped.textContent()).includes("Coming soon!"));
check("signed in, no sign-in on the Wrapped card", (await wrapped.locator("a").count()) === 0);
await wren.waitForSelector("section[aria-label=Prudle] a[href^='/prudle/play']");
check("no sticker on past nights while tonight waits", (await wren.locator("section[aria-label=Prudle] >> text=Play now!").count()) === 0);

// red and pink holds the answer but isn't it: no win, and red stays in
await wren.click('button[aria-label="Red"]');
await wren.click('button[aria-label="Pink"]');
await wren.click(btn("Guess 2 colors"));
await wren.waitForSelector('[aria-live=polite] >> text=Close');
check("a guess with an extra color doesn't win", await wren.locator("text=Fewer than 2 colors tonight.").isVisible());
check("pink is close to red", await wren.locator('button[aria-label="Pink: Close"]').isVisible());
check("a guess is a try", await wren.locator("text=1/6 guesses").isVisible());
const playing = await (await wren.request.get(`${URL}/api/v1/me/prudle/2026-12-10`)).json();
check("no tier or points while playing", playing.score === undefined && !("tier" in playing));
await wren.click(btn("Guess 1 color"));
await wren.waitForSelector('[aria-label="Your Prudle"] p:text-is("Won")');
check("solving shows tonight's colors", (await wren.locator("h1").first().textContent()).includes("Red"));
check("tonight shows on the calendar", (await wren.locator(`${night("2026-12-10")} [data-mark=hidden]`).count()) === 0);
check("tomorrow stays hidden", (await wren.locator(`${night("2026-12-11")} [data-mark=hidden]`).count()) === 1);
const result = await wren.locator('[aria-label="Your Prudle"] [aria-label=Points]').textContent();
check("the result works out the night's points", /^(Easy|Medium|Hard)\s*(10|20|30)\s*1 wrong color\s*−2\s*Points\s*\d+$/.test(result), result);
await wren.waitForSelector('#prudle [aria-label^="1st of "]');
check("the Prudle card shows your place", true);
await shot(wren, "prudle-won");

// Opal peeks, then sees how Wren did, without colors
const opal = await person(browser, "Opal");
// the Prudle page before tonight's game: tonight first, no sticker on practice
await opal.goto(`${URL}/prudle`);
await opal.waitForSelector("#rounds a[href^='/prudle/play']");
check("the Prudle page leads to tonight's game", await opal.locator("text=Play tonight's Prudle").isVisible());
check("no practice sticker before tonight's game", (await opal.locator("text=Play now!").count()) === 0);
await opal.goto(URL);
await opal.waitForSelector("[aria-label=\"Tonight's Prudle\"]");
const locked = await (await opal.request.get(`${URL}/api/v1/prudle/2026-12-10`)).json();
check("the family board waits until you've played", locked.locked && locked.players.length === 0);
const early = await (await opal.request.get(`${URL}/api/v1/prudle/leaderboard`)).json();
check("tonight's points wait until you've played", !early.nights.some((n) => n.date === "2026-12-10") && !early.people.some((p) => p.name === "Wren"), JSON.stringify(early));
await opal.click("text=Just show me");
await opal.click(btn("Show me"));
await opal.waitForSelector('[aria-label="Your Prudle"] p:text-is("Peeked")');
check("peeking shows the colors", (await opal.locator("h1").first().textContent()).includes("Red"));
await opal.waitForSelector('[aria-label="Tonight, everyone"]');
const family = await opal.locator("#prudle").textContent();
check("the family board shows Wren", family.includes("Wren") && family.includes("Won"), family);
check("the family board shows points", /Won · \d+ pts/.test(family), family);
const rings = await opal.locator('[aria-label="Tonight, everyone"] li:has-text("Wren") [aria-label=Guesses] [role=img]').count();
check("Wren's game is two rows of lamps", rings === 2, String(rings));
await opal.waitForSelector('[aria-label="December leaderboard"] >> text=Wren');
check("the Prudle card ranks the family", /1st\s*Wren/.test(await opal.locator('[aria-label="December leaderboard"]').textContent()));
check("the Prudle card leads to practice", (await opal.locator('#prudle a[href="/prudle"]').count()) === 1);
await shot(opal, "prudle-family");
// after it, the Prudle page has the result, the board and the sticker back
await opal.goto(`${URL}/prudle`);
await opal.waitForSelector('[aria-label=December] [aria-label="Your Prudle"]');
check("the Prudle page has tonight's result and the board", await opal.locator('[aria-label=December] [aria-label="December leaderboard"]').isVisible());
const sticker = await opal.locator("#rounds >> text=Play now!").waitFor({ timeout: 5000 }).then(() => true, () => false);
check("the practice sticker is back", sticker);
await shot(opal, "prudle-hub");
await opal.goto(URL);
await opal.waitForSelector('[aria-label="December leaderboard"]');
await opal.click("text=See full leaderboard");
await opal.waitForSelector('[aria-label="Prudle leaderboard"]');
const board = await opal.locator('[aria-label="Prudle leaderboard"]').textContent();
check("the whole board lists Wren and Opal", board.includes("Wren") && board.includes("You"), board);
check("the board has a cell for Wren's night", (await opal.locator('[aria-label="Prudle leaderboard"] button[aria-label*="December 10: Won"]').count()) > 0);
check("the board shows tiers as chips, not letters", (await opal.locator("text=How ranking works").count()) === 1);
await shot(opal, "prudle-leaderboard");

// Wren's page: sightings and Prudle apart, December as a month
const lb = await (await opal.request.get(`${URL}/api/v1/prudle/leaderboard`)).json();
await opal.goto(`${URL}/person?id=${lb.people.find((p) => p.name === "Wren").user_id}`);
await opal.waitForSelector('section[aria-label="Prudle"] [aria-label="December 2026"]');
check("a person's page has a Sightings section", (await opal.locator('section[aria-label="Sightings"]').count()) === 1);
check("a person's Prudle month has their night", (await opal.locator('section[aria-label="Prudle"] button[aria-label*="December 10: Won"]').count()) === 1);
await shot(opal, "prudle-person");

// Opal turns Prudle off: the rest of December shows
await opal.goto(`${URL}/settings`);
await opal.click(`label:has-text("Play Prudle")`);
await opal.waitForFunction(() => !document.querySelector("input[type=checkbox]")?.checked);
await opal.goto(`${URL}/?m=2026-12`);
await opal.waitForSelector(night("2026-12-25"));
await opal.waitForFunction(() => document.querySelectorAll("[data-mark=hidden]").length === 0);
check("off shows every color", true);

// last, so Gus's win doesn't move the board above: signed out, tonight is a game played here, its colors hidden till it's over
const guest = await person(browser);
await guest.goto(URL);
await guest.waitForSelector("[aria-label=\"Tonight's Prudle\"]");
check("signed out, tonight is a game", (await guest.locator("h1").first().textContent()).includes("Dress for Success"));
await guest.waitForSelector(`${night("2026-12-11")} [data-mark=hidden]`);
check("signed out, later nights are hidden", (await guest.locator(`${night("2026-12-10")} [data-mark=hidden]`).count()) === 1);
check("signed out, no colors named in the week", !(await guest.locator("#week").textContent()).includes("Red"));
check("signed out, Wrapped asks to sign in", (await guest.locator("section[aria-label='Pruhue Wrapped'] a[href='/login?next=/']").count()) === 1);
await guest.click('button[aria-label="Red"]');
await guest.click(btn("Guess 1 color"));
await guest.waitForSelector('[aria-label="Your Prudle"]');
check("a guest's win shows the colors", (await guest.locator("h1").first().textContent()).includes("Red"));
const ways = [await guest.locator('a[href="/join?next=/"]').count(), await guest.locator("text=Sign in to log").count()];
check("one way in", ways[0] === 1 && ways[1] === 0, JSON.stringify(ways));
check("tomorrow stays hidden for a guest", (await guest.locator(`${night("2026-12-11")} [data-mark=hidden]`).count()) === 1);
await shot(guest, "prudle-guest-won");
// signing up sends the game: it counts, with points
await guest.goto(`${URL}/join?code=back%20bay%20lights&next=/`);
await guest.waitForSelector("input[data-signup-code]");
await guest.fill("input[autocomplete=given-name]", "Gus");
await guest.click(btn("Create passkey"));
await guest.waitForSelector("[aria-label=Account]");
await guest.waitForSelector('[aria-label="Your Prudle"] [aria-label=Points]');
const sent = await (await guest.request.get(`${URL}/api/v1/me/prudle/2026-12-10`)).json();
check("the guest game is kept on sign-up", sent.status === "won" && sent.turns.length === 1, JSON.stringify(sent));
await guest.close();

// a guest who just wants the colors: every night, kept, and undone
const looker = await person(browser);
await looker.goto(URL);
await looker.waitForSelector("[aria-label=\"Tonight's Prudle\"]");
await looker.click(btn("Just show me"));
await looker.click(btn("Every night"));
await looker.waitForSelector('h1:has-text("Red")');
check("every night shows the week", (await looker.locator(`${night("2026-12-11")} [data-mark=hidden]`).count()) === 0);
await looker.reload();
await looker.waitForSelector('h1:has-text("Red")');
check("every night is kept", (await looker.locator("[aria-label=\"Tonight's Prudle\"]").count()) === 0);
await looker.click(btn("Hide colors to play Prudle"));
await looker.waitForSelector("[aria-label=\"Tonight's Prudle\"]");
check("hiding them brings the game back", true);
await looker.close();

check("no console errors", ![guest, looker, wren, opal].some((p) => p.errors.length), [guest, looker, wren, opal].flatMap((p) => p.errors).join("; "));
await browser.close();
finish();
