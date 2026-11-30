"use client";

import { Suspense, useState } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Button, Skeleton } from "@mantine/core";
import type { PrudleBoardNight, PrudleLeaderboard, PrudleStanding } from "@/interfaces/api";
import { useAuth } from "@/lib/auth";
import { dayOfMonth, longDate } from "@/lib/format";
import { type Tier, TIER_WORD, WORTH, ordinal } from "@/lib/prudle";
import { Name, Score, useLeaderboard } from "@/components/Standings";
import { ErrorNote, Shell } from "@/components/Shell";
import { Pips, TierChip } from "@/components/PrudleBits";
import { NightCell, PrudleMonth, Ramp, useNightSheet } from "@/components/PrudleMonth";

// /leaderboard?year= is December's Prudle board in full, members only. On a
// phone a ranked list (tap a person for their month); on a computer each
// person's nights as a row of small cells, a gap between weeks. A night shows
// once it's open to you: past nights, and tonight once your own game is over.
// A cell opens that game.

function Board() {
    const { me } = useAuth();
    const q = useSearchParams().get("year");
    const year = q && /^\d{4}$/.test(q) ? Number(q) : undefined;
    const { data, error, reload } = useLeaderboard(year, !!me);
    const { show, sheet } = useNightSheet(data?.nights ?? []);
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
            <header className="flex flex-col gap-3">
                <h1 className="text-3xl font-bold">Prudle, December {data.year}</h1>
                <Legend />
            </header>
            {data.people.length === 0 ? (
                <p className="rounded-xl bg-panel p-4 text-lg text-muted">
                    {data.tonight < `${data.year}-12-01`
                        ? "Prudle starts December 1."
                        : "No one has played yet."}
                </p>
            ) : (
                <>
                    <List data={data} onOpen={show} />
                    <Grid data={data} onOpen={show} />
                </>
            )}
            {sheet}
        </section>
    );
}

// Legend is what a night is worth, in chips, what changes it, and the cells'
// key; the tie-break waits behind a quiet toggle.
function Legend() {
    const [open, setOpen] = useState(false);
    return (
        <div className="flex flex-col gap-2">
            <div className="flex flex-wrap items-center gap-2">
                {(Object.keys(WORTH) as Tier[]).map((t) => (
                    <TierChip key={t} tier={t} worth={WORTH[t]} />
                ))}
            </div>
            <ul className="flex flex-wrap items-center gap-x-5 gap-y-1 text-lg text-muted">
                <li>−2 per wrong color</li>
                <li>
                    <span className="text-close">★</span> right first guess +20%
                </li>
                <li>
                    <Ramp />
                </li>
            </ul>
            <button
                type="button"
                className="inline-flex min-h-11 items-center gap-1.5 self-start text-muted hover:text-fg"
                aria-expanded={open}
                onClick={() => setOpen(!open)}
            >
                How ranking works
                <svg
                    width="16"
                    height="16"
                    viewBox="0 0 16 16"
                    aria-hidden
                    className={`transition-transform ${open ? "rotate-180" : ""}`}
                >
                    <path
                        d="M4 6 L8 10 L12 6"
                        fill="none"
                        stroke="currentColor"
                        strokeWidth="2"
                        strokeLinecap="round"
                        strokeLinejoin="round"
                    />
                </svg>
            </button>
            {open && (
                <ul className="flex list-disc flex-col gap-1 pl-6 text-lg">
                    <li>Most points wins. A night you miss is 0.</li>
                    <li>A tie goes to fewer wrong colors.</li>
                    <li>Still tied: more ★ Called its.</li>
                </ul>
            )}
        </div>
    );
}

type Open = (date: string, p: PrudleStanding) => void;

// List is the phone's: ranked, a person opens to their month.
function List({ data, onOpen }: { data: PrudleLeaderboard; onOpen: Open }) {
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
                    {open === p.user_id && (
                        <div className="flex flex-col gap-3 px-4 pb-4">
                            <Stats p={p} />
                            <PrudleMonth
                                year={data.year}
                                standing={p}
                                nights={data.nights}
                                onOpen={(d) => onOpen(d, p)}
                            />
                        </div>
                    )}
                </li>
            ))}
        </ol>
    );
}

// Stats is a person's month in a line: wins, Called its, streak, their page.
function Stats({ p }: { p: PrudleStanding }) {
    return (
        <p className="text-muted">
            {p.wins} won of {p.played}
            {p.called_its > 0 && (
                <>
                    {" · "}
                    <span className="text-close">★</span> {p.called_its}
                </>
            )}
            {p.streak > 0 && ` · ${p.streak} in a row`}
            {!p.mine && (
                <>
                    {" · "}
                    <Name p={p} />
                </>
            )}
        </p>
    );
}

// weeks splits the nights where a week starts (Sunday), for the gaps.
function weeks(nights: PrudleBoardNight[]): PrudleBoardNight[][] {
    const out: PrudleBoardNight[][] = [];
    for (const n of nights) {
        const sunday = new Date(`${n.date}T12:00:00Z`).getUTCDay() === 0;
        if (!out.length || sunday) out.push([]);
        out[out.length - 1].push(n);
    }
    return out;
}

// Grid is the computer's: a person a row, a cell a night.
function Grid({ data, onOpen }: { data: PrudleLeaderboard; onOpen: Open }) {
    const ws = weeks(data.nights);
    return (
        <div className="hidden overflow-x-auto rounded-xl bg-panel p-4 lg:block">
            <table className="border-separate border-spacing-y-1.5 text-left">
                <thead>
                    <tr className="text-sm text-muted">
                        <th className="pr-3 font-normal">
                            <span className="sr-only">Rank</span>
                        </th>
                        <th className="pr-4 font-normal">
                            <span className="sr-only">Name</span>
                        </th>
                        <th className="pr-6 font-normal">Points</th>
                        {ws.map((w, i) => (
                            <th key={i} className="pr-3 font-normal">
                                <div className="flex gap-0.5">
                                    {w.map((n) => (
                                        <span
                                            key={n.date}
                                            className="flex w-7 flex-col items-center gap-0.5"
                                            title={`${longDate(n.date)}: ${TIER_WORD[n.tier as Tier] ?? n.tier}, worth ${n.worth}`}
                                        >
                                            <span className="text-fg">{dayOfMonth(n.date)}</span>
                                            <Pips tier={n.tier as Tier} size={6} />
                                        </span>
                                    ))}
                                </div>
                            </th>
                        ))}
                    </tr>
                </thead>
                <tbody>
                    {data.people.map((p) => {
                        const games = new Map(p.nights.map((g) => [g.date, g]));
                        return (
                            <tr key={p.user_id} className="text-lg">
                                <td className="pr-3 text-muted">{ordinal(p.rank)}</td>
                                <td className="max-w-48 truncate pr-4 whitespace-nowrap">
                                    <Name p={p} />
                                </td>
                                <td className="pr-6">
                                    <Score p={p} />
                                </td>
                                {ws.map((w, i) => (
                                    <td key={i} className="pr-3">
                                        <div className="flex gap-0.5">
                                            {w.map((n) => (
                                                <NightCell
                                                    key={n.date}
                                                    night={n}
                                                    game={games.get(n.date)}
                                                    onOpen={() => onOpen(n.date, p)}
                                                />
                                            ))}
                                        </div>
                                    </td>
                                ))}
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
