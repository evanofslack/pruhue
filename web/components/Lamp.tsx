import type { Color, ColorKey } from "@/interfaces/schedule";
import { bandsOf, soft, swatch } from "@/lib/palette";
import { type Mark, type Pick, type Turn, byMark } from "@/lib/prudle";

// A Prudle mark is a lamp in the color guessed. Its fill says how the color
// did, so it reads without telling colors apart: correct is lit, close is
// half lit, wrong is only its ring. A thin line outline keeps white, silver
// and yellow visible on paper.

const SAY: Record<Mark, string> = { hit: "correct", close: "close", miss: "wrong" };

// COUNT is what a guess's size said of the count, short enough to sit beside a row.
const COUNT = { fewer: "too many", more: "too few", exact: "right count" };

// Lamp is one mark. fill is a css background (a color, or a gradient for a
// striped color); ring is a css color, the first band of a striped one.
export function Lamp({
    mark,
    fill,
    ring = fill,
    size = 20,
}: {
    mark: Mark;
    fill: string;
    ring?: string;
    size?: number;
}) {
    return (
        <span
            aria-hidden
            className="relative inline-block shrink-0 rounded-full ring-1 ring-line"
            style={{ width: size, height: size, border: `${size < 16 ? 1.5 : 2}px solid ${ring}` }}
        >
            {mark !== "miss" && (
                <span
                    className="absolute inset-0 rounded-full"
                    style={{
                        background: fill,
                        clipPath: mark === "close" ? "inset(0 50% 0 0)" : undefined,
                    }}
                />
            )}
        </span>
    );
}

// ColorLamp is a mark in a palette color.
export function ColorLamp({
    pick,
    palette,
    size,
}: {
    pick: Pick;
    palette: Map<ColorKey, Color>;
    size?: number;
}) {
    const c = palette.get(pick.key);
    const fill = c ? swatch(c, palette) : "var(--color-subtle)";
    const ring = c ? soft(bandsOf([pick.key], palette)[0]) : "var(--color-subtle)";
    return <Lamp mark={pick.mark} fill={fill} ring={ring} size={size} />;
}

// say is a guess in words, good news first: "Red correct, Pink close".
export function say(t: Turn, palette: Map<ColorKey, Color>): string {
    return byMark(t)
        .map((p) => `${palette.get(p.key)?.label ?? p.key} ${SAY[p.mark]}`)
        .join(", ");
}

// LampRow is one guess as lamps, good news first. A winning row is ringed.
export function LampRow({
    turn,
    palette,
    size = 20,
    win = false,
    label,
}: {
    turn: Turn;
    palette: Map<ColorKey, Color>;
    size?: number;
    win?: boolean;
    label?: string;
}) {
    const words = say(turn, palette);
    return (
        <span
            role="img"
            aria-label={label ? `${label}: ${words}` : words}
            className={`inline-flex shrink-0 items-center rounded-full ${size < 20 ? "gap-1 px-1 py-0.5" : "gap-1.5 px-1.5 py-1"} ${
                win ? "ring-2 ring-correct" : ""
            }`}
        >
            {byMark(turn).map((p) => (
                <ColorLamp key={p.key} pick={p} palette={palette} size={size} />
            ))}
        </span>
    );
}

// LampRows is a game: a row a guess, the winning one ringed, then a faint dot
// for each guess left when tries is given. With captions, each row has what
// its size said of the count beside it.
export function LampRows({
    turns,
    palette,
    won = false,
    tries,
    size = 20,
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
    // rows hold up to three lamps; a fixed width keeps the captions in a column
    const width = 3 * size + 2 * (size < 20 ? 4 : 6) + 2 * (size < 20 ? 4 : 6);
    return (
        <ol className={`flex flex-col items-start ${size < 20 ? "gap-0.5" : "gap-1"}`} aria-label="Guesses">
            {turns.map((t, i) => (
                <li key={i} className="flex items-center gap-2">
                    <span className="flex" style={{ minWidth: width }}>
                        <LampRow
                            turn={t}
                            palette={palette}
                            size={size}
                            win={won && i === turns.length - 1}
                            label={`Guess ${i + 1}`}
                        />
                    </span>
                    {captions && (
                        <span className="text-sm whitespace-nowrap text-muted">{COUNT[t.count]}</span>
                    )}
                </li>
            ))}
            {left > 0 && (
                <li aria-hidden className="flex items-center gap-1.5 px-1.5 py-1">
                    {Array.from({ length: left }, (_, i) => (
                        <span key={i} className="h-2 w-2 rounded-full bg-line" />
                    ))}
                </li>
            )}
        </ol>
    );
}
