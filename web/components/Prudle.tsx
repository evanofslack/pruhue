"use client";

import { Button } from "@mantine/core";
import type { Color, ColorKey } from "@/interfaces/schedule";
import { bandsOf, swatch } from "@/lib/palette";
import { longDate } from "@/lib/format";
import { UNLIT } from "@/lib/blackout";
import { type Mark, type Turn, GRID, byMark, canPick, countText, known, warm } from "@/lib/prudle";
import { ColorLamp, Lamp, LampRows } from "./Lamp";
import { Tower } from "./Tower";

// The Prudle board, played on / (PrudleGame.tsx) and /prudle (practice). It's laid out like tonight on /: the tower on the left (on a
// phone, on top) and the game beside it. The crown fills in as colors are
// found; the count line says what the guesses said of how many; the grid is
// small chips, a family to a row, marked correct, close or wrong.

export const WORD: Record<Mark, string> = { hit: "Correct", close: "Close", miss: "Wrong" };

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

                        {p.turns.length > 1 && <LampRows turns={p.turns} palette={p.palette} captions />}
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
            <ChipLamp c={c} palette={palette} mark={mark} />
            <span className="truncate">{c.label}</span>
        </button>
    );
}

// ChipLamp is a chip's color: the plain swatch until it's guessed, then its lamp.
function ChipLamp({ c, palette, mark }: { c: Color; palette: Map<ColorKey, Color>; mark: Mark | undefined }) {
    if (mark) return <ColorLamp pick={{ key: c.key, mark }} palette={palette} size={28} />;
    return (
        <span
            aria-hidden
            className="h-7 w-7 shrink-0 rounded-full ring-1 ring-line"
            style={{ background: swatch(c, palette) }}
        />
    );
}

// Key is the marks in one line, as lamps in a plain grey.
function Key() {
    return (
        <span className="inline-flex items-center gap-3">
            {(["hit", "close", "miss"] as Mark[]).map((m) => (
                <span key={m} className="inline-flex items-center gap-1.5">
                    <Lamp mark={m} fill="var(--color-muted)" size={16} />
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
                            <ColorLamp pick={p} palette={palette} size={18} />
                            <span className="font-medium">{c?.label ?? p.key}</span>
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
