"use client";

import { Button } from "@mantine/core";
import type { Color, ColorKey } from "@/interfaces/schedule";
import { bandsOf, soft } from "@/lib/palette";
import { longDate } from "@/lib/format";
import { UNLIT } from "@/lib/blackout";
import {
    type Mark,
    type Turn,
    GRID,
    byMark,
    canPick,
    countWords,
    marksLabel,
    countText,
    known,
    warm,
} from "@/lib/prudle";
import { Tower } from "./Tower";

// The Prudle board, played on / (PrudleGame.tsx) and /prudle (practice). It's laid out like tonight on /: the tower on the left (on a
// phone, on top) and the game beside it. The crown fills in as colors are
// found; the count line says what the guesses said of how many; the grid is
// small chips, a family to a row, marked correct, close or wrong.

export const WORD: Record<Mark, string> = { hit: "Correct", close: "Close", miss: "Wrong" };

// TINT is each mark's muted tint. The shape is what says it; the tint only helps.
const TINT: Record<Mark, string> = { hit: "text-correct", close: "text-close", miss: "text-muted" };

// MarkIcon is a mark by its shape: a check for correct, a wave for close, a
// cross for wrong (GLYPH as a drawing).
export function MarkIcon({ mark, size = 14, tint = true }: { mark: Mark; size?: number; tint?: boolean }) {
    const d = {
        hit: "M2.5 7.5 L5.5 10.5 L11.5 3.5",
        close: "M2 8 C4 4.5 5.5 4.5 7 7 S10 9.5 12 6",
        miss: "M3.5 3.5 L10.5 10.5 M10.5 3.5 L3.5 10.5",
    }[mark];
    return (
        <svg
            width={size}
            height={size}
            viewBox="0 0 14 14"
            className={`shrink-0 ${tint ? TINT[mark] : ""}`}
            aria-hidden
        >
            <path
                d={d}
                fill="none"
                stroke="currentColor"
                strokeWidth={2.25}
                strokeLinecap="round"
                strokeLinejoin="round"
            />
        </svg>
    );
}

// Dot is a guess used (filled) or left (hollow).
function Dot({ used, size = 12 }: { used: boolean; size?: number }) {
    const c = size / 2;
    return (
        <svg width={size} height={size} viewBox={`0 0 ${size} ${size}`} className="shrink-0" aria-hidden>
            <circle
                cx={c}
                cy={c}
                r={c - 1.25}
                fill={used ? "currentColor" : "none"}
                stroke="currentColor"
                strokeWidth={2}
            />
        </svg>
    );
}

// crown is the tower's bands: the answer once it's shown, else the colors
// found, then empty bands once the count is known, or one unlit band.
export function crown(
    on: ColorKey[],
    turns: Turn[],
    answer: ColorKey[] | undefined,
    palette: Map<ColorKey, Color>,
    maxPicks: number,
): string[] {
    if (answer?.length) return bandsOf(answer, palette);
    const lit = on.length ? bandsOf(on, palette) : [];
    const n = known(turns, maxPicks);
    const unlit = n !== undefined ? Math.max(0, n - on.length) : lit.length ? 0 : 1;
    const bands = [...lit, ...Array<string>(unlit).fill(UNLIT)];
    return bands.length ? bands : [UNLIT];
}

interface BoardProps {
    date: string;
    label: string; // "Tonight's Prudle"
    when?: string; // the date as shown, else longDate (practice says the year)
    scene?: boolean; // the scene at tonight's size on / (practice); on a phone only its top until the game ends
    cause: string;
    bands: string[];
    palette: Map<ColorKey, Color>;
    turns: Turn[];
    on: ColorKey[];
    out: Map<ColorKey, Mark>;
    tries: number;
    maxPicks: number;
    over: boolean;
    picks: ColorKey[];
    error: string; // why the picks aren't a guess yet
    busy?: boolean;
    onToggle: (k: ColorKey) => void;
    onSubmit: () => void;
    // beside the Guess button: "give up", "Just show me"
    aside?: React.ReactNode;
    // in place of the game once it's over
    result?: React.ReactNode;
    // under the game: a failed guess
    note?: React.ReactNode;
    // last in the game column, playing or over: practice's mode
    foot?: React.ReactNode;
}

