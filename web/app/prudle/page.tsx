"use client";

import { useState } from "react";
import Link from "next/link";
import { Button, SegmentedControl, Skeleton } from "@mantine/core";
import type { PracticeRoundCard, PracticeRounds, PrudleSettings } from "@/interfaces/api";
import type { ColorKey } from "@/interfaces/schedule";
import { api, json, useApi } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { inSeason, usePrudle } from "@/lib/blackout";
import { dateSpan } from "@/lib/format";
import { bandsOf, usePalette } from "@/lib/palette";
import { type Sort, played, replay, sortRounds, usePractice } from "@/lib/practice";
import { type Mark, type Tier } from "@/lib/prudle";
import { ColorLamp, LampRow } from "@/components/Lamp";
import { Pips } from "@/components/PrudleBits";
import { GuestResult, PrudleResult, SignUp } from "@/components/PrudleGame";
import { Standings } from "@/components/Standings";
import { Tile } from "@/components/NightsLog";
import { Tower } from "@/components/Tower";
import { Shell } from "@/components/Shell";

// /prudle is Prudle's page: how to play, December's game and standings in
// season, the rounds of past nights to practice on (any one, played at
// /prudle/play?r=N), and your record.

export default function PrudlePage() {
    const { summary, tonight } = usePrudle();
    const { me, saved, mine } = usePractice();
    // signed in, after this browser's games are sent, so your counts are current
    const cards = useApi<PracticeRounds>(me === null || mine.data ? "/prudle/practice/rounds" : null);
    const n = (c: PracticeRoundCard) => played(c, saved, !!me);
    // in December, tonight's unplayed board is the one thing to do
    const tonightFirst = !!summary?.season && summary.playable && !summary.done;
    return (
        <Shell wide>
            <div className="flex flex-col gap-12 lg:grid lg:grid-cols-2 lg:items-start lg:gap-x-10">
                <div className="flex min-w-0 flex-col gap-12">
                    <header className="flex flex-col gap-2">
                        <h1 className="text-4xl font-bold">Prudle</h1>
                        <p className="text-xl">A game for the tower&apos;s 31 Nights of Light.</p>
                        <p className="text-lg text-muted">
                            Each December night, guess the colors from the cause and climb the leaderboard.
                            Practice on past nights all year.
                        </p>
                    </header>
                    {tonight && !inSeason(tonight) && <ShowColors />}
                    <HowToPlay />
                    {tonight && inSeason(tonight) && <December />}
                    {me && mine.data && (
                        <YourPrudle
                            finished={mine.data.rounds.filter((r) => r.done).length}
                            total={mine.data.total}
                        />
                    )}
                </div>
                <section
                    id="rounds"
                    aria-label="Past nights"
                    className="flex min-w-0 scroll-mt-4 flex-col gap-4"
                >
                    <h2 className="text-2xl font-bold">Past nights</h2>
                    <p className="text-lg text-muted">Five past nights a round. Play any one.</p>
                    {!cards.data || !saved || me === undefined ? (
                        <Skeleton height={400} radius="lg" />
                    ) : (
                        <Rounds
                            cards={cards.data.rounds}
                            played={n}
                            sticker={!tonightFirst}
                            signedIn={!!me}
                        />
                    )}
                </section>
            </div>
        </Shell>
    );
}

// HowToPlay says what you're doing, the rules, what the lamps mean, then
// shows a short game: a cause, two guesses with a note each, and the crown
// they lit. Always open.
const EXAMPLE = {
    cause: "Opening Day at Fenway",
    date: "2026-03-26",
    answer: ["red", "white"] as ColorKey[],
};
const EXAMPLE_GUESSES: ColorKey[][] = [
    ["pink", "blue"],
    ["red", "white"],
];
const EXAMPLE_NOTES = ["Pink is close, blue is out.", "Red and white, solved!"];

const MEANS: { mark: Mark; words: string }[] = [
    { mark: "hit", words: "Correct, in the colors" },
    { mark: "close", words: "Close, same family (like pink instead of red)" },
    { mark: "miss", words: "Wrong" },
];

