"use client";

import type { MySightings, MyStats } from "@/interfaces/api";
import { useApi, useOnSightingsChanged } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { NightsLog } from "./NightsLog";
import { ErrorNote } from "./Shell";
import { Skeleton } from "@mantine/core";

// MyNights is the signed-in section of the home page: what you've seen and
// how you rated it. Signed out it isn't there at all (sign-in is invite only).
export function MyNights() {
    const { me } = useAuth();
    if (!me) return null;
    return (
        <section
            id="nights"
            aria-label="Your nights"
            className="flex scroll-mt-4 flex-col gap-4 rounded-2xl bg-raised p-3 shadow-lg sm:p-6"
        >
            <h2 className="text-2xl font-bold">Your nights</h2>
            <Log />
        </section>
    );
}

function Log() {
    const stats = useApi<MyStats>("/me/stats");
    const { data, error, reload } = useApi<MySightings>("/me/sightings");
    useOnSightingsChanged(stats.reload);
    useOnSightingsChanged(reload);
    if (error) return <ErrorNote error={error} retry={reload} />;
    if (!data || !stats.data) return <Skeleton height={300} radius="lg" />;
    return <NightsLog stats={stats.data} nights={data.nights} own />;
}
