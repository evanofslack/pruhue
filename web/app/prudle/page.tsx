"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import Link from "next/link";
import { Button, Skeleton } from "@mantine/core";
import type {
    PracticeGameBody,
    PracticeNight,
    PracticeResults,
    PracticeRound,
    PracticeSummary,
} from "@/interfaces/api";
import type { Color, ColorKey } from "@/interfaces/schedule";
import { api, json, useApi } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { fullDate } from "@/lib/format";
import { usePalette } from "@/lib/palette";
import { type Played, type Saved, key, load, replay, save, scoreOf } from "@/lib/practice";
import { MAX_PICKS, TRIES, guessError, lost, ordinal, scoreText } from "@/lib/prudle";
import { History, PrudleBoard, crown, swatch } from "@/components/Prudle";
import { PersonLink } from "@/components/PersonLink";
import { ErrorNote, Shell } from "@/components/Shell";

// /prudle is practice: rounds of five past nights (one color, one, two, two,
// three), the same for everyone, scored like December. The browser grades;
// signed in, each finished night goes to the server too, and "Your rounds"
// shows how everyone did. Signed out, rounds stay in this browser.

type Done = { status: string; points: number; calledIt: boolean };

const put = (round: number, slot: number, body: PracticeGameBody) =>
    api<PracticeSummary>(`/me/prudle/practice/${round}/${slot}`, { method: "PUT", body: json(body) });

const status = (p: Played, n: PracticeNight) => {
    const g = replay(n.colors as ColorKey[], p.guesses);
    return g.won ? "won" : lost(g) ? "lost" : "passed";
};

export default function PracticePage() {
    const { me } = useAuth();
    const palette = usePalette();
    const [saved, setSaved] = useState<Saved>();
    useEffect(() => setSaved(load()), []);
    const update = (f: (s: Saved) => Saved) =>
        setSaved((s) => {
            if (!s) return s;
            const next = f(s);
            save(next);
            return next;
        });

    // signed in: send what this browser played first, then ask the server
    const [synced, setSynced] = useState(false);
    const syncing = useRef(false);
    useEffect(() => {
        if (!me || !saved || syncing.current) return;
        syncing.current = true;
        (async () => {
            const sent: string[] = [];
            for (const [k, p] of Object.entries(saved.games)) {
                if (p.synced) continue;
                const [round, slot] = k.split(":").map(Number);
                // a game the server won't take (a swapped night) stays here only
                await put(round, slot, { date: p.date, guesses: p.guesses, shown: p.shown }).catch(() => {});
                sent.push(k);
            }
            if (sent.length)
                update((s) => ({
                    ...s,
                    games: Object.fromEntries(
                        Object.entries(s.games).map(([k, p]) => [
                            k,
                            sent.includes(k) ? { ...p, synced: true } : p,
                        ]),
                    ),
                }));
            setSynced(true);
        })();
    }, [me, saved]);
    const mine = useApi<PracticeSummary>(me && synced ? "/me/prudle/practice" : null);

    // the round on the board: where you are when the page opens; it moves on
    // only with Next round
    const [round, setRound] = useState<number>();
    useEffect(() => {
        if (round !== undefined || me === undefined || !saved) return;
        if (me === null) setRound(saved.round);
        else if (mine.data) setRound(mine.data.next);
    }, [round, me, saved, mine.data]);
    const dealt = useApi<PracticeRound>(round ? `/prudle/practice/rounds/${round}` : null);

    const error = dealt.error ?? mine.error;
    const ready = palette && saved && round && dealt.data?.round === round;
    return (
        <Shell wide>
            <h1 className="sr-only">Practice Prudle</h1>
            {error && !ready && (
                <ErrorNote error={error} retry={() => (dealt.error ? dealt : mine).reload()} />
            )}
            {!error && !ready && <Skeleton height={620} radius="lg" />}
            {ready && (
                <Round
                    key={round}
                    data={dealt.data!}
                    palette={palette}
                    saved={saved}
                    update={update}
                    server={mine.data?.rounds.find((r) => r.round === round)}
                    signedIn={!!me}
                    onSent={mine.reload}
                    onNext={() => {
                        update((s) => ({ ...s, round: round + 1 }));
                        setRound(round + 1);
                        scrollTo({ top: 0 });
                    }}
                />
            )}
            {me === null && ready && (
                <p className="mt-6 text-lg text-muted">
                    Rounds you play here stay in this browser.{" "}
                    <Link href="/login?next=/prudle" className="text-fg underline underline-offset-4">
                        Sign in to keep them
                    </Link>{" "}
                    and see how the family did.
                </p>
            )}
            {me && mine.data && <YourRounds summary={mine.data} />}
        </Shell>
    );
}

