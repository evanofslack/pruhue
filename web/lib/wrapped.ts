import type { Color, ColorKey } from "@/interfaces/schedule";
import type { Compare, Interactions, Place, Summary } from "@/interfaces/wrapped";
import { ordinal } from "@/lib/prudle";

// Pruhue Wrapped's words. The server (backend/wrapped) sends only keys and
// numbers; what they're called and how they're said is here.

export const nightsText = (n: number) => (n === 1 ? "1 night" : `${n} nights`);

const times = (n: number) => (n === 1 ? "Once" : n === 2 ? "Twice" : `${n} times`);

// COLOR_NAME is what seeing a color most makes you.
export const COLOR_NAME: Record<ColorKey, string> = {
    red: "Seeing Red",
    maroon: "Back Bay Burgundy",
    orange: "Pumpkin Spice Skyline",
    gold: "Golden Hour Hunter",
    yellow: "Sunshine After Dark",
    green: "Green Monster",
    teal: "Harbor Dweller",
    blue: "Once in a Blue Night",
    purple: "Royal Watcher",
    pink: "Pretty in Pink",
    white: "Snow Globe",
    silver: "Silver Lining",
    black: "Blackout Club",
    rainbow: "Rainbow Connection",
};

interface BadgeWords {
    name: string;
    why: (n: number) => string;
}

// BADGES are every badge in the grid's order: backend/wrapped/badges.go's Keys.
export const BADGES: Record<string, BadgeWords> = {
    early_bird: { name: "Early Bird", why: (n) => `${times(n)} within half an hour of lights-on` },
    night_owl: { name: "Night Owl", why: (n) => `${times(n)} at 9 PM or later` },
    on_a_roll: { name: "On a Roll", why: (n) => `${n} nights in a row` },
    golden_streak: { name: "Golden Streak", why: (n) => `A whole week and more: ${n} nights in a row` },
    completionist: { name: "Completionist", why: (n) => `Every one of the ${n} nights` },
    lone_watcher: {
        name: "Lone Watcher",
        why: (n) => (n === 1 ? "A night only you saw" : `${n} nights only you saw`),
    },
    weekend_warrior: { name: "Weekend Warrior", why: () => "Every Friday and Saturday" },
    grand_finale: { name: "Grand Finale", why: () => "You saw the very last night" },
    rainbow_chaser: { name: "Rainbow Chaser", why: (n) => `${n} different colors seen` },
    five_star_night: {
        name: "Five-Star Night",
        why: (n) => (n === 1 ? "You gave a night all five" : `You gave ${n} nights all five`),
    },
    generous_soul: { name: "Generous Soul", why: () => "The highest average stars of anyone" },
    tough_crowd: { name: "Tough Crowd", why: () => "The hardest rater to impress" },
    poet: { name: "Poet", why: (n) => `${n} notes written` },
    shutterbug: { name: "Shutterbug", why: (n) => `${n} photos added` },
    crowd_pleaser: { name: "Crowd Pleaser", why: (n) => `${n} reactions to one of your nights` },
    hype_squad: { name: "Hype Squad", why: (n) => `${n} reactions given` },
    chatterbox: { name: "Chatterbox", why: (n) => `${n} replies` },
    shout_out: { name: "Shout-out", why: () => "You mentioned someone in a reply" },
    called_it: { name: "Called It", why: (n) => `${times(n)} right on the first guess` },
    hard_hat: { name: "Hard Hat", why: (n) => (n === 1 ? "Won a Hard night" : `Won ${n} Hard nights`) },
    cold_read: { name: "Cold Read", why: (n) => `${times(n)} without one wrong color` },
    perfect_attendance: { name: "Perfect Attendance", why: () => "Played Prudle every night" },
    perfect_week: { name: "Perfect Week", why: (n) => `${n} Prudle wins in a row` },
    color_corrector: { name: "Color Corrector", why: () => "You set a night's colors right" },
};

export const badgeName = (key: string) => BADGES[key]?.name ?? key;

// what each compared stat is called: "most nights", "More nights than…", and
// how its average is told
const STATS: Record<
    Compare["stat"],
    { top: string; more: string; average: (avg: string, mine: string) => string }
> = {
    nights: {
        top: "most nights",
        more: "More nights",
        average: (a, m) => `The average watcher saw ${a}. You saw ${m}.`,
    },
    streak: {
        top: "longest streak",
        more: "A longer streak",
        average: (a, m) => `The average best streak was ${a}. Yours was ${m}.`,
    },
    photos: {
        top: "most photos",
        more: "More photos",
        average: (a, m) => `The average was ${a} photos. You added ${m}.`,
    },
    notes: {
        top: "most notes",
        more: "More notes",
        average: (a, m) => `The average was ${a} notes. You wrote ${m}.`,
    },
    reactions_given: {
        top: "most reactions given",
        more: "More reactions given",
        average: (a, m) => `The average gave ${a} reactions. You gave ${m}.`,
    },
    reactions_received: {
        top: "most reactions received",
        more: "More reactions received",
        average: (a, m) => `The average got ${a} reactions. You got ${m}.`,
    },
    points: {
        top: "most points",
        more: "More points",
        average: (a, m) => `The average player got ${a} points. You got ${m}.`,
    },
    called_its: {
        top: "most Called its",
        more: "More Called its",
        average: (a, m) => `The average player had ${a} Called its. You had ${m}.`,
    },
    fewest_wrong: {
        top: "fewest wrong colors",
        more: "Fewer wrong colors",
        average: (a, m) => `The average player guessed ${a} wrong colors. You guessed ${m}.`,
    },
};

