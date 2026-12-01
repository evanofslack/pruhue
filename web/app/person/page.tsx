"use client";

import { Suspense } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Button, Skeleton } from "@mantine/core";
import type { Person } from "@/interfaces/api";
import { useApi, useOnSightingsChanged } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { monthTitle } from "@/lib/format";
import { inSeason } from "@/lib/blackout";
import { ordinal } from "@/lib/prudle";
import { NightsLog, Tile } from "@/components/NightsLog";
import { ErrorNote, Shell } from "@/components/Shell";
import { PrudleMonth, useNightSheet } from "@/components/PrudleMonth";
import { useLeaderboard } from "@/components/Standings";

// /person?id= is someone's page, members only, in two parts: their sightings
// (stats, nights with stars and notes) and their Prudle (December's place and
// month, practice rounds).
function PersonPage() {
    const { me } = useAuth();
    const id = useSearchParams().get("id") ?? "";
    const valid = /^\d+$/.test(id);
    const { data, error, reload } = useApi<Person>(me && valid ? `/users/${id}` : null);
    useOnSightingsChanged(reload);
    if (me === undefined) return <Skeleton height={400} radius="lg" />;
    if (me === null) {
        return (
            <div className="flex flex-col items-start gap-4 rounded-xl bg-panel p-6">
                <p className="text-lg">Sign in to see people&apos;s nights.</p>
                <Button
                    component={Link}
                    href={`/login?next=${encodeURIComponent(`/person?id=${id}`)}`}
                    size="lg"
                >
                    Sign in
                </Button>
            </div>
        );
    }
    if (!valid) return <ErrorNote error={new Error("that link is missing who it's for")} />;
    if (error) return <ErrorNote error={error} retry={reload} />;
    if (!data || String(data.id) !== id) return <Skeleton height={400} radius="lg" />;
    return (
        <section aria-label={data.name} className="mx-auto flex w-full max-w-2xl flex-col gap-8">
            <header className="flex flex-col gap-1">
                <h1 className="text-3xl font-bold">{data.mine ? "You" : data.name}</h1>
                <p className="text-lg text-muted">Here since {monthTitle(data.joined.slice(0, 7))}</p>
            </header>
            <section aria-label="Sightings" className="flex flex-col gap-4">
                <h2 className="text-2xl font-bold">Sightings</h2>
                <NightsLog stats={data.stats} nights={data.nights} own={data.mine} />
            </section>
            <PrudlePart person={data} />
        </section>
    );
}

// PrudlePart is their Prudle: this December's place and month (from the
// leaderboard, a cell opens that night's game) and their practice rounds.
function PrudlePart({ person }: { person: Person }) {
    const season = inSeason(person.stats.tonight);
    const { data } = useLeaderboard(undefined, season);
    const { show, sheet } = useNightSheet(data?.nights ?? []);
    if (!season && person.practice_rounds === 0) return null;
    const standing = data?.people.find((p) => p.user_id === person.id);
    return (
        <section aria-label="Prudle" className="flex flex-col gap-4">
            <h2 className="text-2xl font-bold">Prudle</h2>
            <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
                {season && (
                    <>
                        <Tile
                            label="December"
                            value={
                                person.prudle_rank > 0
                                    ? `${ordinal(person.prudle_rank)} · ${person.prudle_points} pts`
                                    : "–"
                            }
                        />
                        <Tile label="Won" value={String(person.prudle_won)} />
                        <Tile label="Streak" value={String(person.prudle_streak)} />
                        <Tile label="★ Called it" value={String(standing?.called_its ?? 0)} />
                    </>
                )}
                {person.practice_rounds > 0 && (
                    <Tile
                        label="Practice rounds"
                        value={`${person.practice_rounds} · best ${person.practice_best}`}
                    />
                )}
            </dl>
            {season && data && standing && (
                <PrudleMonth
                    year={data.year}
                    standing={standing}
                    nights={data.nights}
                    onOpen={(d) => show(d, standing)}
                />
            )}
            <div className="flex flex-wrap gap-x-6">
                {season && (
                    <Link
                        href="/leaderboard"
                        className="inline-flex min-h-11 items-center text-lg text-muted underline-offset-4 hover:text-fg hover:underline"
                    >
                        See full leaderboard
                    </Link>
                )}
                <Link
                    href="/prudle"
                    className="inline-flex min-h-11 items-center text-lg text-muted underline-offset-4 hover:text-fg hover:underline"
                >
                    Practice
                </Link>
            </div>
            {sheet}
        </section>
    );
}

export default function Page() {
    return (
        <Shell>
            <Suspense fallback={<Skeleton height={400} radius="lg" />}>
                <PersonPage />
            </Suspense>
        </Shell>
    );
}
