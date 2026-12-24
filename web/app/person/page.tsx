"use client";

import { Suspense } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Button, Skeleton } from "@mantine/core";
import type { Person } from "@/interfaces/api";
import { useApi, useOnSightingsChanged } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { colorNames, monthTitle } from "@/lib/format";
import { bandsOf, soft, usePalette } from "@/lib/palette";
import { inSeason } from "@/lib/blackout";
import { ordinal } from "@/lib/prudle";
import { badgeName } from "@/lib/wrapped";
import { NightsLog, Tile } from "@/components/NightsLog";
import { useColorCounts } from "@/components/Colors";
import { Crown } from "@/components/Tower";
import { ErrorNote, Shell } from "@/components/Shell";
import { PrudleMonth, useNightSheet } from "@/components/PrudleMonth";
import { useLeaderboard } from "@/components/Standings";

// /person?id= is someone's page, members only: a header that sums them up
// (initial, nights, average, streak, top colors), their sightings (notes
// first) and every color they've seen, and in December their Prudle (place and
// month).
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
            <Header person={data} />
            <section aria-label="Sightings" className="flex flex-col gap-4">
                <h2 className="text-2xl font-bold">Sightings</h2>
                <NightsLog stats={data.stats} nights={data.nights} own={data.mine} tiles={false} />
            </section>
            <BadgesPart person={data} />
            <PrudlePart person={data} />
        </section>
    );
}

// Header sums someone up in a line: a round initial ringed in their top color,
// their name, "23 nights · ★ 4.2 average · 3-night streak", when they joined,
// and their top colors as crowns.
function Header({ person }: { person: Person }) {
    const palette = usePalette();
    const st = person.stats;
    const favorites = useColorCounts(person.nights).counts.slice(0, 3);
    const ring = favorites.length ? bandsOf([favorites[0].color], palette)[0] : undefined;
    const name = person.mine ? "You" : person.name;
    const summary = [
        st.seen === 1 ? "1 night" : `${st.seen} nights`,
        st.rated > 0 && `★ ${st.average.toFixed(1)} average`,
        st.streak > 1 && `${st.streak}-night streak`,
    ].filter(Boolean);
    return (
        <header className="flex items-center gap-4">
            <span
                aria-hidden
                className="flex h-16 w-16 shrink-0 items-center justify-center rounded-full bg-raised text-3xl font-bold"
                style={ring ? { boxShadow: `0 0 0 4px ${soft(ring)}` } : undefined}
            >
                {person.name.slice(0, 1).toUpperCase()}
            </span>
            <div className="flex min-w-0 flex-col gap-1">
                <h1 className="text-3xl font-bold">{name}</h1>
                {st.seen > 0 && <p className="text-lg">{summary.join(" · ")}</p>}
                <p className="text-muted">Here since {monthTitle(person.joined.slice(0, 7))}</p>
                {favorites.length > 0 && (
                    <p className="flex items-center gap-1.5 pt-1">
                        <span className="sr-only">Top colors:</span>
                        {favorites.map((f) => (
                            <span key={f.color}>
                                <Crown bands={bandsOf([f.color], palette)} className="h-8 w-8" />
                                <span className="sr-only">{colorNames([f.color], palette)}</span>
                            </span>
                        ))}
                    </p>
                )}
            </div>
        </header>
    );
}

// BadgesPart is the badges of their Decembers (Pruhue Wrapped), newest first.
// On your own page each year opens its story.
function BadgesPart({ person }: { person: Person }) {
    if (person.wrapped.length === 0) return null;
    return (
        <section aria-label="Badges" className="flex flex-col gap-4">
            <h2 className="text-2xl font-bold">Badges</h2>
            {person.wrapped.map((w) => (
                <div key={w.year} className="flex flex-col gap-2">
                    <h3 className="text-lg text-muted">December {w.year}</h3>
                    <ul className="flex flex-wrap gap-2">
                        {w.badges.map((k) => (
                            <li key={k} className="rounded-md bg-raised px-3 py-1.5 text-base font-bold">
                                {badgeName(k)}
                            </li>
                        ))}
                    </ul>
                    {person.mine && (
                        <Link
                            href={`/wrapped?year=${w.year}`}
                            className="inline-flex min-h-11 items-center self-start text-lg text-muted underline underline-offset-4 hover:text-fg"
                        >
                            Watch your {w.year} Wrapped
                        </Link>
                    )}
                </div>
            ))}
        </section>
    );
}

// PrudlePart is their December Prudle: place, wins, streak, Called its and the
// month (from the leaderboard, a cell opens that night's game). Not there
// outside December.
function PrudlePart({ person }: { person: Person }) {
    const season = inSeason(person.stats.tonight);
    const { data } = useLeaderboard(undefined, season);
    const { show, sheet } = useNightSheet(data?.nights ?? []);
    if (!season) return null;
    const standing = data?.people.find((p) => p.user_id === person.id);
    return (
        <section aria-label="Prudle" className="flex flex-col gap-4">
            <h2 className="text-2xl font-bold">Prudle</h2>
            <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4">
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
            </dl>
            {data && standing && (
                <PrudleMonth
                    year={data.year}
                    standing={standing}
                    nights={data.nights}
                    onOpen={(d) => show(d, standing)}
                />
            )}
            <Link
                href="/leaderboard"
                className="inline-flex min-h-11 items-center self-start text-lg text-muted underline-offset-4 hover:text-fg hover:underline"
            >
                See full leaderboard
            </Link>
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