function HowToPlay() {
    const palette = usePalette();
    const game = replay(EXAMPLE.answer, EXAMPLE_GUESSES);
    return (
        <section
            aria-label="How to play"
            className="flex flex-col gap-6 rounded-xl bg-panel p-4 pb-5 text-lg"
        >
            <h2 className="text-xl font-bold">How to play</h2>
            <ul className="flex list-disc flex-col gap-1 pl-6">
                <li>A night has 1 to 3 colors.</li>
                <li>Guess the exact set to win.</li>
                <li>6 guesses, each says if there are more or fewer colors.</li>
            </ul>
            <div className="flex flex-col gap-2">
                <h3 className="font-bold">What the lamps mean</h3>
                {palette && (
                    <ul className="flex flex-col gap-2">
                        {MEANS.map(({ mark, words }) => (
                            <li key={mark} className="flex items-center gap-3">
                                <ColorLamp pick={{ key: "red", mark }} palette={palette} size={24} />
                                {words}
                            </li>
                        ))}
                    </ul>
                )}
            </div>
            <div className="flex flex-col gap-3">
                <h3 className="font-bold">An example</h3>
                <div className="flex items-start gap-5">
                    <Tower
                        bands={bandsOf(EXAMPLE.answer, palette)}
                        night={EXAMPLE.date}
                        className="block h-44 w-[111px] shrink-0 rounded-lg"
                        title="The tower lit for the example"
                    />
                    <div className="flex min-w-0 flex-col gap-3">
                        <p>
                            <span className="text-muted">The cause:</span>{" "}
                            <span className="font-bold">{EXAMPLE.cause}</span>
                        </p>
                        {palette && (
                            <ol className="flex flex-col gap-3">
                                {game.turns.map((t, i) => (
                                    <li key={i} className="flex flex-col items-start gap-1">
                                        <span className="text-base text-muted">Guess {i + 1}</span>
                                        <LampRow
                                            turn={t}
                                            palette={palette}
                                            win={i === game.turns.length - 1}
                                            label={`Guess ${i + 1}`}
                                        />
                                        <span className="text-base">{EXAMPLE_NOTES[i]}</span>
                                    </li>
                                ))}
                            </ol>
                        )}
                    </div>
                </div>
            </div>
        </section>
    );
}

// December is tonight's game in season: a way to it, or how it went and the
// top of the board. Signed out, tonight's game is played in the browser on /,
// then the sign-up prompt; out of season, just the prompt.
function December() {
    const { summary, tonight, guest } = usePrudle();
    const { me } = useAuth();
    if (me === null) {
        if (!guest.playable) return <SignUp />;
        return (
            <section aria-label="December" className="flex flex-col gap-4">
                <h2 className="text-2xl font-bold">This December</h2>
                {guest.over ? (
                    <GuestResult />
                ) : (
                    <Button component={Link} href="/" size="lg" className="w-full sm:w-auto sm:self-start">
                        Play tonight&apos;s Prudle
                    </Button>
                )}
            </section>
        );
    }
    if (!summary?.season || !tonight) return null;
    return (
        <section aria-label="December" className="flex flex-col gap-4">
            <h2 className="text-2xl font-bold">This December</h2>
            {summary.playable && !summary.done && (
                <Button component={Link} href="/" size="lg" className="w-full sm:w-auto sm:self-start">
                    Play tonight&apos;s Prudle
                </Button>
            )}
            {summary.done && <PrudleResult date={tonight} />}
            <div className="mt-2">
                <Standings heading="December leaderboard" />
            </div>
        </section>
    );
}

// ShowColors, out of season, lets you see the coming December's colors
// without playing: the week and calendar hide them until each night's game.
// Signed out it's this browser's "Every night"; signed in, Prudle off (as in
// /settings). Either way it can be taken back.
function ShowColors() {
    const { summary, tonight, hidden, guest, reload } = usePrudle();
    const { me } = useAuth();
    const [saving, setSaving] = useState(false);
    if (!tonight || me === undefined || (me && !summary)) return null;
    const off = me ? !!summary?.off : guest.off;
    if (!off && !hidden(`${tonight.slice(0, 4)}-12-31`)) return null;
    const set = async (o: boolean) => {
        if (!me) return guest.setOff(o);
        setSaving(true);
        try {
            await api("/me/prudle/settings", { method: "PUT", body: json<PrudleSettings>({ off: o }) });
            reload();
        } finally {
            setSaving(false);
        }
    };
    return (
        <section aria-label="December's colors" className="flex flex-col gap-3 rounded-xl bg-panel p-5">
            {off ? (
                <>
                    <p className="text-lg">December&apos;s colors show on the calendar.</p>
                    <button
                        type="button"
                        onClick={() => set(false)}
                        disabled={saving}
                        className="min-h-11 self-start text-lg text-muted underline underline-offset-4 hover:text-fg"
                    >
                        Hide them to play Prudle
                    </button>
                </>
            ) : (
                <>
                    <p className="text-lg">
                        December&apos;s colors stay hidden until each night&apos;s game. Not playing?
                    </p>
                    <Button
                        variant="default"
                        size="lg"
                        loading={saving}
                        onClick={() => set(true)}
                        className="w-full sm:w-auto sm:self-start"
                    >
                        Show December&apos;s colors
                    </Button>
                </>
            )}
        </section>
    );
}

