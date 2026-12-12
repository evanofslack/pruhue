"use client";

import type { LoggedNight } from "@/interfaces/api";
import type { ColorKey } from "@/interfaces/schedule";
import { colorNames } from "@/lib/format";
import { bandsOf, usePalette } from "@/lib/palette";
import { usePrudle } from "@/lib/blackout";
import { Crown } from "./Tower";

export interface ColorCount {
    color: ColorKey;
    count: number;
}

// useColorCounts is every color someone has seen and on how many of their
// nights, most first (a tie goes to the one seen last). White is left out, as
// are nights with nothing listed and Prudle-hidden nights (counting them would
// give tonight's colors away). total is how many colors there are to see, 0
// until the palette loads.
export function useColorCounts(nights: LoggedNight[]): { counts: ColorCount[]; total: number } {
    const palette = usePalette();
    const { hidden } = usePrudle();
    const counts = new Map<ColorKey, { count: number; last: number }>();
    nights.forEach((n, i) => {
        if (!n.lighting.scheduled || hidden(n.date)) return;
        for (const c of n.lighting.colors) {
            if (c === "white") continue;
            const had = counts.get(c);
            counts.set(c, { count: (had?.count ?? 0) + 1, last: had?.last ?? i }); // nights are newest first
        }
    });
    const list = [...counts]
        .sort(([, a], [, b]) => b.count - a.count || a.last - b.last)
        .map(([color, { count }]) => ({ color, count }));
    const total = palette ? [...palette.keys()].filter((k) => k !== "white").length : 0;
    return { counts: list, total };
}

// colorsOf is "9 of 13", or just "9" before the palette loads.
export const colorsOf = (seen: number, total: number) => (total ? `${seen} of ${total}` : String(seen));

// Colors is the list of someone's colors under their nights: a crown, the name
// and how many nights, with a quiet bar for comparing at a glance. Nothing
// while they've seen no colors yet.
export function Colors({ nights, own }: { nights: LoggedNight[]; own?: boolean }) {
    const palette = usePalette();
    const { counts, total } = useColorCounts(nights);
    if (counts.length === 0) return null;
    const most = counts[0].count;
    const title = own ? "Your colors" : "Colors";
    return (
        <section aria-label={title} className="flex flex-col gap-3">
            <h3 className="flex items-baseline gap-2 text-xl font-bold">
                {title}
                <span className="text-base font-normal text-muted">{colorsOf(counts.length, total)}</span>
            </h3>
            <ul className="flex flex-col gap-1 rounded-xl bg-panel p-2">
                {counts.map((c) => (
                    <li key={c.color} className="relative flex min-h-12 items-center gap-3 px-2">
                        <span
                            aria-hidden
                            className="absolute inset-y-1 left-0 rounded-lg bg-raised"
                            style={{ width: `${(c.count / most) * 100}%` }}
                        />
                        <Crown bands={bandsOf([c.color], palette)} className="relative h-8 w-8 shrink-0" />
                        <span className="relative flex-1 truncate text-lg">
                            {colorNames([c.color], palette)}
                        </span>
                        <span className="relative shrink-0 text-muted">
                            {c.count === 1 ? "1 night" : `${c.count} nights`}
                        </span>
                    </li>
                ))}
            </ul>
        </section>
    );
}
