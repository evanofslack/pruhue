"use client";

import { useState } from "react";
import Link from "next/link";
import { Alert, Button, Skeleton } from "@mantine/core";
import type { PrudleGuess, PrudleNight, PrudleState } from "@/interfaces/api";
import type { Color, ColorKey } from "@/interfaces/schedule";
import { api, json, useApi } from "@/lib/api";
import { usePrudle } from "@/lib/blackout";
import { usePalette } from "@/lib/palette";
import { type Mark, type Turn, guessError, shareText } from "@/lib/prudle";
import { PersonLink } from "./PersonLink";
import { GuessRings } from "./GuessRings";
import { ResultHeading, STATUS_WORD, ScoreReceipt } from "./PrudleBits";
import { Rank, Standings } from "./Standings";
import { MarkedSwatch, PrudleBoard as Board, WORD, crown } from "./Prudle";

// Prudle on the home page, December only. PrudleBoard is tonight's game, in
// the place of tonight's colors until it's over; the server grades each guess
// and never sends the answer before then. PrudleResult, PrudleSection (your
// wins and streak, and how the family did tonight) and PrudleSignIn come after.
// Outside December, PracticeCard leads to /prudle.

// a guess, or {} to pass
const post = <T,>(path: string, body: PrudleGuess | Record<string, never>) =>
    api<T>(path, { method: "POST", body: json(body) });

export function PrudleBoard({ date }: { date: string }) {
    const { data, error, reload } = useApi<PrudleState>(`/me/prudle/${date}`);
    const palette = usePalette();
    if (error && !data) {
        return (
            <Alert color="red" variant="light" title="Prudle didn't load">
                {error.message}{" "}
                <button type="button" className="underline" onClick={reload}>
                    Try again
                </button>
            </Alert>
        );
    }
    if (!data || !palette) return <Skeleton height={640} radius="lg" />;
    return <Game key={data.date} initial={data} palette={palette} />;
}

function Game({ initial, palette }: { initial: PrudleState; palette: Map<ColorKey, Color> }) {
    const prudle = usePrudle();
    const [st, setSt] = useState(initial);
    const [picks, setPicks] = useState<ColorKey[]>([]);
    const [busy, setBusy] = useState(false);
    const [failed, setFailed] = useState("");
    const [peek, setPeek] = useState(false);

    const out = new Map(st.out.map((p) => [p.key as ColorKey, p.mark as Mark]));
    const turns = st.turns as Turn[];
    const on = st.found as ColorKey[];
    const g = { on, out, turns, won: !st.can_play };
    const error = guessError(g, picks, st.max_picks);

    const send = async (path: string, body: PrudleGuess | Record<string, never>) => {
        setBusy(true);
        setFailed("");
        try {
            const next = await post<PrudleState>(path, body);
            setSt(next);
            setPicks([]);
            if (next.status !== "playing") prudle.reload(); // the colors show now
        } catch (e) {
            setFailed((e as Error).message);
        } finally {
            setBusy(false);
        }
    };
    const submit = () => !error && !busy && send(`/me/prudle/${st.date}/guesses`, { colors: picks });
    const toggle = (k: ColorKey) => {
        if (!st.can_play || on.includes(k) || out.has(k)) return;
        setPicks((p) => (p.includes(k) ? p.filter((x) => x !== k) : [...p, k]));
    };

    return (
        <section id="prudle" aria-label="Tonight's Prudle" className="scroll-mt-4">
            <Board
                scene
                date={st.date}
                label="Tonight's Prudle"
                cause={st.cause}
                bands={crown(on, turns, st.answer as ColorKey[] | undefined, palette, st.max_picks)}
                palette={palette}
                turns={turns}
                on={on}
                out={out}
                tries={st.tries}
                maxPicks={st.max_picks}
                over={!st.can_play}
                picks={picks}
                error={error}
                busy={busy}
                onToggle={toggle}
                onSubmit={submit}
                note={
                    failed && (
                        <Alert color="red" variant="light">
                            {failed}
                        </Alert>
                    )
                }
                aside={
                    peek ? null : (
                        <button
                            type="button"
                            onClick={() => setPeek(true)}
                            className="px-2 py-3 text-muted hover:text-fg"
                        >
                            Just show me
                        </button>
                    )
                }
                result={null}
            />
            {peek && st.can_play && (
                <div className="mt-3 flex flex-wrap items-center justify-end gap-3 text-lg">
                    Show tonight&apos;s colors?
                    <Button variant="default" onClick={() => send(`/me/prudle/${st.date}/pass`, {})}>
                        Show me
                    </Button>
                    <button type="button" className="px-2 py-3 text-muted" onClick={() => setPeek(false)}>
                        Keep playing
                    </button>
                </div>
            )}
        </section>
    );
}