export function PrudleBoard(p: BoardProps) {
    const last = p.turns.at(-1);
    const hints = warm(p.out);
    const size = p.on.length + p.picks.length;
    const g = { on: p.on, out: p.out, won: p.over };
    const title = p.over ? "The Prudential Tower" : "The Prudential Tower, its colors still to guess";
    return (
        <div
            className={`flex flex-col gap-5 sm:flex-row sm:items-start ${p.scene ? "sm:gap-10" : "sm:gap-8"}`}
        >
            <div
                className={`relative overflow-hidden rounded-2xl shadow-lg sm:sticky sm:top-4 sm:shrink-0 ${
                    p.scene
                        ? "sm:self-start dark:-mx-4 dark:-mt-8 dark:rounded-none dark:shadow-none sm:dark:mx-0 sm:dark:mt-0 sm:dark:rounded-2xl"
                        : ""
                }`}
            >
                {p.scene ? (
                    // on a phone, only the crown while playing (.scene-crop in index.css)
                    <div className="scene-frame">
                        <div className="scene-crop" data-cropped={p.over ? undefined : ""}>
                            <Tower bands={p.bands} night={p.date} className="scene block" title={title} />
                        </div>
                    </div>
                ) : (
                    <Tower
                        bands={p.bands}
                        night={p.date}
                        className="block h-[34dvh] min-h-[220px] w-full sm:h-[clamp(420px,64dvh,620px)] sm:w-[calc(clamp(420px,64dvh,620px)*480/760)]"
                        title={title}
                    />
                )}
            </div>

            <div className="flex w-full min-w-0 flex-col gap-4 sm:pt-4">
                <div>
                    <p className="text-lg text-muted">
                        <span className="font-bold text-fg">{p.label}</span> · {p.when ?? longDate(p.date)}
                    </p>
                    <h1 className="text-3xl leading-tight font-bold sm:text-4xl">{p.cause}</h1>
                </div>

                {p.over ? (
                    p.result
                ) : (
                    <>
                        <div className="flex flex-wrap items-center justify-between gap-x-4 gap-y-1">
                            <span className="text-xl font-bold" aria-live="polite">
                                {countText(p.turns, p.maxPicks)}
                            </span>
                            <Tries used={p.turns.length} tries={p.tries} />
                        </div>

                        {last ? (
                            <LastGuess turn={last} palette={p.palette} />
                        ) : (
                            <p className="flex flex-wrap items-center gap-x-3 gap-y-1 text-sm text-muted">
                                Pick the colors, then Guess.
                                <Key />
                            </p>
                        )}

                        <ColorGrid
                            palette={p.palette}
                            mark={(k) => (p.on.includes(k) ? "hit" : p.out.get(k))}
                            picked={(k) => p.picks.includes(k)}
                            hint={(k) => hints.has(k) && canPick(g, k)}
                            onClick={p.onToggle}
                        />

                        {p.note}
                        <div className="flex items-center gap-3">
                            <Button
                                size="lg"
                                className="flex-1"
                                disabled={!!p.error || p.busy}
                                loading={p.busy}
                                onClick={p.onSubmit}
                            >
                                {p.error && (p.picks.length || p.on.length)
                                    ? p.error
                                    : `Guess ${size || ""} ${size === 1 ? "color" : size ? "colors" : ""}`.trim()}
                            </Button>
                            {p.aside}
                        </div>

                        {p.turns.length > 1 && <History turns={p.turns} />}
                    </>
                )}
                {p.foot}
            </div>
        </div>
    );
}

// ColorGrid is the palette as small chips, one family to a row (GRID), so
// "close" reads as "another color in this row is on". Report colors uses it
// too, with no marks.
export function ColorGrid({
    palette,
    mark,
    picked,
    hint,
    onClick,
}: {
    palette: Map<ColorKey, Color>;
    mark?: (k: ColorKey) => Mark | undefined;
    picked: (k: ColorKey) => boolean;
    hint?: (k: ColorKey) => boolean;
    onClick: (k: ColorKey) => void;
}) {
    return (
        <div className="flex flex-col gap-1.5">
            {GRID.map((row, i) => (
                <div key={i} className="grid grid-cols-3 gap-1.5">
                    {row.map((k) => {
                        const c = palette.get(k);
                        if (!c) return null;
                        return (
                            <Chip
                                key={k}
                                c={c}
                                palette={palette}
                                mark={mark?.(k)}
                                picked={picked(k)}
                                hint={hint?.(k) ?? false}
                                onClick={() => onClick(k)}
                            />
                        );
                    })}
                </div>
            ))}
        </div>
    );
}