function Round({
    data,
    palette,
    saved,
    update,
    server,
    signedIn,
    onSent,
    onNext,
}: {
    data: PracticeRound;
    palette: Map<ColorKey, Color>;
    saved: Saved;
    update: (f: (s: Saved) => Saved) => void;
    server?: PracticeSummary["rounds"][number];
    signedIn: boolean;
    onSent: () => void;
    onNext: () => void;
}) {
    // each night's result: the server's, else this browser's
    const done = useMemo(() => {
        const out = new Map<number, Done>();
        for (const n of data.nights) {
            const s = server?.nights.find((x) => x.slot === n.slot);
            const p = saved.games[key(data.round, n.slot)];
            if (s) {
                out.set(n.slot, { status: s.status, points: s.points, calledIt: s.called_it });
            } else if (p && p.date === n.date) {
                const sc = scoreOf(n, p);
                out.set(n.slot, { status: status(p, n), points: sc.points, calledIt: sc.called_it });
            }
        }
        return out;
    }, [data, server, saved.games]);
    const open = () => data.nights.find((n) => !done.has(n.slot))?.slot;
    const [slot, setSlot] = useState(open);

    const night = slot === undefined ? undefined : data.nights[slot];
    if (!night) return <RoundDone data={data} done={done} server={server} onNext={onNext} />;

    const finish = (p: Played) => {
        update((s) => ({
            ...s,
            playing: undefined,
            games: { ...s.games, [key(data.round, night.slot)]: p },
        }));
        if (!signedIn) return;
        put(data.round, night.slot, { date: p.date, guesses: p.guesses, shown: p.shown })
            .then(() => {
                update((s) => {
                    const k = key(data.round, night.slot);
                    return s.games[k]
                        ? { ...s, games: { ...s.games, [k]: { ...s.games[k], synced: true } } }
                        : s;
                });
                onSent();
            })
            .catch(() => {});
    };
    const playing = saved.playing;
    const resumed =
        playing && playing.round === data.round && playing.slot === night.slot && playing.date === night.date
            ? playing.guesses
            : [];
    return (
        <Play
            key={`${data.round}:${night.slot}`}
            round={data.round}
            night={night}
            palette={palette}
            resumed={resumed}
            onGuess={(guesses) =>
                update((s) => ({
                    ...s,
                    playing: { round: data.round, slot: night.slot, date: night.date, guesses, shown: false },
                }))
            }
            onEnd={finish}
            onNext={() => {
                setSlot(data.nights.find((n) => n.slot > night.slot && !done.has(n.slot))?.slot ?? open());
                scrollTo({ top: 0 });
            }}
        />
    );
}

type End = "won" | "lost" | "shown";

