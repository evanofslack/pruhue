"use client";

import { useState } from "react";
import Link from "next/link";
import { Button, SegmentedControl, Skeleton } from "@mantine/core";
import type { PracticeRoundCard, PracticeRounds } from "@/interfaces/api";
import type { ColorKey } from "@/interfaces/schedule";
import { useApi } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { inSeason, usePrudle } from "@/lib/blackout";
import { dateSpan } from "@/lib/format";
import { bandsOf, usePalette } from "@/lib/palette";
import { type Sort, played, replay, sortRounds, usePractice } from "@/lib/practice";
import { type Mark, type Tier } from "@/lib/prudle";
import { Lamp, LampRows } from "@/components/Lamp";
import { WORD } from "@/components/Prudle";
import { Pips } from "@/components/PrudleBits";
import { PrudleResult, PrudleSignIn } from "@/components/PrudleGame";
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
    const hasPlayed =
        !!summary?.games.length || !!mine.data?.rounds.length || Object.keys(saved?.games ?? {}).length > 0;
    // in December, tonight's unplayed board is the one thing to do
    const tonightFirst = !!summary?.season && summary.playable && !summary.done;
    return (
        <Shell wide>
            <div className="flex flex-col gap-12 lg:grid lg:grid-cols-2 lg:items-start lg:gap-x-10">
                <div className="flex min-w-0 flex-col gap-12">
                    <header className="flex flex-col gap-2">
                        <h1 className="text-4xl font-bold">Prudle</h1>
                        <p className="text-xl text-muted">
                            Guess the tower&apos;s colors from the night&apos;s cause.
                        </p>
                    </header>
                    {saved && <HowToPlay open={!hasPlayed} />}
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
                    <p className="text-lg text-muted">
                        Rounds of five past nights, in date order. Play any one.
                    </p>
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

// HowToPlay shows a game instead of telling it: a cause, two guesses as lamps
// and the crown they lit. Open until you've played.
const EXAMPLE = {
    cause: "Opening Day at Fenway",
    date: "2026-03-26",
    answer: ["red", "white"] as ColorKey[],
};
const EXAMPLE_GUESSES: ColorKey[][] = [
    ["pink", "blue"],
    ["red", "white"],
];

function HowToPlay({ open }: { open: boolean }) {
    const palette = usePalette();
    const game = replay(EXAMPLE.answer, EXAMPLE_GUESSES);
    return (
        <details open={open} className="rounded-xl bg-panel">
            <summary className="flex min-h-14 cursor-pointer items-center px-4 text-xl font-bold">
                How to play
            </summary>
            <div className="flex flex-col gap-5 px-4 pb-5">
                <div className="flex items-end gap-5">
                    <Tower
                        bands={bandsOf(EXAMPLE.answer, palette)}
                        night={EXAMPLE.date}
                        className="block h-44 w-[111px] shrink-0 rounded-lg"
                        title="The tower lit for the example"
                    />
                    <div className="flex min-w-0 flex-col gap-3">
                        <p className="text-lg">
                            <span className="text-muted">The cause:</span>{" "}
                            <span className="font-bold">{EXAMPLE.cause}</span>
                        </p>
                        {palette && <LampRows turns={game.turns} palette={palette} won />}
                    </div>
                </div>
                <p className="flex flex-wrap items-center gap-x-5 gap-y-2 text-lg">
                    {(["hit", "close", "miss"] as Mark[]).map((m) => (
                        <span key={m} className="inline-flex items-center gap-2">
                            <Lamp mark={m} fill="var(--color-muted)" size={20} />
                            {WORD[m]}
                        </span>
                    ))}
                </p>
                <p className="text-lg">6 guesses. Find the exact colors.</p>
            </div>
        </details>
    );
}

// December is tonight's game in season: a way to it, or how it went and the
// top of the board. Signed out, a sign-in card.
function December() {
    const { summary, tonight } = usePrudle();
    const { me } = useAuth();
    if (me === null) return <PrudleSignIn />;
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
            <Standings />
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
    { label: "Newest", value: "newest" },
    { label: "Hardest", value: "hardest" },
];

// SHOWN is how many rounds the list shows at a time.
const SHOWN = 8;

const TIER_WORDS: Record<string, string> = { easy: "Easy", medium: "Medium", hard: "Hard" };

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
            <span className="flex items-center gap-3" aria-hidden>
                {c.nights.map((n) => (
                    <Pips key={n.slot} tier={n.tier as Tier} size={9} />
                ))}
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
