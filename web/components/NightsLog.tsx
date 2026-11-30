"use client";

import { useState } from "react";
import Link from "next/link";
import { Button, Rating } from "@mantine/core";
import type { LoggedNight, MyStats } from "@/interfaces/api";
import { colorNames, longDate, shortDate, weekdayAbbr } from "@/lib/format";
import { bandsOf, usePalette } from "@/lib/palette";
import { HIDDEN, HIDDEN_NAME, usePrudle } from "@/lib/blackout";
import { Crown } from "./Tower";
import { CauseLink } from "./CauseLink";
import { Reactions } from "./Reactions";

const RECENT = 5;

// NightsLog is someone's logged nights: the stat tiles, then the newest few
// nights (each opening its night) and "Show all". Yours on the home page,
// anyone's on /person.
export function NightsLog({
    stats: st,
    nights,
    own,
    extra,
}: {
    stats: MyStats;
    nights: LoggedNight[];
    own?: boolean;
    extra?: React.ReactNode;
}) {
    const palette = usePalette();
    const { hidden } = usePrudle();
    const [all, setAll] = useState(false);
    const shown = all ? nights : nights.slice(0, RECENT);
    // a hidden night they logged would show in their colors: leave them out till it shows
    const favorites = nights.some((n) => hidden(n.date)) ? [] : st.favorites;
    // nothing logged yet: just the invitation, not a row of zeros
    if (nights.length === 0) {
        return (
            <p className="rounded-xl bg-panel p-6 text-lg text-muted">
                {own ? (
                    <>
                        Nothing yet. Tap <span className="font-bold text-fg">I saw it</span> when the crown is
                        lit.
                    </>
                ) : (
                    "No nights logged yet."
                )}
            </p>
        );
    }
    return (
        <>
            <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-2">
                <Tile label="Nights seen" value={String(st.seen)} />
                <Tile label="Streak" value={String(st.streak)} />
                <Tile label="Average" value={st.rated ? `★ ${st.average.toFixed(1)}` : "–"} />
                <div className="flex flex-col gap-1 rounded-xl bg-panel p-4">
                    <dt className="text-sm text-muted">{own ? "Your colors" : "Top colors"}</dt>
                    <dd className="flex gap-1.5 pt-1">
                        {favorites.length
                            ? favorites.map((f) => (
                                  <span key={f.color} title={`${colorNames([f.color], palette)}: ${f.count}`}>
                                      <Crown bands={bandsOf([f.color], palette)} className="h-7 w-7" />
                                  </span>
                              ))
                            : "–"}
                    </dd>
                </div>
                {extra}
            </dl>
            <ul className="flex flex-col divide-y divide-line overflow-hidden rounded-xl bg-panel">
                {shown.map((n) => (
                    <li
                        key={n.date}
                        className="relative flex items-start gap-4 px-4 py-3 transition-colors hover:bg-raised"
                    >
                        {/* the whole row opens the night; the cause's own link sits above it */}
                        <Link
                            href={`/night?d=${n.date}`}
                            aria-label={`${longDate(n.date)}: ${hidden(n.date) ? HIDDEN_NAME : colorNames(n.lighting.colors, palette)}`}
                            className="absolute inset-0"
                        />
                        <Crown
                            bands={hidden(n.date) ? HIDDEN : bandsOf(n.lighting.colors, palette)}
                            className="mt-1 h-11 w-11"
                        />
                        <span className="w-16 shrink-0">
                            <span className="block font-bold">{weekdayAbbr(n.date)}</span>
                            <span className="block text-sm text-muted">{shortDate(n.date)}</span>
                        </span>
                        <span className="flex min-w-0 flex-1 flex-col gap-0.5">
                            <span className="truncate text-lg">
                                {hidden(n.date) ? HIDDEN_NAME : colorNames(n.lighting.colors, palette)}
                            </span>
                            <span className="truncate text-muted">
                                {n.lighting.scheduled ? (
                                    <CauseLink
                                        cause={n.lighting.cause}
                                        url={hidden(n.date) ? undefined : n.lighting.cause_url}
                                        className="relative z-10"
                                    />
                                ) : (
                                    "Plain white"
                                )}
                            </span>
                            {n.rating > 0 && <Rating value={n.rating} fractions={2} readOnly size="sm" />}
                            {n.note && <span className="text-fg">&ldquo;{n.note}&rdquo;</span>}
                            {!own && (
                                <span className="relative z-10 pt-1">
                                    <Reactions sighting={n} hidden={hidden(n.date)} />
                                </span>
                            )}
                        </span>
                    </li>
                ))}
            </ul>
            {nights.length > RECENT && (
                <Button variant="default" size="md" onClick={() => setAll(!all)} className="self-start">
                    {all ? "Show fewer" : `Show all (${nights.length})`}
                </Button>
            )}
        </>
    );
}

export function Tile({ label, value }: { label: string; value: string }) {
    return (
        <div className="flex flex-col gap-1 rounded-xl bg-panel p-4">
            <dt className="text-sm text-muted">{label}</dt>
            <dd className="text-2xl font-bold">{value}</dd>
        </div>
    );
}
