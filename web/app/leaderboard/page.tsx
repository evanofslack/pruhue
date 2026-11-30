"use client";

import { Suspense, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Button, Skeleton } from "@mantine/core";
import type { PrudleBoardGame, PrudleBoardNight, PrudleLeaderboard, PrudleStanding } from "@/interfaces/api";
import { useAuth } from "@/lib/auth";
import { dayOfMonth, longDate } from "@/lib/format";
import { type Tier, TIER_WORD, ordinal } from "@/lib/prudle";
import { Name, Score, useLeaderboard } from "@/components/Standings";
import { ErrorNote, Shell } from "@/components/Shell";

// /leaderboard?year= is December's Prudle board in full, members only. On a
// phone a ranked list (tap a person for their nights); on a computer a grid
// of people by nights. A night shows once it's open to you: past nights, and
// tonight once your own game is over.

const STATUS: Record<string, string> = { won: "got it", lost: "out of guesses", passed: "peeked" };

function points(g: PrudleBoardGame | undefined): string {
    if (!g) return "–";
    return `${g.called_it ? "★ " : ""}${g.points}`;
}

function Board() {
    const { me } = useAuth();
    const q = useSearchParams().get("year");
    const year = q && /^\d{4}$/.test(q) ? Number(q) : undefined;
    const { data, error, reload } = useLeaderboard(year, !!me);
    if (me === undefined) return <Skeleton height={400} radius="lg" />;
    if (me === null) {
        return (
            <div className="flex flex-col items-start gap-4 rounded-xl bg-panel p-6">
                <p className="text-lg">Sign in to see the family&apos;s Prudle board.</p>
                <Button component={Link} href="/login?next=/leaderboard" size="lg">
                    Sign in
                </Button>
            </div>
        );
    }
    if (error && !data) return <ErrorNote error={error} retry={reload} />;
    if (!data) return <Skeleton height={400} radius="lg" />;
    return (
        <section aria-label="Prudle leaderboard" className="flex flex-col gap-6">
            <header className="flex flex-col gap-1">
                <h1 className="text-3xl font-bold">Prudle, December {data.year}</h1>
                <p className="text-lg text-muted">
                    Points for each night, a missed night 0. Ties go to fewer wrong colors, then more ★ Called
                    its.
                </p>
            </header>
            {data.people.length === 0 ? (
                <p className="rounded-xl bg-panel p-4 text-lg text-muted">
                    {data.tonight < `${data.year}-12-01`
                        ? "Prudle starts December 1."
                        : "No one has played yet."}
                </p>
            ) : (
                <>
                    <List data={data} />
                    <Grid data={data} />
                </>
            )}
        </section>
    );
}

// List is the phone's: ranked, a person opens to their nights.
function List({ data }: { data: PrudleLeaderboard }) {
    const [open, setOpen] = useState<number>();
    return (
        <ol className="flex flex-col divide-y divide-line rounded-xl bg-panel lg:hidden">
            {data.people.map((p) => (
                <li key={p.user_id}>
                    <button
                        type="button"
                        className="flex min-h-14 w-full items-center gap-3 px-4 py-2 text-left text-lg"
                        aria-expanded={open === p.user_id}
                        onClick={() => setOpen(open === p.user_id ? undefined : p.user_id)}
                    >
                        <span className="w-10 shrink-0 text-muted">{ordinal(p.rank)}</span>
                        <span className="min-w-0 flex-1 truncate font-bold">{p.mine ? "You" : p.name}</span>
                        <Score p={p} />
                    </button>
                    {open === p.user_id && <Nights p={p} nights={data.nights} />}
                </li>
            ))}
        </ol>
    );
}

function Nights({ p, nights }: { p: PrudleStanding; nights: PrudleBoardNight[] }) {
    const games = new Map(p.nights.map((g) => [g.date, g]));
    return (
        <div className="flex flex-col gap-3 px-4 pb-4">
            <p className="text-muted">
                {p.wins} won · {p.played} played
                {p.called_its > 0 && ` · ★ ${p.called_its}`}
                {p.streak > 0 && ` · ${p.streak} in a row`}
                {!p.mine && (
                    <>
                        {" · "}
                        <Name p={p} />
                    </>
                )}
            </p>
            <ul className="flex flex-col gap-1">
                {[...nights].reverse().map((n) => {
                    const g = games.get(n.date);
                    return (
                        <li key={n.date} className="flex items-baseline gap-3">
                            <span className="min-w-0 flex-1">
                                {longDate(n.date)}
                                <span className="text-muted">
                                    {" · "}
                                    {TIER_WORD[n.tier as Tier] ?? n.tier}
                                    {g ? ` · ${STATUS[g.status]}` : " · missed"}
                                </span>
                            </span>
                            <span className="font-bold">{points(g)}</span>
                        </li>
                    );
                })}
            </ul>
        </div>
    );
}

// Grid is the computer's: people by nights.
function Grid({ data }: { data: PrudleLeaderboard }) {
    return (
        <div className="hidden overflow-x-auto rounded-xl bg-panel lg:block">
            <table className="w-full border-collapse text-left">
                <thead>
                    <tr className="border-b border-line text-sm text-muted">
                        <th className="px-3 py-2 font-normal">Rank</th>
                        <th className="px-3 py-2 font-normal">Name</th>
                        <th className="px-3 py-2 font-normal">Points</th>
                        {data.nights.map((n) => (
                            <th
                                key={n.date}
                                className="px-2 py-2 text-center font-normal"
                                title={`${longDate(n.date)}: ${TIER_WORD[n.tier as Tier] ?? n.tier}, worth ${n.worth}`}
                            >
                                <span className="block text-base text-fg">{dayOfMonth(n.date)}</span>
                                {(TIER_WORD[n.tier as Tier] ?? n.tier).slice(0, 1)}
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>
                    {data.people.map((p) => {
                        const games = new Map(p.nights.map((g) => [g.date, g]));
                        return (
                            <tr key={p.user_id} className="border-b border-line last:border-0">
                                <td className="px-3 py-2 text-muted">{ordinal(p.rank)}</td>
                                <td className="px-3 py-2 whitespace-nowrap">
                                    <Name p={p} />
                                </td>
                                <td className="px-3 py-2 whitespace-nowrap">
                                    <Score p={p} />
                                </td>
                                {data.nights.map((n) => {
                                    const g = games.get(n.date);
                                    return (
                                        <td
                                            key={n.date}
                                            className={`px-2 py-2 text-center whitespace-nowrap ${g ? "" : "text-subtle"}`}
                                            title={g ? STATUS[g.status] : "missed"}
                                        >
                                            {points(g)}
                                        </td>
                                    );
                                })}
                            </tr>
                        );
                    })}
                </tbody>
            </table>
        </div>
    );
}

export default function Page() {
    return (
        <Shell wide>
            <Suspense fallback={<Skeleton height={400} radius="lg" />}>
                <Board />
            </Suspense>
        </Shell>
    );
}
