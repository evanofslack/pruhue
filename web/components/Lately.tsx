"use client";

import { useEffect, useRef, useState } from "react";
import Link from "next/link";
import { IconCamera, IconMessageCircle } from "@tabler/icons-react";
import type { RecentSightings } from "@/interfaces/api";
import { useApi, useOnSightingsChanged } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { relativeName } from "@/lib/format";
import { bandsOf, usePalette } from "@/lib/palette";
import { HIDDEN, usePrudle } from "@/lib/blackout";
import { Crown } from "./Tower";

// Lately is one row of chips under tonight for what everyone else saw this
// past week: Shiv's crown and name over "★4 · Tue", each opening that night.
// The row scrolls sideways rather than wrapping, fading at the edge while
// there's more. Signed in only, and not there at all when nobody else has
// logged a night.
export function Lately({ tonight }: { tonight: string }) {
    const { me } = useAuth();
    if (!me) return null;
    return <Chips tonight={tonight} />;
}

function Chips({ tonight }: { tonight: string }) {
    const palette = usePalette();
    const { hidden } = usePrudle();
    const { data, reload } = useApi<RecentSightings>("/sightings/recent");
    useOnSightingsChanged(reload);
    const row = useRef<HTMLUListElement>(null);
    const [more, setMore] = useState(false);
    const count = data?.sightings.length ?? 0;
    useEffect(() => {
        const el = row.current;
        if (!el) return;
        const check = () => setMore(el.scrollLeft + el.clientWidth < el.scrollWidth - 1);
        check();
        const ro = new ResizeObserver(check);
        ro.observe(el);
        el.addEventListener("scroll", check, { passive: true });
        return () => {
            ro.disconnect();
            el.removeEventListener("scroll", check);
        };
    }, [count]);
    if (!data || count === 0) return null;
    return (
        <section id="lately" aria-label="Lately" className="-mt-6 flex min-w-0 scroll-mt-4 flex-col gap-2">
            <h2 className="text-xl font-bold">Lately</h2>
            <ul
                ref={row}
                className={`-mx-4 flex snap-x scroll-px-4 [scrollbar-width:none] gap-2 overflow-x-auto px-4 pb-1 ${
                    more ? "[mask-image:linear-gradient(to_right,black_80%,transparent)]" : ""
                }`}
            >
                {data.sightings.map((x) => (
                    // relative: the sr-only text is positioned, and would otherwise
                    // escape the row's scroll and widen the whole page
                    <li key={`${x.name}-${x.date}`} className="min-w-36 shrink-0 snap-start">
                        <Link
                            href={`/night?d=${x.date}`}
                            className="relative flex min-h-14 items-center gap-2 rounded-xl bg-panel py-2 pr-3 pl-2 transition-colors hover:bg-raised"
                        >
                            <Crown
                                bands={hidden(x.date) ? HIDDEN : bandsOf(x.lighting.colors, palette)}
                                className="h-8 w-8 shrink-0"
                            />
                            <span className="flex min-w-0 flex-col">
                                <span className="truncate font-bold">
                                    {x.name}
                                    <span className="sr-only"> saw it</span>
                                </span>
                                <span className="flex items-center gap-1 text-sm whitespace-nowrap text-muted">
                                    {x.rating > 0 && <span className="text-accent">★{x.rating}</span>}
                                    {x.rating > 0 && <span aria-hidden>·</span>}
                                    {relativeName(x.date, tonight)}
                                    {x.photo && (
                                        <IconCamera
                                            size={14}
                                            className="shrink-0"
                                            aria-label="with a photo"
                                        />
                                    )}
                                    {x.comments.length > 0 && (
                                        <span
                                            className="inline-flex items-center gap-0.5"
                                            aria-label={
                                                x.comments.length === 1
                                                    ? "1 reply"
                                                    : `${x.comments.length} replies`
                                            }
                                        >
                                            <IconMessageCircle size={14} aria-hidden />
                                            {x.comments.length}
                                        </span>
                                    )}
                                </span>
                            </span>
                        </Link>
                    </li>
                ))}
            </ul>
        </section>
    );
}
