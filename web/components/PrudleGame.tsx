"use client";

import { useState } from "react";
import Link from "next/link";
import { Alert, Button, Skeleton } from "@mantine/core";
import type {
    PracticeRoundCard,
    PracticeRounds,
    PrudleGuess,
    PrudleNight,
    PrudleState,
} from "@/interfaces/api";
import type { Color, ColorKey } from "@/interfaces/schedule";
import { api, json, useApi } from "@/lib/api";
import { usePrudle } from "@/lib/blackout";
import { usePalette } from "@/lib/palette";
import { nextRound, played, usePractice } from "@/lib/practice";
import { type Mark, type Turn, guessError, shareText } from "@/lib/prudle";
import { PersonLink } from "./PersonLink";
import { LampRows } from "./Lamp";
import { ResultHeading, STATUS_WORD, ScoreReceipt } from "./PrudleBits";
import { Rank, Standings } from "./Standings";
import { PrudleBoard as Board, crown } from "./Prudle";

// Prudle on the home page. PrudleBoard is tonight's game, in
// the place of tonight's colors until it's over; the server grades each guess
// and never sends the answer before then. PrudleResult and PrudleSignIn come
// after. PrudleCard is Prudle's card on the home page, all year.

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
                <LampRows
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

// PrudleCard is Prudle on the home page, all year: a status line, in
// December how everyone did tonight once you've played and the top of the
// board, then Learn more (/prudle) and Play past nights, the next practice
// round, wearing the Play now! sticker unless tonight's board is still to play.
export function PrudleCard() {
    const { summary } = usePrudle();
    const { me, saved, mine } = usePractice();
    const cards = useApi<PracticeRounds>(me === null || mine.data ? "/prudle/practice/rounds" : null);
    if (summary?.off || me === undefined) return null;
    const n = (c: PracticeRoundCard) => played(c, saved, !!me);
    const list = cards.data?.rounds ?? [];
    const left = list.filter((c) => n(c) < c.nights.length).length;
    const next = me ? mine.data?.next : nextRound(list, n)?.round;
    const total = mine.data?.total ?? 0;
    const season = !!summary?.season;
    const tonightFirst = season && !!summary?.playable && !summary?.done;
    // the board changes once tonight's game ends: load it again then
    const done = summary?.done ? "done" : "playing";
    const status = season
        ? undefined
        : !cards.data
          ? ""
          : total > 0
            ? `${total} practice points · ${left} rounds left`
            : `${left} rounds to play`;
    return (
        <section
            id={summary?.done || !summary?.playable ? "prudle" : "prudle-card"}
            aria-label="Prudle"
            className="flex scroll-mt-4 flex-col gap-3"
        >
            <div className="flex flex-wrap items-baseline gap-x-4">
                <h2 className="text-2xl font-bold">Prudle</h2>
                <span className="text-lg text-muted">
                    {season && summary ? (
                        <>
                            <Rank key={done} />
                            {summary.won} won
                            {summary.streak > 0 && ` · ${summary.streak} in a row`}
                        </>
                    ) : (
                        status
                    )}
                </span>
            </div>
            {!me && !season && (
                <p className="text-lg text-muted">
                    Guess the tower&apos;s colors from the night&apos;s cause.
                </p>
            )}
            {season && summary?.done && <Everyone date={summary.tonight} />}
            {season && me && <Standings key={done} />}
            <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
                {next ? (
                    <span className="relative w-full sm:w-auto">
                        {!tonightFirst && (
                            <span className="sticker pointer-events-none absolute -top-4 right-3 z-10 rounded-lg bg-pop px-3 py-1 text-base font-extrabold text-on-pop shadow-lg ring-2 ring-surface">
                                Play now!
                            </span>
                        )}
                        <Button
                            component={Link}
                            href={`/prudle/play?r=${next}`}
                            variant="default"
                            size="lg"
                            className="w-full sm:w-auto"
                        >
                            Play past nights
                        </Button>
                    </span>
                ) : null}
                <Link
                    href="/prudle"
                    className="inline-flex min-h-11 items-center text-lg text-muted underline underline-offset-4 hover:text-fg"
                >
                    Learn more
                </Link>
            </div>
        </section>
    );
}

// Everyone is how everyone you can see did tonight: a card each with their
// guesses as lamps (the night is open to you, so the colors give nothing away)
// and their points.
function Everyone({ date }: { date: string }) {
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
                    <LampRows turns={p.rows as Turn[]} palette={palette} won={p.status === "won"} size={16} />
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