function Play({
    round,
    night,
    palette,
    resumed,
    onGuess,
    onEnd,
    onNext,
}: {
    round: number;
    night: PracticeNight;
    palette: Map<ColorKey, Color>;
    resumed: ColorKey[][];
    onGuess: (guesses: ColorKey[][]) => void;
    onEnd: (p: Played) => void;
    onNext: () => void;
}) {
    const answer = night.colors as ColorKey[];
    const [guesses, setGuesses] = useState<ColorKey[][]>(resumed);
    const [picks, setPicks] = useState<ColorKey[]>([]);
    const [shown, setShown] = useState(false);
    const game = useMemo(() => replay(answer, guesses), [answer, guesses]);
    const end: End | undefined = game.won ? "won" : lost(game) ? "lost" : shown ? "shown" : undefined;
    const error = guessError(game, picks, MAX_PICKS);

    const submit = () => {
        if (error || end) return;
        const next = [...guesses, picks];
        const g = replay(answer, next);
        setGuesses(next);
        setPicks([]);
        if (g.won || lost(g)) onEnd({ date: night.date, guesses: next, shown: false });
        else onGuess(next);
    };
    const show = () => {
        setShown(true);
        onEnd({ date: night.date, guesses, shown: true });
    };
    const toggle = (k: ColorKey) => {
        if (end || game.on.includes(k) || game.out.has(k)) return;
        setPicks((p) => (p.includes(k) ? p.filter((x) => x !== k) : [...p, k]));
    };
    const last = night.slot === 4;

    return (
        <PrudleBoard
            scene
            date={night.date}
            label="Practice"
            when={`Round ${round} · Night ${night.slot + 1} of 5 · ${fullDate(night.date)}`}
            cause={night.cause}
            bands={crown(game.on, game.turns, end ? game.answer : undefined, palette, MAX_PICKS)}
            palette={palette}
            turns={game.turns}
            on={game.on}
            out={game.out}
            tries={TRIES}
            maxPicks={MAX_PICKS}
            over={!!end}
            picks={picks}
            error={error}
            onToggle={toggle}
            onSubmit={submit}
            aside={
                end ? null : (
                    <button type="button" onClick={show} className="px-2 py-3 text-muted hover:text-fg">
                        Show me
                    </button>
                )
            }
            result={
                end && (
                    <Result
                        night={night}
                        played={{ date: night.date, guesses, shown }}
                        game={game}
                        end={end}
                        palette={palette}
                        next={last ? "See the round" : "Next night"}
                        onNext={onNext}
                    />
                )
            }
        />
    );
}

function Result({
    night,
    played,
    game,
    end,
    palette,
    next,
    onNext,
}: {
    night: PracticeNight;
    played: Played;
    game: ReturnType<typeof replay>;
    end: End;
    palette: Map<ColorKey, Color>;
    next: string;
    onNext: () => void;
}) {
    const n = game.turns.length;
    const score = scoreOf(night, played);
    return (
        <div className="flex flex-col gap-4" aria-live="polite">
            <p className="text-2xl font-bold">
                {end === "won"
                    ? `Got it in ${n} ${n === 1 ? "guess" : "guesses"}`
                    : end === "lost"
                      ? "Out of guesses"
                      : "The colors"}
            </p>
            <ul className="flex flex-wrap gap-2">
                {game.answer.map((k) => {
                    const c = palette.get(k);
                    return (
                        <li
                            key={k}
                            className="flex items-center gap-2 rounded-full bg-panel py-1 pr-4 pl-1 text-xl"
                        >
                            {c && (
                                <span
                                    className="h-8 w-8 rounded-full border border-line"
                                    style={{ background: swatch(c, palette) }}
                                />
                            )}
                            {c?.label ?? k}
                        </li>
                    );
                })}
            </ul>
            <p className="flex flex-wrap items-center gap-x-3 gap-y-2 text-lg" aria-label="Points">
                {score.called_it && (
                    <span className="rounded-full bg-raised px-3 py-1 font-bold text-close">★ Called it</span>
                )}
                <span>{scoreText(score)}</span>
            </p>
            {n > 0 && <History turns={game.turns} />}
            <Button size="xl" onClick={onNext} autoFocus>
                {next}
            </Button>
        </div>
    );
}