// PrudleResult is how tonight's game went, under tonight's colors.
export function PrudleResult({ date }: { date: string }) {
    const { data } = useApi<PrudleState>(`/me/prudle/${date}`);
    const palette = usePalette();
    const [shared, setShared] = useState(false);
    if (!data || data.status === "playing") return null;
    const n = data.turns.length;
    const turns = data.turns as Turn[];
    const status = data.status as "won" | "lost" | "passed";
    const share = async () => {
        const text = shareText(date, turns, status);
        try {
            if (navigator.share) await navigator.share({ text });
            else await navigator.clipboard.writeText(text);
            setShared(true);
        } catch {}
    };
    return (
        <div className="flex flex-col gap-3 rounded-xl bg-panel p-4 text-left" aria-label="Your Prudle">
            <ResultHeading label="Tonight's Prudle" status={status} calledIt={!!data.score?.called_it} />
            {n > 0 && palette && (
                <GuessRings
                    turns={turns}
                    palette={palette}
                    won={status === "won"}
                    tries={data.tries}
                    captions
                />
            )}
            {data.score && <ScoreReceipt score={data.score} status={status} />}
            {n > 0 && (
                <Button variant="default" size="md" className="self-start" onClick={share}>
                    {shared ? "Copied" : "Share"}
                </Button>
            )}
        </div>
    );
}

// PrudleSection is a small card: your place, wins and streak, once you've
// played tonight how the family did, the top of the board, and the way to
// practice and your past rounds.
export function PrudleSection({ tonight }: { tonight: string }) {
    const { summary } = usePrudle();
    if (!summary?.season || summary.off) return null;
    if (!summary.done && summary.games.length === 0) return null;
    return (
        <section
            id={summary.done || !summary.playable ? "prudle" : "prudle-card"}
            aria-label="Prudle"
            className="flex scroll-mt-4 flex-col gap-3"
        >
            <div className="flex flex-wrap items-baseline gap-x-4">
                <h2 className="text-2xl font-bold">Prudle</h2>
                <span className="text-lg text-muted">
                    <Rank />
                    {summary.won} won
                    {summary.streak > 0 && ` · ${summary.streak} in a row`}
                </span>
            </div>
            {summary.done && <Family date={tonight} />}
            <Standings />
            <Button
                component={Link}
                href="/prudle"
                variant="default"
                size="lg"
                className="w-full sm:w-auto sm:self-start"
            >
                Practice &amp; past rounds
            </Button>
        </section>
    );
}

// Family is how everyone did tonight: a card each with their guesses as rings
// (the night is open to you, so the colors give nothing away) and their points.
function Family({ date }: { date: string }) {
    const { data } = useApi<PrudleNight>(`/prudle/${date}`, 5 * 60_000);
    const palette = usePalette();
    if (!data || data.locked || data.players.length === 0 || !palette) return null;
    return (
        <ul className="grid gap-2 sm:grid-cols-2" aria-label="Tonight, everyone">
            {data.players.map((p) => (
                <li key={p.user_id} className="flex flex-col gap-2 rounded-xl bg-panel px-4 py-3">
                    <div className="flex flex-wrap items-baseline justify-between gap-x-3 text-lg">
                        {p.mine ? (
                            <span className="font-bold">You</span>
                        ) : (
                            <PersonLink id={p.user_id} name={p.name} />
                        )}
                        <span className="text-muted">
                            {p.called_it ? (
                                <span className="font-bold text-close">★ Called it</span>
                            ) : (
                                STATUS_WORD[p.status]
                            )}
                            {" · "}
                            <span className="font-bold text-fg">{p.points}</span> pts
                        </span>
                    </div>
                    <GuessRings
                        turns={p.rows as Turn[]}
                        palette={palette}
                        won={p.status === "won"}
                        size={26}
                    />
                </li>
            ))}
        </ul>
    );
}

// PrudleSignIn invites someone signed out to play, under tonight's colors.
export function PrudleSignIn() {
    return (
        <div className="flex flex-col gap-3 rounded-xl bg-panel p-4 text-left">
            <p className="text-xl font-bold">Play Prudle</p>
            <p className="text-lg text-muted">
                Every December night, guess the crown&apos;s colors from the cause before you see them.
            </p>
            <Button component={Link} href="/login?next=/" size="lg" className="self-start">
                Sign in to play
            </Button>
        </div>
    );
}

// PracticeCard leads to practice on past nights, outside December. It shows
// the game instead of naming it: three colors marked the way the board marks
// them (correct, close, wrong), and a tilted "Play now!" sticker on its corner.
const SAMPLE: [ColorKey, Mark][] = [
    ["red", "hit"],
    ["pink", "close"],
    ["blue", "miss"],
];

export function PracticeCard() {
    const palette = usePalette();
    return (
        <Link
            href="/prudle"
            className="relative mt-3 flex items-center justify-between gap-4 rounded-xl bg-panel px-4 py-4 hover:bg-raised"
        >
            <span className="sticker absolute -top-4 right-3 rounded-lg bg-pop px-3 py-1 text-base font-extrabold text-on-pop shadow-lg ring-2 ring-surface">
                Play now!
            </span>
            <span className="flex min-w-0 flex-col gap-2">
                <span className="text-2xl font-bold">Prudle</span>
                <span className="text-lg text-muted">
                    Guess the tower&apos;s colors from the night&apos;s cause.
                </span>
                {palette && (
                    <span className="flex flex-wrap items-center gap-x-4 gap-y-1" aria-hidden>
                        {SAMPLE.map(([k, m]) => {
                            const c = palette.get(k);
                            if (!c) return null;
                            return (
                                <span key={k} className="inline-flex items-center gap-1.5 text-muted">
                                    <MarkedSwatch c={c} palette={palette} mark={m} className="h-7 w-7" />
                                    {WORD[m]}
                                </span>
                            );
                        })}
                    </span>
                )}
            </span>
            <span className="text-3xl text-muted" aria-hidden>
                ›
            </span>
        </Link>
    );
}
