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

// /person?id= is someone's page: their stats, their nights with stars and
// notes, and their Prudle record in December. Members only.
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
                <p className="text-lg">Sign in to see the family&apos;s nights.</p>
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
    const prudle = inSeason(data.stats.tonight) && (
        <>
            <Tile label="Prudle wins" value={String(data.prudle_won)} />
            <Tile label="Prudle streak" value={String(data.prudle_streak)} />
            {data.prudle_rank > 0 && (
                <Tile
                    label={`December score, ${ordinal(data.prudle_rank)}`}
                    value={`${data.prudle_points} of ${data.prudle_possible}`}
                />
            )}
        </>
    );
    return (
        <section aria-label={data.name} className="mx-auto flex w-full max-w-2xl flex-col gap-4">
            <header className="flex flex-col gap-1">
                <h1 className="text-3xl font-bold">{data.mine ? "You" : data.name}</h1>
                <p className="text-lg text-muted">Here since {monthTitle(data.joined.slice(0, 7))}</p>
            </header>
            <NightsLog
                stats={data.stats}
                nights={data.nights}
                own={data.mine}
                extra={
                    <>
                        {prudle}
                        {data.practice_rounds > 0 && (
                            <Tile
                                label="Practice rounds"
                                value={`${data.practice_rounds} · best ${data.practice_best}`}
                            />
                        )}
                    </>
                }
            />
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