// YourPrudle is your record: December's wins and streak, and practice.
function YourPrudle({ finished, total }: { finished: number; total: number }) {
    const { summary } = usePrudle();
    return (
        <section aria-label="Your Prudle record" className="flex flex-col gap-4">
            <h2 className="text-2xl font-bold">Your Prudle</h2>
            <dl className="grid grid-cols-2 gap-3">
                {summary?.season && <Tile label="Won this December" value={String(summary.won)} />}
                {summary?.season && <Tile label="In a row" value={String(summary.streak)} />}
                <Tile label="Rounds played" value={String(finished)} />
                <Tile label="Practice points" value={String(total)} />
            </dl>
        </section>
    );
}

const SORTS: { label: string; value: Sort }[] = [
    { label: "Up next", value: "next" },
    { label: "Easiest", value: "easiest" },
    { label: "Newest", value: "newest" },
    { label: "Hardest", value: "hardest" },
];

// SHOWN is how many rounds the list shows at a time.
const SHOWN = 5;

const TIER_WORDS: Record<string, string> = { easy: "Easy", medium: "Medium", hard: "Hard" };
const TIERS: Tier[] = ["easy", "medium", "hard"];

function Rounds({
    cards,
    played,
    sticker,
    signedIn,
}: {
    cards: PracticeRoundCard[];
    played: (c: PracticeRoundCard) => number;
    sticker: boolean;
    signedIn: boolean;
}) {
    const [sort, setSort] = useState<Sort>("next");
    const [shown, setShown] = useState(SHOWN);
    if (cards.length === 0) return <p className="text-lg text-muted">No rounds yet. Check back soon.</p>;
    const list = sortRounds(cards, played, sort).slice(0, shown);
    return (
        <>
            <SegmentedControl
                value={sort}
                onChange={(v) => {
                    setSort(v as Sort);
                    setShown(SHOWN);
                }}
                data={SORTS}
                size="md"
                fullWidth
                aria-label="Sort rounds"
            />
            <ol className="flex flex-col gap-3 pt-2">
                {list.map((c, i) => (
                    <li key={c.round}>
                        <RoundCard
                            c={c}
                            played={played(c)}
                            signedIn={signedIn}
                            sticker={sticker && sort === "next" && i === 0 && played(c) < c.nights.length}
                        />
                    </li>
                ))}
            </ol>
            {shown < cards.length && (
                <Button variant="default" size="lg" onClick={() => setShown(shown + SHOWN)}>
                    Show more
                </Button>
            )}
        </>
    );
}

function RoundCard({
    c,
    played,
    sticker,
    signedIn,
}: {
    c: PracticeRoundCard;
    played: number;
    sticker: boolean;
    signedIn: boolean;
}) {
    const total = c.nights.length;
    const mine =
        played === 0
            ? "Not played"
            : played < total
              ? `${played} of ${total} played`
              : signedIn
                ? `You: ${c.points} of ${c.possible}`
                : "Played";
    const tiers = c.nights.map((n) => TIER_WORDS[n.tier] ?? n.tier).join(", ");
    return (
        <Link
            href={`/prudle/play?r=${c.round}`}
            aria-label={`${dateSpan(c.from, c.to)}: ${tiers}. ${c.possible} points possible. ${mine}`}
            className="relative flex flex-col gap-2 rounded-xl bg-panel px-4 py-4 hover:bg-raised"
        >
            {sticker && (
                <span className="sticker absolute -top-4 right-3 rounded-lg bg-pop px-3 py-1 text-base font-extrabold text-on-pop shadow-lg ring-2 ring-surface">
                    Play now!
                </span>
            )}
            <span className="flex flex-col">
                <span className="text-xl font-bold">{dateSpan(c.from, c.to)}</span>
                <span className="text-lg text-muted">
                    <span className="font-bold text-fg">{c.possible}</span> points possible
                </span>
            </span>
            <span className="flex flex-wrap items-center gap-x-4 gap-y-1 text-lg" aria-hidden>
                {TIERS.map((t) => {
                    const count = c.nights.filter((n) => n.tier === t).length;
                    return count ? (
                        <span key={t} className="inline-flex items-center gap-1.5">
                            <Pips tier={t} size={9} />
                            {count} {TIER_WORDS[t]}
                        </span>
                    ) : null;
                })}
            </span>
            <span className="flex flex-wrap justify-between gap-x-4 text-lg">
                <span className={played === total ? "font-bold" : "text-muted"}>{mine}</span>
                {c.finished > 0 && (
                    <span className="text-muted">
                        Everyone: avg {c.average} · best {c.best}
                    </span>
                )}
            </span>
        </Link>
    );
}
