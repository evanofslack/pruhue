import type { ColorKey } from "@/interfaces/schedule";
import type { PrudleScore } from "@/interfaces/api";

// Prudle: guess the night's exact set of colors. A guess is a whole set; it
// wins only when it is the answer, no more and no fewer. Every color comes
// back correct, close (same family, see CLOSE) or wrong, and the guess's size
// comes back against the night's count (fewer, more or exact), so the count is
// narrowed, never told. Correct colors stay in the next guess, since
// leaving one out can never win. The server grades every real guess
// (backend/prudle); this file draws the board, checks a guess before it's
// sent, and grades practice games on past nights (guess, the same rules).

// backend/prudle's Tries and MaxPicks, for practice; a real game's come with it.
export const TRIES = 6;
export const MAX_PICKS = 3;

export type Mark = "hit" | "close" | "miss";
export type CountMark = "fewer" | "more" | "exact";

export interface Pick {
    key: ColorKey;
    mark: Mark;
    carried?: boolean; // found on before this guess
}

export interface Turn {
    picks: Pick[]; // the whole guess: carried colors first, then the new ones
    size: number;
    count: CountMark;
}

// CLOSE are the families a near guess counts in: gold for yellow says "close".
// Each color is in at most one, so the grid can lay a family out as a row and
// "close" reads as "another color in this row is on". Black and rainbow are
// close to nothing. backend/prudle's Families is the same.
export const CLOSE: ColorKey[][] = [
    ["red", "maroon", "pink"],
    ["yellow", "gold", "orange"],
    ["blue", "purple"],
    ["green", "teal"],
    ["white", "silver"],
];

// GRID is the swatch layout: the families in rows, the loners last.
export const GRID: ColorKey[][] = [...CLOSE, ["black", "rainbow"]];

// GLYPH is each mark by its shape: correct, close, wrong. Shape, not tint,
// carries it (the marks sit on colored swatches, and some players are
// colorblind). Safe to share: it says nothing about which colors.
export const GLYPH: Record<Mark, string> = { hit: "✓", close: "~", miss: "✗" };

const MARK_ORDER: Mark[] = ["hit", "close", "miss"];

// byMark orders a guess good news first: correct, close, wrong.
export function byMark(t: Turn): Pick[] {
    return [...t.picks].sort((a, b) => MARK_ORDER.indexOf(a.mark) - MARK_ORDER.indexOf(b.mark));
}

const setKey = (keys: ColorKey[]) => [...keys].sort().join(",");

// canPick is whether a color can be added to the next guess.
export function canPick(g: { won?: boolean; on: ColorKey[]; out: Map<ColorKey, Mark> }, key: ColorKey) {
    return !g.won && !g.on.includes(key) && !g.out.has(key);
}

// guessError says why the new picks aren't a guess yet, or "" when they are.
// The guess is the colors found on plus the picks. backend/prudle's Check.
export function guessError(
    g: { won?: boolean; on: ColorKey[]; out: Map<ColorKey, Mark>; turns: Turn[] },
    picks: ColorKey[],
    maxPicks: number,
): string {
    if (g.won) return "Solved";
    const size = g.on.length + picks.length;
    if (!size) return "Pick a color";
    if (picks.some((k) => !canPick(g, k))) return "Already guessed";
    if (size > maxPicks) return `At most ${maxPicks} colors`;
    const key = setKey([...g.on, ...picks]);
    if (g.turns.some((t) => setKey(t.picks.map((p) => p.key)) === key)) return "Already guessed";
    return "";
}

// countRange is what all the guesses together say of the count: from one
// more than the largest "more" to one less than the smallest "fewer", within
// 1 to maxPicks, or just the size a guess was told was exact.
export function countRange(turns: Turn[], maxPicks: number): [number, number] {
    const exact = turns.find((t) => t.count === "exact");
    if (exact) return [exact.size, exact.size];
    const lo = Math.max(1, ...turns.filter((t) => t.count === "more").map((t) => t.size + 1));
    const hi = Math.min(maxPicks, ...turns.filter((t) => t.count === "fewer").map((t) => t.size - 1));
    return [Math.min(lo, hi), hi];
}

// known is the count once the guesses have narrowed it to one, whether or not
// a guess was that size.
export function known(turns: Turn[], maxPicks: number): number | undefined {
    const [lo, hi] = countRange(turns, maxPicks);
    return lo === hi ? lo : undefined;
}

// countText is the count as a range: "Colors: 1 to 3", "Colors: 2 or 3", and
// "Colors: 2 ✓" once it's narrowed to one.
export function countText(turns: Turn[], maxPicks: number): string {
    const [lo, hi] = countRange(turns, maxPicks);
    if (lo === hi) return `Colors: ${lo} ${GLYPH.hit}`;
    return `Colors: ${lo} ${hi === lo + 1 ? "or" : "to"} ${hi}`;
}

// countMark is a turn's count in a few characters: "< 3", "> 1", "= 2".
export function countMark(t: Turn): string {
    return { fewer: "<", more: ">", exact: "=" }[t.count] + " " + t.size;
}

// countWords is what a turn's size said of the count, plainly: "1 is too
// few", "3 is too many", "2 is right".
export function countWords(t: Turn): string {
    return `${t.size} is ` + { fewer: "too many", more: "too few", exact: "right" }[t.count];
}

// marksLabel is a turn's marks in words, for screen readers: "1 correct, 1 close".
export function marksLabel(t: Turn): string {
    const words: Record<Mark, string> = { hit: "correct", close: "close", miss: "wrong" };
    return MARK_ORDER.map((m) => [m, t.picks.filter((p) => p.mark === m).length] as const)
        .filter(([, n]) => n > 0)
        .map(([m, n]) => `${n} ${words[m]}`)
        .join(", ");
}

