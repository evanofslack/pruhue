// Pruhue Wrapped, on its own server on :8095 with seeded people and December
// 2025's nights (long past, so no spoilers), its clock moved on between parts:
// in December an admin previews theirs; in January the card opens the story,
// every slide fits a phone with the longest words there are, the picture is
// shared or saved, and the card stays; in February it goes.
import { execFileSync, spawn } from "node:child_process";
import { mkdtempSync, readFileSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { btn, check, finish, launch, open, shot } from "./lib.mjs";

const PORT = "8095";
const URL = `http://localhost:${PORT}`;
const dir = mkdtempSync(join(tmpdir(), "pruhue-wrapped-"));
const base = {
    ...process.env,
    DEV: "1",
    DATABASE_PATH: join(dir, "wrapped.db"),
    BASE_URL: URL,
    PORT,
    METRICS_ADDR: "",
    SCRAPE_ENABLED: "false",
    LLM_API_KEY: "",
    PUBLIC_RATE_LIMIT: "10000",
    AUTH_RATE_LIMIT: "10000",
    STATIC_DIR: "../web/out",
};
const DECEMBER = "2025-12-20T20:00:00-05:00";
const JANUARY = "2026-01-05T20:00:00-05:00";
const FEBRUARY = "2026-02-02T20:00:00-05:00";

let server;
process.on("exit", () => server?.kill());
async function serve(now) {
    if (server) {
        const done = new Promise((r) => server.once("exit", r));
        server.kill();
        await done;
    }
    server = spawn(process.env.BIN, ["serve"], { env: { ...base, DEV_NOW: now }, stdio: "ignore" });
    for (let i = 0; i < 50; i++) {
        try {
            if ((await fetch(`${URL}/readyz`)).ok) return;
        } catch {}
        await new Promise((r) => setTimeout(r, 200));
    }
    throw new Error("server didn't start");
}
const cli = (...args) =>
    execFileSync(process.env.BIN, args, { encoding: "utf8", env: { ...base, DEV_NOW: JANUARY } });
const invite = (...args) => cli("invite", "-no-qr", ...args).trim().split("\n").pop();

// enter opens an invite: a new person's with their name, or a seeded one's
async function enter(browser, link, name, now) {
    const p = await open(browser, { viewport: { width: 390, height: 660 }, isMobile: true, hasTouch: true }, now);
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
    await p.goto(link);
    if (name) await p.fill("input[autocomplete=given-name]", name);
    await p.click(btn("Create passkey"));
    await p.waitForURL(`${URL}/`);
    await p.waitForSelector("[aria-label=Account]");
    return p;
}

const card = (p) => p.locator("section[aria-label='Pruhue Wrapped']");
const slide = (p) => p.getAttribute(".story", "data-slide");
// walk is every slide's key from the first to the last, calling each on the way
async function walk(p, each = async () => {}) {
    const keys = [];
    for (;;) {
        keys.push(await slide(p));
        await each(keys.at(-1));
        if (keys.at(-1) === "summary" || keys.length > 20) return keys;
        await p.keyboard.press("ArrowRight");
        await p.waitForFunction((k) => document.querySelector(".story").dataset.slide !== k, keys.at(-1));
    }
}
const story = async (p, url = `${URL}/wrapped`) => {
    await p.goto(url);
    await p.waitForSelector(".story");
};

// addPhotos puts a picture on some nights, each its own color
const addPhotos = (p, dates, hue) =>
    p.evaluate(
        async ([dates, hue]) => {
            for (const [i, date] of dates.entries()) {
                const c = Object.assign(document.createElement("canvas"), { width: 600, height: 800 });
                const g = c.getContext("2d");
                g.fillStyle = `hsl(${hue + i * 25} 60% 45%)`;
                g.fillRect(0, 0, 600, 800);
                g.fillStyle = "#fff";
                g.fillRect(240, 200, 120, 600);
                const body = await new Promise((r) => c.toBlob(r, "image/jpeg"));
                const res = await fetch(`/api/v1/me/sightings/${date}/photo`, {
                    method: "PUT",
                    body,
                    headers: { "Content-Type": "image/jpeg" },
                });
                if (!res.ok) throw new Error(`photo ${date}: ${res.status} ${await res.text()}`);
            }
        },
        [dates, hue],
    );

cli("seed", "-seed", "5");
const browser = await launch();

// December: not open yet, but an admin can look
await serve(DECEMBER);
const ada = await enter(browser, invite("-admin"), "Ada", DECEMBER);
await card(ada).waitFor();
check("December: coming soon", (await card(ada).textContent()).includes("Coming soon!"));
await shot(ada, "wrapped-card-phone");
const box = (p, sel) => p.locator(sel).first().boundingBox();
await ada.setViewportSize({ width: 1280, height: 800 });
const [mine, week, side] = [
    await card(ada).boundingBox(),
    await box(ada, "#week"),
    await box(ada, "section[aria-label='Prudle']"),
];
check(
    "a computer: above the week, left of Prudle",
    mine.y + mine.height < week.y && mine.width === week.width && mine.x + mine.width < side.x && mine.y === side.y,
    JSON.stringify({ mine, week, side }),
);
await shot(ada, "wrapped-card-desktop");
await ada.setViewportSize({ width: 390, height: 660 });
await ada.goto(`${URL}/night?d=2025-12-18`);
await ada.click(btn("I saw it"));
await ada.waitForSelector("text=You saw it");
await ada.goto(`${URL}/wrapped`);
await ada.waitForSelector("text=It opens");
check("December: it isn't open", (await ada.locator(".story").count()) === 0);
await story(ada, `${URL}/wrapped?preview=1`);
const early = await walk(ada);
check("an admin's preview, no Prudle", early[0] === "cover" && early[1] === "month" && !early.includes("prudle"), early.join());

// January: Logan logged and played a lot, and he and Roman add photos of the
// December nights still open
await serve(JANUARY);
const logan = await enter(browser, invite("-for-user", "Logan"), "", JANUARY);
const roman = await enter(browser, invite("-for-user", "Roman"), "", JANUARY);
const OPEN = ["2025-12-29", "2025-12-30", "2025-12-31"];
await addPhotos(logan, OPEN, 200);
await addPhotos(roman, OPEN, 20);
await card(logan).waitFor();
check("January: it's here", (await card(logan).textContent()).includes("It's here!"));
await card(logan).locator("a").click();
await logan.waitForSelector(".story");
check("opens on the cover", (await slide(logan)) === "cover");
await logan.click(btn("Tap to start"));
check("the button starts it", (await slide(logan)) === "month");
await logan.locator(".story-tower").click({ position: { x: 300, y: 150 } });
check("a tap goes on", (await slide(logan)) === "color");
await logan.locator(".story-tower").click({ position: { x: 60, y: 150 } });
check("a tap on the left goes back", (await slide(logan)) === "month");

await story(logan);
const said = {};
const keys = await walk(logan, async (k) => {
    said[k] = await logan.locator(".story-body").innerText();
    await shot(logan, `wrapped-${k}`);
});
check(
    "every slide, in order",
    keys.join() === "cover,month,color,colors,best,photos,hour,prudle,nemesis,badges,interactions,everyone,seen,summary",
    keys.join(),
);
check("nights seen", /You saw the Pru \d+ of 31 nights/.test(said.month.replace(/\s+/g, " ")), said.month);
check("the top rated night", said.best.includes("Your top rated night"));
check("your photos", said.photos.trim() === "You took 3 photos", said.photos);
check(
    "everyone's, nobody named",
    said.everyone.replace(/\s+/g, " ").trim() === "31 Nights, 6 photos from everyone you watched with",
    said.everyone,
);
check("24 badges", /of 24 badges/.test(said.badges.replace(/\s+/g, " ")));
const talk = said.interactions.replace(/\s+/g, " ").trim();
const [total, ...parts] = talk.match(/\d+(?= (interaction|reaction|repl))/g).map(Number);
check(
    "interactions, adding up",
    /^You had \d+ interactions? .*On (your|others') nights/.test(talk) && total === parts.reduce((a, b) => a + b, 0),
    talk,
);
check("the poster has them too", said.summary.includes(`${total}\n`) && said.summary.includes("reactions and replies"), said.summary);
const seen = said.seen.replace(/\s+/g, " ").trim();
check("the most seen night", /^The most seen night December \d+ (for .* )?\d+ people saw it/.test(seen), seen);
check("nobody named on it", !/Logan|Shiv|Roman|Greg|Ada/.test(seen), seen);
check("the poster has no badge", !/badge/i.test(said.summary) && said.summary.includes("most seen color"));

check("the most seen color", said.color.includes("Your most seen color is "), said.color);

// a picture opens over the story, which stays where it is
const goTo = async (p, key) => {
    await story(p);
    while ((await slide(p)) !== key) {
        const k = await slide(p);
        await p.keyboard.press("ArrowRight");
        await p.waitForFunction((k) => document.querySelector(".story").dataset.slide !== k, k);
    }
};
const viewer = logan.locator("[role=dialog]");
const picture = logan.locator(".story-photo").first();
for (const key of ["best", "photos", "everyone"]) {
    await goTo(logan, key);
    await picture.waitFor({ timeout: 2000 }).catch(() => {});
    if (!(await picture.count())) {
        check(`${key}: has a picture`, key === "best", "none on this night");
        continue;
    }
    const day = (await picture.getAttribute("aria-label")).match(/^Photo from (December \d+), larger$/)?.[1];
    await picture.tap();
    await viewer.locator("img").waitFor();
    await logan.waitForFunction(() => document.querySelector("[role=dialog] img").naturalWidth === 600);
    check(`${key}: a tap opens the picture`, (await slide(logan)) === key && !!day);
    check(`${key}: the date and nobody's name`, (await viewer.innerText()).trim() === day, await viewer.innerText());
    await shot(logan, `wrapped-viewer-${key}`);
    await logan.keyboard.press("ArrowRight");
    await logan.keyboard.press("ArrowLeft");
    await logan.keyboard.press("ArrowLeft");
    await viewer.locator("img").tap();
    await viewer.locator("img").evaluate((img) => {
        const at = (x) => [new Touch({ identifier: 1, target: img, clientX: x, clientY: 300 })];
        img.dispatchEvent(new TouchEvent("touchstart", { bubbles: true, touches: at(300), changedTouches: at(300) }));
        img.dispatchEvent(new TouchEvent("touchend", { bubbles: true, touches: [], changedTouches: at(100) }));
    });
    check(`${key}: keys, taps and swipes in it don't move the story`, (await slide(logan)) === key && (await viewer.count()) === 1);
    await logan.keyboard.press("Escape");
    await viewer.waitFor({ state: "detached" });
    check(`${key}: Esc closes only the picture`, logan.url().endsWith("/wrapped") && (await slide(logan)) === key);
    await logan
        .waitForFunction(() => document.activeElement?.classList.contains("story-photo"), null, { timeout: 2000 })
        .then(() => check(`${key}: focus is back on the picture`, true))
        .catch(() => check(`${key}: focus is back on the picture`, false));
    await picture.tap();
    await viewer.getByRole("button", { name: "Close" }).tap();
    await viewer.waitFor({ state: "detached" });
    check(`${key}: Close closes it`, (await slide(logan)) === key);
}
const row = await logan.locator(".story-photos").boundingBox();
await logan.touchscreen.tap(385, row.y + row.height / 2);
check("a tap beside the pictures goes on", (await slide(logan)) === "seen", await slide(logan));

// a mouse over a badge says why, as a tap does
await goTo(logan, "badges");
const why = logan.locator(".story-body > p");
const lit = logan.locator(".badge-lit");
const lines = [];
for (const i of [0, 1]) {
    await lit.nth(i).hover();
    lines.push(await why.innerText());
    check(`hovering badge ${i + 1} says why`, lines[i].startsWith(`${await lit.nth(i).innerText()}:`), lines[i]);
}
await logan.mouse.move(5, 5);
check("it stays on the last one", (await why.innerText()) === lines[1]);

// without a share sheet for pictures, the button saves the png
const button = (name) => logan.getByRole("button", { name, exact: true });
const sized = (png) => png.readUInt32BE(16) === 1080 && png.readUInt32BE(20) === 1920;
await logan.addInitScript(() => {
    Object.defineProperty(navigator, "share", { value: undefined, configurable: true });
    Object.defineProperty(navigator, "canShare", { value: undefined, configurable: true });
});
await story(logan);
await logan.click(btn("Skip"));
await button("Save picture").waitFor();
const [download] = await Promise.all([logan.waitForEvent("download"), button("Save picture").click()]);
await button("Saved").waitFor();
const png = readFileSync(await download.path());
check(
    "saves the picture",
    download.suggestedFilename() === "pruhue-wrapped-2025.png" && sized(png) && png.length > 200_000, // a blank one is a few KB
    `${png.length} bytes`,
);
if (process.env.SHOTS) writeFileSync(join(process.env.SHOTS, "wrapped-poster.png"), png);
await button("Save picture").waitFor();
check("Saved is only for a moment", (await button("Saved").count()) === 0);
// a phone's share sheet, stood in for; the second one is closed
await logan.addInitScript(() => {
    window.sheets = [];
    const share = async (d) => {
        const files = await Promise.all(
            (d.files ?? []).map(async (f) => ({ name: f.name, type: f.type, bytes: [...new Uint8Array(await f.arrayBuffer())] })),
        );
        window.sheets.push({ keys: Object.keys(d), files });
        if (window.sheets.length > 1) throw new DOMException("closed", "AbortError");
    };
    Object.defineProperty(navigator, "share", { value: share, configurable: true });
    Object.defineProperty(navigator, "canShare", { value: (d) => d.files?.length === 1, configurable: true });
});
await story(logan);
await logan.click(btn("Skip"));
await button("Share").click();
await logan.waitForFunction(() => window.sheets.length === 1);
await button("Share").click();
await logan.waitForFunction(() => window.sheets.length === 2);
const sheets = await logan.evaluate(() => window.sheets);
const [shared] = sheets[0].files;
check(
    "shares one picture and nothing else",
    sheets.every((x) => x.keys.join() === "files" && x.files.length === 1) &&
        shared.type === "image/png" &&
        shared.name === "pruhue-wrapped-2025.png" &&
        sized(Buffer.from(shared.bytes)),
    JSON.stringify(sheets.map((x) => [x.keys, x.files.map((f) => [f.name, f.type, f.bytes.length])])),
);
check("closing the sheet says nothing", (await button("Share").count()) === 1 && logan.errors.length === 0, logan.errors.join(" | "));

await logan.keyboard.press("Escape");
await card(logan).waitFor();
const after = await card(logan).textContent();
check("seen, the card stays without its sticker", after.includes("again") && !after.includes("It's here!"), after);

let shas = [];
await logan.route("**/photos/*/*.jpg", (r) => {
    const [sha, size] = r.request().url().split("/").slice(-2);
    if (sha.startsWith("f")) return r.fulfill({ status: 200, contentType: "image/jpeg", body: "" });
    if (!sha.startsWith("0".repeat(60))) return r.continue();
    return r.continue({ url: `${URL}/api/v1/photos/${shas[Number(sha) % 6]}/${size}` });
});
// the longest there is of everything still fits, with the sign in view
await logan.route("**/api/v1/me/wrapped/2025", async (r) => {
    const res = await r.fetch();
    const d = await res.json();
    const w = d.wrapped;
    d.name = "Bartholomew Featherstonehaugh-Montgomery";
    w.colors.all = [
        ...["red", "maroon", "orange", "gold", "yellow", "green", "teal"],
        ...["blue", "purple", "pink", "white", "silver", "black", "rainbow"],
    ];
    w.colors.rarest = { color: "rainbow", people: 2 };
    w.best.rating = 4.5;
    w.best.cause = "the Asthma and Allergy Foundation of America, New England Chapter and Friends";
    d.best_night.note = "Lovely ".repeat(40);
    w.hour.hour = 22;
    Object.assign(w.prudle, { points: 512, called_its: 12, place: { rank: 3, tied: true } });
    w.prudle.nemesis.times = 24;
    // 12 and 24 pictures, the few there are over and over, and one that won't load
    const picks = (n) =>
        Array.from({ length: n }, (_, i) => ({
            ...d.everyone.picks[i % 6],
            sha256: String(i).padStart(64, "0"),
            date: `2025-12-${String(i + 1).padStart(2, "0")}`,
        }));
    shas = d.everyone.picks.map((p) => p.sha256);
    w.interactions = {
        ...{ reactions_got: 2345, reactions_given: 1234, replies_got: 1111, replies_given: 1222 },
        compare: { stat: "reactions_received", kind: "average", value: 0, tied: false, average: 1234.5, mine: 2345 },
    };
    d.photos = { count: 31, picks: picks(12) };
    d.everyone = { count: 155, picks: [...picks(24), { ...picks(1)[0], sha256: "f".repeat(64) }] };
    d.seen_night = {
        ...{ date: "2025-12-24", colors: ["red", "green"], cause: w.best.cause, people: 128, average: 4.4 },
        ...{ notes: 112, replies: 345, photos: picks(6) },
        reactions: ["c:rainbow", "heart_eyes", "fire", "c:blue", "tree", "party"].map((key) => ({ key, count: 128 })),
    };
    w.badges.earned = [
        ...["early_bird", "night_owl", "on_a_roll", "golden_streak", "completionist", "lone_watcher"],
        ...["weekend_warrior", "grand_finale", "rainbow_chaser", "five_star_night", "generous_soul", "tough_crowd"],
        ...["poet", "shutterbug", "crowd_pleaser", "hype_squad", "chatterbox", "shout_out"],
        ...["called_it", "hard_hat", "cold_read", "perfect_attendance", "perfect_week", "color_corrector"],
    ].map((key) => ({ key, count: 12 }));
    await r.fulfill({ response: res, json: d });
});
const misfits = () => {
    const box = (e) => e.getBoundingClientRect();
    const st = document.querySelector(".story");
    const words = st.querySelector(".story-words");
    const art = box(st.querySelector(".story-art"));
    const [s, w] = [box(st), box(words)];
    const beside = getComputedStyle(st).flexDirection === "row";
    const out = [];
    if (art.top + (296 * art.width) / 480 > (beside ? s.bottom : w.top) + 1) out.push("sign hidden");
    if (art.top + (140 * art.width) / 480 < s.top - 1) out.push("crown cut off");
    for (const e of [words, ...words.querySelectorAll("*")]) {
        const b = box(e);
        if (!b.width || e.closest(".sr-only")) continue;
        if (b.top < s.top - 1 || b.bottom > s.bottom + 1 || b.left < s.left - 1 || b.right > s.right + 1)
            out.push(`${e.tagName} ${e.className}`.slice(0, 40));
    }
    return out;
};
await goTo(logan, "seen");
await logan.locator(".story-row .story-photo").nth(2).tap();
await logan.waitForFunction(() => document.querySelector("[role=dialog] img")?.naturalWidth === 600);
check("the most seen night's pictures open too", (await viewer.innerText()).trim() === "December 3", await viewer.innerText());
await logan.keyboard.press("Escape");
await viewer.waitFor({ state: "detached" });
check("and close back on it", (await slide(logan)) === "seen");
for (const [width, height] of [
    [390, 660],
    [375, 550],
    [360, 560],
    [844, 340],
]) {
    await logan.setViewportSize({ width, height });
    await story(logan);
    const bad = [];
    const tiles = {};
    await walk(logan, async (k) => {
        const m = await logan.evaluate(misfits);
        if (m.length) bad.push(`${k}: ${m.slice(0, 3).join(", ")}`);
        const imgs = logan.locator(".story-photos img");
        if (await imgs.count()) {
            await logan.waitForFunction(() =>
                [...document.querySelectorAll(".story-photos img")].every((i) => i.naturalWidth > 0),
            );
            tiles[k] = await imgs.count();
            const { width: size } = await imgs.first().boundingBox();
            if (size < 36) bad.push(`${k}: ${size}px tiles`);
        }
        await shot(logan, `wrapped-${width}x${height}-${k}`);
    });
    check(`fits ${width}×${height}`, bad.length === 0, bad.join(" | "));
    check("all its pictures but the broken one", tiles.photos === 12 && tiles.everyone === 24 && tiles.seen === 6, JSON.stringify(tiles));
}
check("no page errors", logan.errors.length === 0, logan.errors.join(" | "));

// Roman saw a couple of nights: no hour to speak of
await story(roman);
const few = await walk(roman);
check("a light watcher skips the hour", few[0] === "cover" && few.includes("month") && !few.includes("hour"), few.join());

// Ada logged one night, and nobody said a thing about it
await story(ada);
const quiet = await walk(ada);
check("no interactions, no slide", quiet.at(-1) === "summary" && !quiet.includes("interactions"), quiet.join());

// Moe did nothing in December
const moe = await enter(browser, invite(), "Moe", JANUARY);
await moe.waitForLoadState("networkidle");
check("nothing in December, no card", (await card(moe).count()) === 0);
await moe.goto(`${URL}/wrapped`);
await moe.waitForSelector("text=Nothing to wrap up");
check("and nothing to watch", (await moe.locator(".story").count()) === 0);

// February: the card is gone, the story stays
await serve(FEBRUARY);
const late = await open(browser, { storageState: await roman.context().storageState() }, FEBRUARY);
await late.goto(URL);
await late.waitForSelector("[aria-label=Account]");
await late.waitForLoadState("networkidle");
check("February: no card", (await card(late).count()) === 0);
await story(late);
check("February: still there to watch", (await slide(late)) === "cover");

await browser.close();
server.kill();
finish();
