"use client";

import { Suspense, useMemo, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Button, Skeleton } from "@mantine/core";
import type {
    PracticeNight,
    PracticeResults,
    PracticeRound,
    PracticeRounds,
    PracticeSummary,
} from "@/interfaces/api";
import type { Color, ColorKey } from "@/interfaces/schedule";
import { ApiError, useApi } from "@/lib/api";
import { dateSpan, fullDate } from "@/lib/format";
import { swatch, usePalette } from "@/lib/palette";
import {
    type Played,
    type Saved,
    key,
    nextRound,
    played,
    put,
    replay,
    scoreOf,
    usePractice,
} from "@/lib/practice";
import { MAX_PICKS, TRIES, type Turn, guessError, lost, ordinal } from "@/lib/prudle";
import { PrudleBoard, crown } from "@/components/Prudle";
import { LampRows } from "@/components/Lamp";
import { ResultHeading, ScoreReceipt } from "@/components/PrudleBits";
import { PersonLink } from "@/components/PersonLink";
import { ErrorNote, Shell } from "@/components/Shell";

// /prudle/play?r=N plays practice round N: its past nights in date order (five,
// or four while one rests until January), scored like December. The browser
// grades; signed in, each finished night goes to the server too, and a
// finished round shows how everyone did. Signed out, games stay in this browser.

type Done = { status: string; points: number; calledIt: boolean };

const status = (p: Played, n: PracticeNight) => {
    const g = replay(n.colors as ColorKey[], p.guesses);
    return g.won ? "won" : lost(g) ? "lost" : "passed";
};

export default function PlayPage() {
    return (
        <Shell wide>
            <h1 className="sr-only">Practice Prudle</h1>
            <Suspense fallback={<Skeleton height={620} radius="lg" />}>
                <Player />
            </Suspense>
        </Shell>
    );
}

function Player() {
    const round = Number(useSearchParams().get("r")) || 0;
    const palette = usePalette();
    const { me, saved, update, mine } = usePractice();
    const dealt = useApi<PracticeRound>(round > 0 ? `/prudle/practice/rounds/${round}` : null);
    // signed in, after this browser's games are sent, so your counts are current
    const cards = useApi<PracticeRounds>(me === null || mine.data ? "/prudle/practice/rounds" : null);

    if (round < 1 || (dealt.error instanceof ApiError && dealt.error.status === 404)) return <NoRound />;
    const error = dealt.error ?? mine.error;
    const ready =
        palette && saved && me !== undefined && (me === null || mine.data) && dealt.data?.round === round;
    if (error && !ready)
        return <ErrorNote error={error} retry={() => (dealt.error ? dealt : mine).reload()} />;
    if (!ready) return <Skeleton height={620} radius="lg" />;
    const n = (c: PracticeRounds["rounds"][number]) => played(c, saved, !!me);
    const next = nextRound(
        (cards.data?.rounds ?? []).filter((c) => c.round !== round),
        n,
    );
    return (
        <>
            <Round
                key={round}
                data={dealt.data!}
                palette={palette}
                saved={saved}
                update={update}
                server={mine.data?.rounds.find((r) => r.round === round)}
                signedIn={!!me}
                onSent={() => {
                    mine.reload();
                    cards.reload();
                }}
                next={next?.round}
            />
            {me === null && (
                <p className="mt-6 text-lg text-muted">
                    Rounds you play here stay in this browser.{" "}
                    <Link
                        href={`/login?next=${encodeURIComponent(`/prudle/play?r=${round}`)}`}
                        className="text-fg underline underline-offset-4"
                    >
                        Sign in to keep them
                    </Link>{" "}
                    and see how everyone did.
                </p>
            )}
        </>
    );
}