// Chip is one color: a small swatch and its name. Colors marked on are
// locked into the next guess.
function Chip({
    c,
    palette,
    mark,
    picked,
    hint,
    onClick,
}: {
    c: Color;
    palette: Map<ColorKey, Color>;
    mark: Mark | undefined;
    picked: boolean;
    hint: boolean;
    onClick: () => void;
}) {
    return (
        <button
            type="button"
            onClick={onClick}
            disabled={!!mark}
            aria-pressed={picked || mark === "hit"}
            aria-label={mark ? `${c.label}: ${WORD[mark]}` : c.label}
            className={`flex min-h-11 min-w-0 items-center gap-1.5 rounded-lg px-1 py-1 text-left text-sm font-medium transition ${
                picked || mark === "hit"
                    ? "bg-raised ring-2 ring-accent"
                    : hint
                      ? "outline-2 -outline-offset-2 outline-fg/60 outline-dashed"
                      : "hover:bg-panel"
            } ${mark === "miss" ? "opacity-40" : mark === "close" ? "opacity-70" : "active:scale-95"}`}
        >
            <MarkedSwatch c={c} palette={palette} mark={mark} className="h-7 w-7 sm:h-8 sm:w-8" />
            <span className="truncate">{c.label}</span>
        </button>
    );
}

// MarkedSwatch is a color's swatch with its mark on it: struck through for
// The mark sits on it in a small badge, by shape. The home page's Prudle card draws with it too.
export function MarkedSwatch({
    c,
    palette,
    mark,
    className,
}: {
    c: Color;
    palette: Map<ColorKey, Color>;
    mark: Mark | undefined;
    className: string;
}) {
    return (
        <span
            className={`relative flex shrink-0 items-center justify-center overflow-hidden rounded-full border border-line ${className}`}
            style={{ background: swatch(c, palette) }}
        >
            {mark && (
                <span className="rounded-full bg-surface/85 p-0.5">
                    <MarkIcon mark={mark} size={14} />
                </span>
            )}
        </span>
    );
}

// Key is the marks in one line.
function Key() {
    return (
        <span className="inline-flex items-center gap-3">
            {(["hit", "close", "miss"] as Mark[]).map((m) => (
                <span key={m} className="inline-flex items-center gap-1">
                    <MarkIcon mark={m} size={14} />
                    {WORD[m]}
                </span>
            ))}
        </span>
    );
}

// Tries is the guesses as dots: filled for used.
function Tries({ used, tries }: { used: number; tries: number }) {
    return (
        <span
            className="flex items-center gap-1 text-sm text-muted"
            aria-label={`${used} of ${tries} guesses`}
        >
            {Array.from({ length: tries }, (_, i) => (
                <Dot key={i} used={i < used} />
            ))}
            <span className="ml-1 tabular-nums">{`${used}/${tries} guesses`}</span>
        </span>
    );
}

// LastGuess is the last guess as one row of small chips, good news first,
// and what its size said of the count.
function LastGuess({ turn, palette }: { turn: Turn; palette: Map<ColorKey, Color> }) {
    return (
        <div className="flex flex-col gap-1.5 rounded-xl bg-panel px-3 py-2" aria-live="polite">
            <ul className="flex flex-wrap gap-x-3 gap-y-1">
                {byMark(turn).map((p) => {
                    const c = palette.get(p.key);
                    return (
                        <li
                            key={p.key}
                            className={`inline-flex items-center gap-1.5 ${p.mark === "miss" ? "text-muted" : ""}`}
                        >
                            {c && (
                                <span
                                    className="h-4 w-4 rounded-full border border-line"
                                    style={{ background: swatch(c, palette) }}
                                />
                            )}
                            <span className="font-medium">{c?.label ?? p.key}</span>
                            <MarkIcon mark={p.mark} size={14} />
                            <span className="text-sm">{WORD[p.mark]}</span>
                        </li>
                    );
                })}
            </ul>
            <p className="text-sm text-muted">
                {turn.count === "fewer"
                    ? `Fewer than ${turn.size} colors tonight.`
                    : turn.count === "more"
                      ? `More than ${turn.size} ${turn.size === 1 ? "color" : "colors"} tonight.`
                      : `${turn.size} is the right number.`}
                {turn.picks.some((p) => p.mark === "close") &&
                    " Close: another color in its row is in tonight's colors."}
            </p>
        </div>
    );
}

// History is the guesses as rows of marks with what their size said of the count.
export function History({ turns }: { turns: Turn[] }) {
    return (
        <ol className="flex flex-col gap-1 text-base">
            {turns.map((t, i) => (
                <li key={i} className="flex items-center gap-3">
                    <span className="w-16 shrink-0 text-muted">Guess {i + 1}</span>
                    <span className="flex items-center gap-1.5" role="img" aria-label={marksLabel(t)}>
                        {byMark(t).map((p, j) => (
                            <MarkIcon key={j} mark={p.mark} size={18} />
                        ))}
                    </span>
                    <span className="ml-auto text-muted">{countWords(t)}</span>
                </li>
            ))}
        </ol>
    );
}

export function swatch(c: Color, palette: Map<ColorKey, Color>): string {
    const bands = bandsOf([c.key], palette);
    if (bands.length === 1) return soft(bands[0]);
    return `linear-gradient(90deg, ${bands.map((b) => soft(b)).join(", ")})`;
}