// glyphs is a turn as marks, good news first; it names no colors.
export function glyphs(t: Turn): string {
    return byMark(t)
        .map((p) => GLYPH[p.mark])
        .join("");
}

// shareText is a finished game without its colors.
export function shareText(date: string, turns: Turn[], how: "won" | "lost" | "passed"): string {
    const n = turns.length;
    const head =
        how === "won"
            ? `Prudle ${date} · ${n} ${n === 1 ? "guess" : "guesses"}`
            : `Prudle ${date} · ${how === "lost" ? "out of guesses" : "peeked"}`;
    return [head, ...turns.map((t) => `${glyphs(t)}  ${countMark(t)}`)].join("\n");
}

// families with a close mark: their open colors are the ones to try
export function warm(out: Map<ColorKey, Mark>): Set<ColorKey> {
    return new Set(CLOSE.filter((f) => f.some((k) => out.get(k) === "close")).flat());
}

// Game is a practice game: the answer is known, so guess grades here.
export interface Game {
    answer: ColorKey[];
    turns: Turn[];
    on: ColorKey[]; // found, in the order found
    out: Map<ColorKey, Mark>;
    won: boolean;
}

export const newGame = (answer: ColorKey[]): Game => ({
    answer: [...new Set(answer)],
    turns: [],
    on: [],
    out: new Map(),
    won: false,
});

export const lost = (g: Game) => !g.won && g.turns.length >= TRIES;

// guess grades picks (the new colors; found ones ride along) the way
// backend/prudle's Guess does, or returns the game unchanged when they aren't
// a guess.
export function guess(g: Game, picks: ColorKey[]): Game {
    if (lost(g) || guessError(g, picks, MAX_PICKS)) return g;
    const on = [...g.on];
    const out = new Map(g.out);
    const turn: Turn = {
        picks: g.on.map((key) => ({ key, mark: "hit", carried: true })),
        size: 0,
        count: "exact",
    };
    for (const key of picks) {
        const mark: Mark = g.answer.includes(key)
            ? "hit"
            : g.answer.some((a) => a !== key && CLOSE.some((f) => f.includes(a) && f.includes(key)))
              ? "close"
              : "miss";
        if (mark === "hit") on.push(key);
        else out.set(key, mark);
        turn.picks.push({ key, mark });
    }
    turn.size = turn.picks.length;
    const n = g.answer.length;
    turn.count = turn.size === n ? "exact" : turn.size > n ? "fewer" : "more";
    return { ...g, on, out, turns: [...g.turns, turn], won: turn.size === n && on.length === n };
}

// Scoring, backend/prudle's Score: a night is worth its tier; a win scores the
// worth less 2 for each wrong color (close ones too), never under 1, and won
// on the first guess is Called it, +20% of the worth. A loss or a peek is 0.
// The server scores December; practice scores here.
export type Tier = "easy" | "medium" | "hard";
export const WORTH: Record<Tier, number> = { easy: 10, medium: 20, hard: 30 };
export const TIER_WORD: Record<Tier, string> = { easy: "Easy", medium: "Medium", hard: "Hard" };

export function score(turns: Turn[], won: boolean, tier: Tier): PrudleScore {
    const worth = WORTH[tier];
    const wrong = turns.reduce((n, t) => n + t.picks.filter((p) => p.mark !== "hit").length, 0);
    const calledIt = won && turns.length === 1;
    const bonus = calledIt ? worth / 5 : 0;
    const points = won ? Math.max(1, worth - 2 * wrong) + bonus : 0;
    return { tier, worth, wrong, called_it: calledIt, bonus, points };
}

// TIER_PIPS is how many pips a tier's chip shows: the pips say it, the tint helps.
export const TIER_PIPS: Record<Tier, number> = { easy: 1, medium: 2, hard: 3 };

// ReceiptLine is one line of a score's working, its number signed.
export interface ReceiptLine {
    kind: "wrong" | "floor" | "called" | "gone";
    label: string;
    value: string;
}

// receipt is a game's working from the night's worth to its points: the wrong
// colors, the lift when a win would score under 1, and Called it. A loss or a
// peek gives up the whole worth.
export function receipt(s: PrudleScore, status: "won" | "lost" | "passed"): ReceiptLine[] {
    if (status !== "won") {
        return [{ kind: "gone", label: status === "lost" ? "Out of guesses" : "Peeked", value: `−${s.worth}` }];
    }
    const lines: ReceiptLine[] = [];
    const cost = 2 * s.wrong;
    if (s.wrong > 0) {
        lines.push({
            kind: "wrong",
            label: `${s.wrong} wrong ${s.wrong === 1 ? "color" : "colors"}`,
            value: `−${cost}`,
        });
    }
    const lift = s.points - s.bonus - (s.worth - cost);
    if (lift > 0) lines.push({ kind: "floor", label: "A win is at least 1", value: `+${lift}` });
    if (s.called_it) lines.push({ kind: "called", label: "Called it", value: `+${s.bonus}` });
    return lines;
}

// ordinal is 1st, 2nd, 3rd, 4th … 11th, 12th, 13th, 21st.
export function ordinal(n: number): string {
    const teen = n % 100 >= 11 && n % 100 <= 13;
    const end = teen ? "th" : ({ 1: "st", 2: "nd", 3: "rd" } as Record<number, string>)[n % 10] ?? "th";
    return `${n}${end}`;
}
