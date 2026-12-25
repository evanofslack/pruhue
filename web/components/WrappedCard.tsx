"use client";

import Link from "next/link";
import { useAuth } from "@/lib/auth";

// WrappedCard is the teaser for Pruhue Wrapped, each person's December as a
// short story: under tonight all through December, and in January until it's
// ready. It opens nothing yet. Signed out it says to sign in, since a Wrapped is
// made of what you logged and played.
export function WrappedCard({ tonight }: { tonight: string }) {
    const { me } = useAuth();
    const month = tonight.slice(5, 7);
    if (me === undefined || (month !== "12" && month !== "01")) return null;
    return (
        <section
            aria-label="Pruhue Wrapped"
            className="relative flex flex-col gap-1 rounded-xl bg-panel p-4 pt-6"
        >
            <span className="sticker-pulse pointer-events-none absolute -top-4 right-3 z-10 rounded-lg bg-wrapped px-3 py-1 text-base font-extrabold text-on-wrapped shadow-lg ring-2 ring-surface">
                coming soon
            </span>
            <h2 className="text-2xl font-bold">Your Pruhue Wrapped</h2>
            {me ? (
                <p className="text-lg text-muted">Your 31 Nights, in a few taps.</p>
            ) : (
                <Link
                    href="/login?next=/"
                    className="inline-flex min-h-11 items-center self-start text-lg text-muted underline underline-offset-4 hover:text-fg"
                >
                    Sign in to see your Pruhue Wrapped
                </Link>
            )}
        </section>
    );
}