function RoundDone({
    data,
    done,
    server,
    onNext,
}: {
    data: PracticeRound;
    done: Map<number, Done>;
    server?: PracticeSummary["rounds"][number];
    onNext: () => void;
}) {
    const total = [...done.values()].reduce((n, d) => n + d.points, 0);
    const most = data.nights.reduce((n, x) => n + x.worth, 0);
    return (
        <section
            aria-label="Round done"
            className="mx-auto flex w-full max-w-2xl flex-col gap-5 rounded-xl bg-panel p-5"
        >
            <p className="text-2xl font-bold">Round {data.round} done</p>
            <p className="text-3xl">
                <span className="font-bold">{total}</span>
                <span className="text-muted"> of {most}</span>
                {server?.rank ? (
                    <span className="text-xl text-muted">
                        {" · "}
                        {ordinal(server.rank)} of {server.players}
                    </span>
                ) : null}
            </p>
            <ol className="flex flex-col gap-1 text-lg">
                {data.nights.map((n) => {
                    const d = done.get(n.slot);
                    return (
                        <li key={n.slot} className="flex items-baseline gap-3">
                            <span className="min-w-0 flex-1 truncate">
                                {n.cause}
                                <span className="text-muted"> · {fullDate(n.date)}</span>
                            </span>
                            <span className="font-bold">
                                {d?.calledIt && "★ "}
                                {d?.points ?? "–"}
                            </span>
                        </li>
                    );
                })}
            </ol>
            <Button size="xl" onClick={onNext} autoFocus>
                Next round
            </Button>
        </section>
    );
}

// YourRounds lists your finished rounds; one opens to everyone's nights.
function YourRounds({ summary }: { summary: PracticeSummary }) {
    const [open, setOpen] = useState<number>();
    const finished = summary.rounds.filter((r) => r.nights.length === 5);
    if (!finished.length) return null;
    return (
        <section aria-label="Your rounds" className="mt-10 flex flex-col gap-3">
            <h2 className="text-2xl font-bold">Your rounds</h2>
            <ol className="flex flex-col divide-y divide-line rounded-xl bg-panel">
                {finished.map((r) => (
                    <li key={r.round}>
                        <button
                            type="button"
                            className="flex min-h-14 w-full items-center gap-3 px-4 py-2 text-left text-lg"
                            aria-expanded={open === r.round}
                            onClick={() => setOpen(open === r.round ? undefined : r.round)}
                        >
                            <span className="flex-1">
                                Round {r.round} · <span className="font-bold">{r.points}</span>
                                <span className="text-muted"> of {r.possible}</span>
                            </span>
                            {r.rank ? (
                                <span className="text-muted">
                                    {ordinal(r.rank)} of {r.players}
                                </span>
                            ) : null}
                        </button>
                        {open === r.round && <Everyone round={r.round} />}
                    </li>
                ))}
            </ol>
        </section>
    );
}

function Everyone({ round }: { round: number }) {
    const { data } = useApi<PracticeResults>(`/prudle/practice/rounds/${round}/results`);
    if (!data) return <Skeleton height={80} className="mx-4 mb-4" />;
    return (
        <table className="mx-4 mb-4 text-lg">
            <tbody>
                {data.players.map((p) => (
                    <tr key={p.user_id}>
                        <td className="pr-3 text-muted">{ordinal(p.rank)}</td>
                        <td className="pr-4">
                            {p.mine ? (
                                <span className="font-bold">You</span>
                            ) : (
                                <PersonLink id={p.user_id} name={p.name} />
                            )}
                        </td>
                        <td className="pr-4 font-bold">{p.points}</td>
                        <td className="font-mono text-base text-muted">
                            {p.nights.map((n) => `${n.called_it ? "★" : ""}${n.points}`).join(" · ")}
                        </td>
                    </tr>
                ))}
            </tbody>
        </table>
    );
}
