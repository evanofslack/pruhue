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
import { MAX_PICKS, type Mark, TRIES, type Turn, guessError, lost, shareText } from "@/lib/prudle";
import { PersonLink } from "./PersonLink";
import { LampRows } from "./Lamp";
import { ResultHeading, STATUS_WORD, ScoreReceipt } from "./PrudleBits";
import { Rank, Standings } from "./Standings";
import { PrudleBoard as Board, crown } from "./Prudle";

// Prudle on the home page. PrudleBoard is tonight's game, in
// the place of tonight's colors until it's over; the server grades each guess
// and never sends the answer before then. PrudleResult comes after. Signed out,
// GuestBoard and GuestResult are the same, played in the browser. PrudleCard is
// Prudle's card on the home page, all year.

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
    const { summary, guest } = usePrudle();
    const { me, saved, mine } = usePractice();
    const cards = useApi<PracticeRounds>(me === null || mine.data ? "/prudle/practice/rounds" : null);
    if (summary?.off || me === undefined) return null;
    const n = (c: PracticeRoundCard) => played(c, saved, !!me);
    const list = cards.data?.rounds ?? [];
    const next = me ? mine.data?.next : nextRound(list, n)?.round;
    const total = mine.data?.total ?? 0;
    const season = !!summary?.season;
    // signed out, tonight's game is played above, in the browser
    const guestFirst = me === null && guest.playable && !guest.over && !guest.off;
    const tonightFirst = guestFirst || (season && !!summary?.playable && !summary?.done);
    // the board changes once tonight's game ends: load it again then
    const done = summary?.done ? "done" : "playing";
    const status = season || total === 0 ? undefined : `${total} practice points`;
    return (
        <section
            id={tonightFirst ? "prudle-card" : "prudle"}
            aria-label="Prudle"
            className="relative flex scroll-mt-4 flex-col gap-3 rounded-xl bg-panel p-4"
        >
            {next && !tonightFirst && (
                <span className="sticker pointer-events-none absolute -top-4 right-3 z-10 rounded-lg bg-pop px-3 py-1 text-base font-extrabold text-on-pop shadow-lg ring-2 ring-surface">
                    Play now!
                </span>
            )}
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
            {!season && total === 0 && (
                <p className="text-lg text-muted">
                    Guess the tower&apos;s colors each night of its 31 Nights of Light. Practice on past
                    nights now.
                </p>
            )}
            {season && me && <Standings key={done} raised heading="December leaderboard" />}
            {season && summary?.done && <Everyone date={summary.tonight} />}
            <div className="flex flex-wrap items-center gap-x-6 gap-y-3">
                {next ? (
                    <Button
                        component={Link}
                        href={`/prudle/play?r=${next}`}
                        variant="default"
                        size="lg"
                        className="w-full sm:w-auto"
                    >
                        Play past nights
                    </Button>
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

// EVERYONE is how many of tonight's players show before "N more".
const EVERYONE = 6;

// Everyone is how everyone you can see did tonight: a card each with their
// guesses as lamps (the night is open to you, so the colors give nothing away)
// and their points.
function Everyone({ date }: { date: string }) {
    const { data } = useApi<PrudleNight>(`/prudle/${date}`, 5 * 60_000);
    const palette = usePalette();
    const [all, setAll] = useState(false);
    if (!data || data.locked || data.players.length === 0 || !palette) return null;
    const shown = all ? data.players : data.players.slice(0, EVERYONE);
    const more = data.players.length - shown.length;
    return (
        <div className="flex flex-col gap-2 border-t border-line pt-3">
            <h3 className="text-lg font-bold">Tonight</h3>
            <ul className="grid grid-cols-2 gap-2 lg:grid-cols-3" aria-label="Tonight, everyone">
                {shown.map((p) => (
                    <li
                        key={p.user_id}
                        className="flex min-w-0 flex-col gap-1 rounded-xl bg-raised px-3 py-2"
                    >
                        <span className="min-w-0 truncate">
                            {p.mine ? (
                                <span className="font-bold">You</span>
                            ) : (
                                <PersonLink id={p.user_id} name={p.name} />
                            )}
                        </span>
                        <span className="text-sm text-muted">
                            {p.called_it ? (
                                <span className="font-bold text-close">★ Called it</span>
                            ) : (
                                STATUS_WORD[p.status]
                            )}
                            {" · "}
                            <span className="font-bold text-fg">{p.points}</span> pts
                        </span>
                        <LampRows
                            turns={p.rows as Turn[]}
                            palette={palette}
                            won={p.status === "won"}
                            size={14}
                        />
                    </li>
                ))}
            </ul>
            {more > 0 && (
                <button
                    type="button"
                    onClick={() => setAll(true)}
                    className="min-h-11 self-start text-muted underline-offset-4 hover:text-fg hover:underline"
                >
                    {more === 1 ? "1 more" : `${more} more`}
                </button>
            )}
        </div>
    );
}

// GuestBoard is tonight's game signed out, in the place of tonight's colors:
// the browser grades it (usePrudle().guest) and keeps it till a sign-in sends
// it over. "Just show me" offers tonight only or every night of December.
export function GuestBoard() {
    const { guest } = usePrudle();
    const palette = usePalette();
    const [picks, setPicks] = useState<ColorKey[]>([]);
    const [peek, setPeek] = useState(false);
    const { game, night } = guest;
    if (!game || !night || !palette) return <Skeleton height={640} radius="lg" />;
    const error = guessError(game, picks, MAX_PICKS);
    const submit = () => {
        if (error || guest.over) return;
        guest.play(picks);
        setPicks([]);
    };
    const toggle = (k: ColorKey) => {
        if (guest.over || game.on.includes(k) || game.out.has(k)) return;
        setPicks((p) => (p.includes(k) ? p.filter((x) => x !== k) : [...p, k]));
    };
    return (
        <section id="prudle" aria-label="Tonight's Prudle" className="scroll-mt-4">
            <Board
                scene
                date={night.date}
                label="Tonight's Prudle"
                cause={night.lighting.cause}
                bands={crown(game.on, game.turns, undefined, palette, MAX_PICKS)}
                palette={palette}
                turns={game.turns}
                on={game.on}
                out={game.out}
                tries={TRIES}
                maxPicks={MAX_PICKS}
                over={guest.over}
                picks={picks}
                error={error}
                onToggle={toggle}
                onSubmit={submit}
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
            {peek && (
                <div className="mt-3 flex flex-wrap items-center justify-end gap-3 text-lg">
                    Show the colors?
                    <Button variant="default" onClick={guest.show}>
                        Just tonight
                    </Button>
                    <Button variant="default" onClick={() => guest.setOff(true)}>
                        Every night
                    </Button>
                    <button type="button" className="px-2 py-3 text-muted" onClick={() => setPeek(false)}>
                        Keep playing
                    </button>
                </div>
            )}
        </section>
    );
}

// GuestResult is how tonight's game went signed out, under tonight's colors,
// with the one way in: signing up keeps the game (points come from the server)
// and opens the board and logging nights. /join links to sign in.
export function GuestResult() {
    const { guest } = usePrudle();
    const palette = usePalette();
    const [shared, setShared] = useState(false);
    const { game, night } = guest;
    if (!game || !night || !guest.over) return null;
    const turns = game.turns;
    const status = game.won ? "won" : lost(game) ? "lost" : "passed";
    const share = async () => {
        const text = shareText(night.date, turns, status);
        try {
            if (navigator.share) await navigator.share({ text });
            else await navigator.clipboard.writeText(text);
            setShared(true);
        } catch {}
    };
    return (
        <div className="flex flex-col gap-4 rounded-xl bg-panel p-4 text-left" aria-label="Your Prudle">
            <ResultHeading
                label="Tonight's Prudle"
                status={status}
                calledIt={game.won && turns.length === 1}
            />
            {turns.length > 0 && palette && (
                <LampRows turns={turns} palette={palette} won={game.won} tries={TRIES} captions />
            )}
            {turns.length > 0 && (
                <Button variant="default" size="md" className="self-start" onClick={share}>
                    {shared ? "Copied" : "Share"}
                </Button>
            )}
            <SignUp />
        </div>
    );
}

// SignUp is the one way in for someone signed out in December: it keeps
// tonight's game, opens the leaderboard and logging the nights you see.
export function SignUp() {
    return (
        <div className="flex flex-col gap-3 border-t border-line pt-4">
            <p className="text-xl font-bold">Keep your score</p>
            <p className="text-lg text-muted">
                Sign up to save tonight&apos;s game, see your points, play every night of December on the
                leaderboard, and log the nights you see.
            </p>
            <Button component={Link} href="/join?next=/" size="lg" className="w-full sm:w-auto sm:self-start">
                Sign up
            </Button>
        </div>
    );
}
