"use client";

import { Suspense, useEffect } from "react";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Button, Skeleton } from "@mantine/core";
import type { MyWrapped, WrappedResponse } from "@/interfaces/api";
import { ApiError, useApi } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { fullDate } from "@/lib/format";
import { usePalette } from "@/lib/palette";
import { markWrappedSeen } from "@/lib/wrapped";
import { ErrorNote, Shell } from "@/components/Shell";
import { Story } from "@/components/Wrapped";

// /wrapped?year= is your December as a story (components/Wrapped.tsx): the
// latest one that's open unless a year is asked for. An admin can see theirs
// before it opens with &preview=1.
function WrappedPage() {
    const { me } = useAuth();
    const palette = usePalette();
    const q = useSearchParams();
    const preview = q.get("preview") !== null && !!me?.is_admin;
    const { data: mine, error: mineError, reload } = useApi<MyWrapped>(me ? "/me/wrapped" : null);
    const asked = /^\d{4}$/.test(q.get("year") ?? "") ? Number(q.get("year")) : undefined;
    const year = asked ?? (preview ? mine?.year : mine?.years[0]);
    const { data, error } = useApi<WrappedResponse>(
        me && mine && year ? `/me/wrapped/${year}${preview ? "?preview=1" : ""}` : null,
    );
    const opened = data && !preview ? data.wrapped.year : undefined;
    useEffect(() => {
        if (opened) markWrappedSeen(opened);
    }, [opened]);

    if (data && palette) return <Story data={data} palette={palette} />;
    const none = error instanceof ApiError && error.status === 404;
    const failed = mineError ?? (none ? undefined : error);
    return (
        <Shell>
            {me === null ? (
                <Note title="Your Pruhue Wrapped" text="Sign in to see your 31 Nights.">
                    <Button
                        component={Link}
                        href="/login?next=/wrapped"
                        size="lg"
                        className="w-full sm:w-auto"
                    >
                        Sign in
                    </Button>
                </Note>
            ) : failed ? (
                <ErrorNote error={failed} retry={reload} />
            ) : mine && (none || !year) ? (
                <Note
                    title="Your Pruhue Wrapped"
                    text={
                        mine.open || (asked && asked !== mine.year)
                            ? "Nothing to wrap up: log a night or play Prudle in December, and it'll be here in January."
                            : `Your 31 Nights as a story. It opens ${fullDate(mine.opens)}.`
                    }
                >
                    <Button component={Link} href="/" size="lg" className="w-full sm:w-auto">
                        Back to tonight
                    </Button>
                </Note>
            ) : (
                <Skeleton height={400} radius="lg" />
            )}
        </Shell>
    );
}

function Note({ title, text, children }: { title: string; text: string; children: React.ReactNode }) {
    return (
        <section aria-label={title} className="flex flex-col items-start gap-4 rounded-xl bg-panel p-6">
            <h1 className="text-2xl font-bold">{title}</h1>
            <p className="text-lg text-muted">{text}</p>
            {children}
        </section>
    );
}

export default function Page() {
    return (
        <Suspense fallback={null}>
            <WrappedPage />
        </Suspense>
    );
}
