"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import type { MyWrapped } from "@/interfaces/api";
import { useApi } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { wrappedSeen } from "@/lib/wrapped";

// WrappedCard is the way into Pruhue Wrapped, each person's December as a short
// story (/wrapped): under tonight all through December as a teaser, then the
// link all through January. Once this browser has opened it the sticker goes and
// it offers to watch again. No card in January for someone with nothing to wrap. Signed out it says to sign in, since a Wrapped
// is made of what you logged and played.
export function WrappedCard({ tonight }: { tonight: string }) {
    const { me } = useAuth();
    const month = tonight.slice(5, 7);
    const january = month === "01";
    const { data } = useApi<MyWrapped>(me && january ? "/me/wrapped" : null);
    const [seen, setSeen] = useState(true); // until localStorage says otherwise
    const year = data?.year;
    useEffect(() => {
        if (year) setSeen(wrappedSeen(year));
    }, [year]);
    if (me === undefined || (month !== "12" && !january)) return null;
    if (me && january && (!data?.open || !data.years.includes(data.year))) return null;
    const again = !!me && january && seen;
    const card = `relative flex flex-col gap-1 rounded-xl bg-panel p-4 ${again ? "" : "pt-6"}`;
    const inside = (
        <>
            {!again && (
                <span className="sticker-pulse pointer-events-none absolute -top-4 right-3 z-10 rounded-lg bg-wrapped px-3 py-1 text-base font-extrabold text-on-wrapped shadow-lg ring-2 ring-surface">
                    {january ? "it's here!" : "coming soon"}
                </span>
            )}
            <h2 className="text-2xl font-bold">Your Pruhue Wrapped</h2>
        </>
    );
    return (
        <section aria-label="Pruhue Wrapped">
            {me && january ? (
                <Link href="/wrapped" className={`${card} hover:bg-raised`}>
                    {inside}
                    <p className="text-lg text-muted">
                        {again ? "Watch your 31 Nights again." : "Your 31 Nights is ready."}
                    </p>
                </Link>
            ) : (
                <div className={card}>
                    {inside}
                    {me ? (
                        <p className="text-lg text-muted">Your 31 Nights, in a few taps.</p>
                    ) : (
                        <Link
                            href={`/login?next=${january ? "/wrapped" : "/"}`}
                            className="inline-flex min-h-11 items-center self-start text-lg text-muted underline underline-offset-4 hover:text-fg"
                        >
                            Sign in to see your Pruhue Wrapped
                        </Link>
                    )}
                </div>
            )}
        </section>
    );
}
