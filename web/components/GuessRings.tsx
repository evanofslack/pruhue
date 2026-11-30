import type { Color, ColorKey } from "@/interfaces/schedule";
import { bandsOf, soft } from "@/lib/palette";
import { type Mark, type Pick, type Turn, byMark } from "@/lib/prudle";

// A Prudle game as pictures: each guess is a ring like the crown's, split into
// one arc per color guessed, in that color. The arc's shape says how it did,
// so it reads without telling colors apart: correct is the whole arc, close
// fills its inner half, wrong is only an outline. A game is a row of them, a
// faint dot for each guess not used.

const SAY: Record<Mark, string> = { hit: "correct", close: "close", miss: "wrong" };

// COUNT is what a guess's size said of the count, short enough to sit under a ring.
const COUNT = { fewer: "too many", more: "too few", exact: "right count" };

const C = 20; // the ring's center in a 40×40 box
const OUT = 18;
const IN = 10.5;
const HALF = (OUT + IN) / 2;
const GAP = 9; // degrees between arcs, and at the top of a one-color ring

const at = (r: number, deg: number) => {
    const a = ((deg - 90) * Math.PI) / 180;
    return `${(C + r * Math.cos(a)).toFixed(2)} ${(C + r * Math.sin(a)).toFixed(2)}`;
};

// sector is the piece of ring from r0 to r1 between two angles (clockwise from the top).
function sector(r0: number, r1: number, a0: number, a1: number): string {
    const big = a1 - a0 > 180 ? 1 : 0;
    return [
        `M ${at(r1, a0)}`,
        `A ${r1} ${r1} 0 ${big} 1 ${at(r1, a1)}`,
        `L ${at(r0, a1)}`,
        `A ${r0} ${r0} 0 ${big} 0 ${at(r0, a0)}`,
        "Z",
    ].join(" ");
}

function Arc({
    pick,
    a0,
    a1,
    palette,
}: {
    pick: Pick;
    a0: number;
    a1: number;
    palette: Map<ColorKey, Color>;
}) {
    // a striped color (rainbow) is its bands side by side along the arc
    const bands = bandsOf([pick.key], palette).map(soft);
    const step = (a1 - a0) / bands.length;
    const inner = pick.mark === "close" ? HALF : OUT;
    return (
        <g>
            {pick.mark !== "miss" &&
                bands.map((b, i) => (
                    <path
                        key={i}
                        d={sector(IN, inner, a0 + i * step, a0 + (i + 1) * step)}
                        style={{ fill: b }}
                    />
                ))}
            <path
                d={sector(IN, OUT, a0, a1)}
                fill="none"
                className={pick.mark === "miss" ? "text-muted" : "text-subtle"}
                stroke="currentColor"
                strokeWidth={pick.mark === "miss" ? 1.6 : 1}
                strokeDasharray={pick.mark === "miss" ? "2.5 2" : undefined}
                strokeLinejoin="round"
            />
        </g>
    );
}

// GuessRing is one guess, good news first.
export function GuessRing({
    turn,
    palette,
    size = 36,
    win = false,
    label,
}: {
    turn: Turn;
    palette: Map<ColorKey, Color>;
    size?: number;
    win?: boolean;
    label?: string;
}) {
    const picks = byMark(turn);
    const span = 360 / Math.max(1, picks.length);
    const words = picks.map((p) => `${palette.get(p.key)?.label ?? p.key} ${SAY[p.mark]}`).join(", ");
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 40 40"
            role="img"
            aria-label={label ? `${label}: ${words}` : words}
            className="shrink-0 overflow-visible"
        >
            {win && (
                <circle
                    cx={C}
                    cy={C}
                    r={OUT + 2.2}
                    fill="none"
                    stroke="currentColor"
                    strokeWidth={1.6}
                    className="text-correct"
                />
            )}
            {picks.map((p, i) => (
                <Arc
                    key={p.key}
                    pick={p}
                    a0={i * span + GAP / 2}
                    a1={(i + 1) * span - GAP / 2}
                    palette={palette}
                />
            ))}
        </svg>
    );
}

// GuessRings is a game: a ring a guess, the winning one haloed, and a faint
// dot for each guess left when tries is given. With captions, each ring has
// what its size said of the count under it.
export function GuessRings({
    turns,
    palette,
    won = false,
    tries,
    size = 36,
    captions = false,
}: {
    turns: Turn[];
    palette: Map<ColorKey, Color>;
    won?: boolean;
    tries?: number;
    size?: number;
    captions?: boolean;
}) {
    const left = tries ? Math.max(0, tries - turns.length) : 0;
    return (
        <ol className={`flex flex-wrap items-start ${size < 30 ? "gap-1" : "gap-2"}`} aria-label="Guesses">
            {turns.map((t, i) => (
                <li key={i} className="flex flex-col items-center gap-1">
                    <GuessRing
                        turn={t}
                        palette={palette}
                        size={size}
                        win={won && i === turns.length - 1}
                        label={`Guess ${i + 1}`}
                    />
                    {captions && (
                        <span className="text-xs whitespace-nowrap text-muted">{COUNT[t.count]}</span>
                    )}
                </li>
            ))}
            {Array.from({ length: left }, (_, i) => (
                <li
                    key={`left${i}`}
                    aria-hidden
                    className="flex items-center justify-center"
                    style={{ width: size, height: size }}
                >
                    <span className="h-2 w-2 rounded-full bg-line" />
                </li>
            ))}
        </ol>
    );
}
