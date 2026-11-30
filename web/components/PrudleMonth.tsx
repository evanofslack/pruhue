"use client";

import { useState } from "react";
import Link from "next/link";
import { Drawer, Modal, Skeleton } from "@mantine/core";
import { useMediaQuery } from "@mantine/hooks";
import type { PrudleBoardGame, PrudleBoardNight, PrudleNight, PrudleStanding } from "@/interfaces/api";
import { useApi } from "@/lib/api";
import { dayOfMonth, longDate } from "@/lib/format";
import { usePalette } from "@/lib/palette";
import type { Turn } from "@/lib/prudle";
import { GuessRings } from "./GuessRings";
import { STATUS_WORD, TierChip } from "./PrudleBits";

// A December of Prudle as small square cells, one a night, brighter the more
// of the night's worth was won: an outline for a game that scored 0, a dashed
// one for a night missed. No numbers or marks in them (hover or tap for those);
// the night's tier shows once, over the leaderboard's columns. The leaderboard
// lines cells up a person to a row; a person's month is them as a calendar. A
// cell opens the night: the tier, the guesses as rings and the points.

// glow is a cell's fill for a share of the night's worth (0 to 1).
export function glow(share: number): string {
    const mix = Math.round(22 + 70 * Math.min(1, Math.max(0, share)));
    return `color-mix(in oklab, var(--color-accent) ${mix}%, var(--color-raised))`;
}

export function NightCell({
    night,
    game,
    big = false,
    onOpen,
}: {
    night: PrudleBoardNight;
    game: PrudleBoardGame | undefined;
    big?: boolean;
    onOpen?: () => void;
}) {
    const scored = !!game && game.points > 0 && night.worth > 0;
    const label = `${longDate(night.date)}: ${
        game
            ? `${STATUS_WORD[game.status] ?? game.status}, ${game.points} of ${night.worth} points${game.called_it ? ", Called it" : ""}`
            : "missed"
    }`;
    return (
        <button
            type="button"
            onClick={onOpen}
            disabled={!game || !onOpen}
            aria-label={label}
            title={label}
            className={`relative rounded-md ${big ? "aspect-square w-full" : "h-7 w-7"} ${
                !game ? "border border-dashed border-line" : scored ? "" : "border border-line bg-raised"
            } ${onOpen && game ? "hover:ring-2 hover:ring-fg/50" : ""}`}
            style={scored ? { background: glow(game.points / night.worth) } : undefined}
        >
            {big && (
                <span
                    className={`absolute top-1 left-1.5 text-[0.75rem] leading-none ${
                        scored && game.points / night.worth > 0.6 ? "text-on-accent" : "text-muted"
                    }`}
                >
                    {dayOfMonth(night.date)}
                </span>
            )}
        </button>
    );
}

// Ramp is the cells' key: dim to bright, few points to the night's worth.
export function Ramp() {
    return (
        <span className="inline-flex items-center gap-2 text-muted">
            fewer points
            <span className="inline-flex gap-0.5" aria-hidden>
                {[0.1, 0.35, 0.6, 0.85, 1].map((f) => (
                    <span key={f} className="h-4 w-4 rounded" style={{ background: glow(f) }} />
                ))}
            </span>
            more
        </span>
    );
}

// days is December of a year, Sundays first, with blanks before the 1st.
function days(year: number): (string | null)[] {
    const first = new Date(Date.UTC(year, 11, 1)).getUTCDay();
    const out: (string | null)[] = Array(first).fill(null);
    for (let d = 1; d <= 31; d++) out.push(`${year}-12-${String(d).padStart(2, "0")}`);
    return out;
}

const WEEK = ["S", "M", "T", "W", "T", "F", "S"];

// PrudleMonth is one person's December as a calendar. Nights not counted yet
// (ahead, or tonight before you've played) are blank.
export function PrudleMonth({
    year,
    standing,
    nights,
    onOpen,
}: {
    year: number;
    standing: PrudleStanding;
    nights: PrudleBoardNight[];
    onOpen: (date: string) => void;
}) {
    const counted = new Map(nights.map((n) => [n.date, n]));
    const games = new Map(standing.nights.map((g) => [g.date, g]));
    return (
        <div className="grid w-full max-w-md grid-cols-7 gap-1" aria-label={`December ${year}`}>
            {WEEK.map((w, i) => (
                <span key={i} className="pb-1 text-center text-sm text-muted" aria-hidden>
                    {w}
                </span>
            ))}
            {days(year).map((d, i) => {
                if (!d) return <span key={`b${i}`} />;
                const n = counted.get(d);
                if (!n) {
                    return (
                        <span
                            key={d}
                            className="flex aspect-square items-start rounded-md bg-raised/40 p-1 text-[0.7rem] leading-none text-subtle"
                        >
                            {dayOfMonth(d)}
                        </span>
                    );
                }
                return <NightCell key={d} night={n} game={games.get(d)} big onOpen={() => onOpen(d)} />;
            })}
        </div>
    );
}

// useNightSheet opens one person's game of a night: a sheet from the bottom
// on a phone, a small dialog on a computer.
export function useNightSheet(nights: PrudleBoardNight[]) {
    const [open, setOpen] = useState<{ date: string; standing: PrudleStanding }>();
    const phone = useMediaQuery("(max-width: 40em)");
    const close = () => setOpen(undefined);
    const night = open && nights.find((n) => n.date === open.date);
    const title = open ? `${open.standing.mine ? "You" : open.standing.name} · ${longDate(open.date)}` : "";
    const body = open && night && <NightGame night={night} standing={open.standing} />;
    const sheet = phone ? (
        <Drawer
            opened={!!open}
            onClose={close}
            position="bottom"
            size="auto"
            styles={{ content: { height: "auto", flex: "0 0 auto" } }}
            title={title}
            classNames={{ title: "text-xl font-bold" }}
        >
            <div className="pb-4">{body}</div>
        </Drawer>
    ) : (
        <Modal
            opened={!!open}
            onClose={close}
            title={title}
            centered
            classNames={{ title: "text-xl font-bold" }}
        >
            {body}
        </Modal>
    );
    return { show: (date: string, standing: PrudleStanding) => setOpen({ date, standing }), sheet };
}

function NightGame({ night, standing }: { night: PrudleBoardNight; standing: PrudleStanding }) {
    const { data } = useApi<PrudleNight>(`/prudle/${night.date}`);
    const palette = usePalette();
    const game = standing.nights.find((g) => g.date === night.date);
    const player = data?.players.find((p) => p.user_id === standing.user_id);
    return (
        <div className="flex flex-col gap-4 text-lg">
            <div className="flex flex-wrap items-center gap-3">
                <TierChip tier={night.tier} worth={night.worth} />
                {game && (
                    <span className="text-muted">
                        {game.called_it ? (
                            <span className="font-bold text-close">★ Called it</span>
                        ) : (
                            STATUS_WORD[game.status]
                        )}
                        {" · "}
                        <span className="font-bold text-fg">{game.points}</span> pts
                    </span>
                )}
            </div>
            {!data || !palette ? (
                <Skeleton height={40} />
            ) : player ? (
                <GuessRings
                    turns={player.rows as Turn[]}
                    palette={palette}
                    won={player.status === "won"}
                    captions
                />
            ) : null}
            <Link
                href={`/night?d=${night.date}`}
                className="self-start text-muted underline underline-offset-4 hover:text-fg"
            >
                The night
            </Link>
        </div>
    );
}
