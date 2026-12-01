"use client";

import { useState } from "react";
import Link from "next/link";
import { Button, Rating, SegmentedControl } from "@mantine/core";
import type { ColorCount, LoggedNight, MyStats } from "@/interfaces/api";
import { colorNames, longDate, shortDate, weekdayAbbr } from "@/lib/format";
import { bandsOf, usePalette } from "@/lib/palette";
import { HIDDEN, HIDDEN_NAME, usePrudle } from "@/lib/blackout";
import { Crown } from "./Tower";
import { CauseLink } from "./CauseLink";
import { Reactions } from "./Reactions";

const RECENT = 5;
const MORE = 10;

// useFavorites is someone's top colors, or none while a night they logged is
// Prudle-hidden (it would show in their colors).
export function useFavorites(stats: MyStats, nights: LoggedNight[]): ColorCount[] {
    const { hidden } = usePrudle();
    return nights.some((n) => hidden(n.date)) ? [] : stats.favorites;
}

// NightsLog is someone's logged nights: the stat tiles (unless the page says
// them another way), then the newest few nights, each opening its night, with
// its note first, and "Show 10 more" a page at a time. When some nights have notes and some don't,
// a switch shows only the noted ones (the first view on someone else's page).
// Yours on the home page, anyone's on /person.
export function NightsLog({
    stats: st,
    nights,
    own,
    tiles = true,
}: {
    stats: MyStats;
    nights: LoggedNight[];
    own?: boolean;
    tiles?: boolean;
}) {
    const palette = usePalette();
    const { hidden } = usePrudle();
    const [count, setCount] = useState(RECENT);
    const noted = nights.filter((n) => n.note).length;
    const filter = noted > 0 && noted < nights.length;
    const [notes, setNotes] = useState(!own);
    const list = filter && notes ? nights.filter((n) => n.note) : nights;
    const shown = list.slice(0, count);
    const left = list.length - shown.length;
    const favorites = useFavorites(st, nights);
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
            {tiles && (
                <dl className="grid grid-cols-2 gap-3 sm:grid-cols-4 lg:grid-cols-2">
                    <Tile label="Nights seen" value={String(st.seen)} />
                    <Tile label="Streak" value={String(st.streak)} />
                    <Tile label="Average" value={st.rated ? `★ ${st.average.toFixed(1)}` : "–"} />
                    <div className="flex flex-col gap-1 rounded-xl bg-panel p-4">
                        <dt className="text-sm text-muted">{own ? "Your colors" : "Top colors"}</dt>
                        <dd className="flex gap-1.5 pt-1">
                            {favorites.length
                                ? favorites.map((f) => (
                                      <span
                                          key={f.color}
                                          title={`${colorNames([f.color], palette)}: ${f.count}`}
                                      >
                                          <Crown bands={bandsOf([f.color], palette)} className="h-7 w-7" />
                                      </span>
                                  ))
                                : "–"}
                        </dd>
                    </div>
                </dl>
            )}
            {filter && (
                <SegmentedControl
                    size="md"
                    value={notes ? "notes" : "all"}
                    onChange={(v) => {
                        setNotes(v === "notes");
                        setCount(RECENT);
                    }}
                    data={[
                        { value: "notes", label: `With notes (${noted})` },
                        { value: "all", label: `All (${nights.length})` },
                    ]}
                    className="self-start"
                    aria-label="Which nights"
                />
            )}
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
                            {/* the note is what people come for: it leads, the colors and cause under it */}
                            {n.note && <span className="text-lg text-fg">&ldquo;{n.note}&rdquo;</span>}
                            <span className={n.note ? "truncate text-muted" : "truncate text-lg"}>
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
                            {!own && (
                                <span className="relative z-10 pt-1">
                                    <Reactions sighting={n} hidden={hidden(n.date)} />
                                </span>
                            )}
                        </span>
                    </li>
                ))}
            </ul>
            {(left > 0 || count > RECENT) && (
                <div className="flex flex-wrap items-center gap-x-6 gap-y-2">
                    {left > 0 && (
                        <Button variant="default" size="md" onClick={() => setCount(count + MORE)}>
                            {left > MORE ? `Show ${MORE} more (${left} left)` : `Show ${left} more`}
                        </Button>
                    )}
                    {count > RECENT && (
                        <button
                            type="button"
                            onClick={() => setCount(RECENT)}
                            className="min-h-11 text-muted underline-offset-4 hover:text-fg hover:underline"
                        >
                            Show fewer
                        </button>
                    )}
                </div>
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