function NoRound() {
    return (
        <div className="flex flex-col items-start gap-4 rounded-xl bg-panel p-5">
            <p className="text-xl font-bold">That round isn&apos;t playing now.</p>
            <p className="text-lg text-muted">
                It may rest until January, when this December&apos;s causes are over.
            </p>
            <Button component={Link} href="/prudle#rounds" size="lg">
                Pick a round
            </Button>
        </div>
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
    next,
}: {
    data: PracticeRound;
    palette: Map<ColorKey, Color>;
    saved: Saved;
    update: (f: (s: Saved) => Saved) => void;
    server?: PracticeSummary["rounds"][number];
    signedIn: boolean;
    onSent: () => void;
    next?: number;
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

    const i = data.nights.findIndex((n) => n.slot === slot);
    const night = data.nights[i];
    if (!night) return <RoundDone data={data} done={done} server={server} signedIn={signedIn} next={next} />;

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
    const last = i === data.nights.length - 1;
    return (
        <Play
            key={`${data.round}:${night.slot}`}
            when={`${dateSpan(data.nights[0].date, data.nights.at(-1)!.date)} · Night ${i + 1} of ${data.nights.length} · ${fullDate(night.date)}`}
            night={night}
            palette={palette}
            resumed={resumed}
            next={last ? "See the round" : "Next night"}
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
    when,
    night,
    palette,
    resumed,
    next,
    onGuess,
    onEnd,
    onNext,
}: {
    when: string;
    night: PracticeNight;
    palette: Map<ColorKey, Color>;
    resumed: ColorKey[][];
    next: string;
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

    return (
        <PrudleBoard
            scene
            date={night.date}
            label="Practice"
            when={when}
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
                        next={next}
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
    const status = end === "shown" ? "passed" : end;
    return (
        <div className="flex flex-col gap-4" aria-live="polite">
            <ResultHeading label="Practice" status={status} calledIt={score.called_it} />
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
            <ScoreReceipt score={score} status={status} />
            {n > 0 && (
                <LampRows turns={game.turns} palette={palette} won={end === "won"} tries={TRIES} captions />
            )}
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
    signedIn,
    next,
}: {
    data: PracticeRound;
    done: Map<number, Done>;
    server?: PracticeSummary["rounds"][number];
    signedIn: boolean;
    next?: number;
}) {
    const router = useRouter();
    const total = [...done.values()].reduce((n, d) => n + d.points, 0);
    return (
        <section aria-label="Round done" className="mx-auto flex w-full max-w-2xl flex-col gap-5">
            <div className="flex flex-col gap-5 rounded-xl bg-panel p-5">
                <p className="text-2xl font-bold">
                    {dateSpan(data.nights[0].date, data.nights.at(-1)!.date)} done
                </p>
                <p className="text-3xl">
                    <span className="font-bold">{total}</span>
                    <span className="text-muted"> of {data.possible}</span>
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
                {next ? (
                    <div className="relative mt-3">
                        <span className="sticker pointer-events-none absolute -top-4 right-3 z-10 rounded-lg bg-pop px-3 py-1 text-base font-extrabold text-on-pop shadow-lg ring-2 ring-surface">
                            Play now!
                        </span>
                        <Button
                            size="xl"
                            fullWidth
                            autoFocus
                            onClick={() => {
                                router.push(`/prudle/play?r=${next}`);
                                scrollTo({ top: 0 });
                            }}
                        >
                            Next round
                        </Button>
                    </div>
                ) : (
                    <p className="text-lg text-muted">You&apos;ve played every round there is for now.</p>
                )}
                <Link
                    href="/prudle#rounds"
                    className="inline-flex min-h-11 items-center self-start text-lg text-muted underline-offset-4 hover:text-fg hover:underline"
                >
                    All rounds
                </Link>
            </div>
            {signedIn && <Everyone round={data.round} nights={data.nights} />}
        </section>
    );
}

// Everyone is how the people you can see did on the round, guesses and all
// (the round's answers are past nights', so nothing is given away).
function Everyone({ round, nights }: { round: number; nights: PracticeNight[] }) {
    const { data } = useApi<PracticeResults>(`/prudle/practice/rounds/${round}/results`);
    const palette = usePalette();
    if (!data || !palette) return <Skeleton height={120} radius="lg" />;
    if (data.locked || data.players.length === 0) return null;
    return (
        <section aria-label="Everyone" className="flex flex-col gap-3">
            <h2 className="text-2xl font-bold">Everyone</h2>
            <ol className="flex flex-col gap-2">
                {data.players.map((p) => (
                    <li key={p.user_id} className="flex flex-col gap-3 rounded-xl bg-panel px-4 py-3">
                        <div className="flex items-baseline gap-3 text-lg">
                            <span className="w-10 shrink-0 text-muted">{ordinal(p.rank)}</span>
                            <span className="min-w-0 flex-1 truncate">
                                {p.mine ? (
                                    <span className="font-bold">You</span>
                                ) : (
                                    <PersonLink id={p.user_id} name={p.name} />
                                )}
                            </span>
                            <span>
                                <span className="font-bold">{p.points}</span>
                                <span className="text-muted"> of {p.possible}</span>
                            </span>
                        </div>
                        <ul className="flex flex-wrap gap-x-5 gap-y-3">
                            {nights.map((n, i) => {
                                const r = p.nights.find((x) => x.slot === n.slot);
                                return (
                                    <li key={n.slot} className="flex flex-col gap-1">
                                        <span className="text-sm text-muted">
                                            Night {i + 1} · {r?.called_it && "★ "}
                                            {r?.points ?? "–"}
                                        </span>
                                        {r && (
                                            <LampRows
                                                turns={r.rows as Turn[]}
                                                palette={palette}
                                                won={r.status === "won"}
                                                size={16}
                                            />
                                        )}
                                    </li>
                                );
                            })}
                        </ul>
                    </li>
                ))}
            </ol>
        </section>
    );
}