// one decimal at most, and none when it's whole
const num = (x: number) => String(Math.round(x * 10) / 10);

// compareText is how you stand in a sentence, never naming anyone.
export function compareText(c: Compare): string {
    const s = STATS[c.stat];
    switch (c.kind) {
        case "percentile":
            return `${s.more} than ${c.value}% of everyone.`;
        case "rank": {
            const top = c.value === 1 ? s.top : `${ordinal(c.value)} ${s.top}`;
            return c.tied ? `Tied for the ${top}.` : `The ${top} of anyone.`;
        }
        case "average":
            return s.average(num(c.average), num(c.mine));
        case "month":
            return "That's more than half the month.";
    }
}

export const placeText = (p: Place) => (p.tied ? `Tied for ${ordinal(p.rank)}` : `${ordinal(p.rank)} place`);

const countOf = (n: number, one: string, many: string) => `${n} ${n === 1 ? one : many}`;

export const totalOf = (i: Interactions) =>
    i.reactions_got + i.reactions_given + i.replies_got + i.replies_given;
export const interactionsText = (n: number) => countOf(n, "interaction", "interactions");

// nightCountsText is how much was said on a night: "4 notes · 7 replies".
export const nightCountsText = (notes: number, replies: number) =>
    [notes > 0 && countOf(notes, "note", "notes"), replies > 0 && countOf(replies, "reply", "replies")]
        .filter(Boolean)
        .join(" · ");

// sidesOf is what happened on your nights and what you did on others', leaving
// out what there's none of. They belong to a night, not to its photo.
export function sidesOf(i: Interactions): { title: string; lines: string[] }[] {
    const lines = (reactions: number, replies: number) =>
        [
            reactions > 0 && countOf(reactions, "reaction", "reactions"),
            replies > 0 && countOf(replies, "reply", "replies"),
        ].filter((x) => x !== false);
    return [
        { title: "On your nights", lines: lines(i.reactions_got, i.replies_got) },
        { title: "On others' nights", lines: lines(i.reactions_given, i.replies_given) },
    ].filter((s) => s.lines.length > 0);
}

// Fact is one of the poster's: a big word or number and what it is.
export interface Fact {
    key: string;
    big: string;
    small: string;
}

// factsOf is the last slide's facts, five at most.
export function factsOf(s: Summary, palette: Map<ColorKey, Color>, talk?: Interactions): Fact[] {
    const out: Fact[] = [];
    if (s.seen > 0) out.push({ key: "nights", big: `${s.seen} of ${s.of}`, small: "nights seen" });
    const top = s.colors[0];
    if (top) out.push({ key: "color", big: palette.get(top)?.label ?? top, small: "most seen color" });
    if (s.average > 0) out.push({ key: "stars", big: `★ ${s.average.toFixed(1)}`, small: "average rating" });
    if (s.played)
        out.push(
            s.place
                ? { key: "prudle", big: ordinal(s.place.rank), small: `in Prudle, ${s.points} points` }
                : { key: "prudle", big: String(s.points), small: "Prudle points" },
        );
    if (talk) out.push({ key: "interactions", big: String(totalOf(talk)), small: "reactions and replies" });
    return out;
}

// shareText is your December for a message: only what there is to say, nobody
// else named, the link last.
export function shareText(year: number, s: Summary, palette: Map<ColorKey, Color>, site: string): string {
    const facts: string[] = [];
    if (s.average > 0) facts.push(`★ ${s.average.toFixed(1)} average`);
    const top = s.colors[0];
    if (top) facts.push(`top color ${(palette.get(top)?.label ?? top).toLowerCase()}`);
    if (s.place) facts.push(`${ordinal(s.place.rank)} in Prudle`);
    else if (s.points > 0) facts.push(`${s.points} Prudle points`);
    return [
        `My ${year} Pruhue Wrapped`,
        s.seen > 0 && `I saw the Pru ${s.seen} of ${s.of} nights`,
        facts.join(" · "),
        site,
    ]
        .filter(Boolean)
        .join("\n");
}

// clock is minutes from noon as a time: 300 is "5 PM", 312 "5:12 PM".
export function clock(minutes: number): string {
    const t = (((minutes + 720) % 1440) + 1440) % 1440;
    const m = t % 60;
    return `${hour12(Math.floor(t / 60))}${m ? `:${String(m).padStart(2, "0")}` : ""} ${t < 720 ? "AM" : "PM"}`;
}

export const hour12 = (h: number) => h % 12 || 12;

// Whether this browser has opened a year's Wrapped: the home page's card drops
// its sticker after that.
const SEEN = "prulights.wrapped.seen.";

export function wrappedSeen(year: number): boolean {
    try {
        return localStorage.getItem(SEEN + year) !== null;
    } catch {
        return false;
    }
}

export function markWrappedSeen(year: number) {
    try {
        localStorage.setItem(SEEN + year, "1");
    } catch {}
}
