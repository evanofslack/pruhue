"use client";

import { useState } from "react";
import Link from "next/link";
import { Drawer, Modal, Skeleton } from "@mantine/core";
import { useMediaQuery } from "@mantine/hooks";
import type { PrudleBoardGame, PrudleBoardNight, PrudleNight, PrudleStanding } from "@/interfaces/api";
import { useApi } from "@/lib/api";
import { dayOfMonth, longDate } from "@/lib/format";
import { usePalette } from "@/lib/palette";
import type { Tier, Turn } from "@/lib/prudle";
import { GuessRings } from "./GuessRings";
import { STATUS_WORD, TierChip } from "./PrudleBits";

// A December of Prudle as small square cells, one a night: shaded by how much
// of the night's worth was won (none for a miss, an outline for 0), with the
// points in it, ★ for Called it, and the night's tier as a bar along the
// bottom. The leaderboard lines them up a person to a row; a person's month is
// them as a calendar. A cell opens the night: the tier, the guesses as rings
// and the points.

export const TIER_BAR: Record<Tier, string> = { easy: "bg-easy", medium: "bg-medium", hard: "bg-hard" };

// share is how much of the night's worth a game won, as one of 4 shades.
function shade(g: PrudleBoardGame, worth: number): number {
    if (g.points <= 0 || worth <= 0) return 0;
    return Math.min(4, Math.max(1, Math.ceil((g.points / worth) * 4)));
}

const MIX = [0, 28, 46, 64, 82];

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
    const s = game ? shade(game, night.worth) : 0;
    const label = `${longDate(night.date)}: ${
        game
            ? `${STATUS_WORD[game.status] ?? game.status}, ${game.points} points${game.called_it ? ", Called it" : ""}`
            : "missed"
    }`;
    return (
        <button
            type="button"
            onClick={onOpen}
            disabled={!game || !onOpen}
            aria-label={label}
            title={label}
            className={`relative flex items-center justify-center overflow-hidden rounded-md tabular-nums ${
                big ? "aspect-square w-full text-base" : "h-7 w-7 text-xs"
            } ${game ? "font-bold" : "border border-dashed border-line text-subtle"} ${
                game && s === 0 ? "border border-line bg-raised text-muted" : ""
            } ${s >= 3 ? "text-on-accent" : "text-fg"} ${onOpen && game ? "hover:ring-2 hover:ring-fg/40" : ""}`}
            style={
                s > 0
                    ? {
                          background: `color-mix(in oklab, var(--color-accent) ${MIX[s]}%, var(--color-raised))`,
                      }
                    : undefined
            }
        >
            {big && (
                <span className="absolute top-0.5 left-1 text-[0.7rem] leading-none font-normal opacity-80">
                    {dayOfMonth(night.date)}
                </span>
            )}
            {game ? (
                <span className={big ? "mt-1" : ""}>
                    {game.called_it && "★"}
                    {game.points}
                </span>
            ) : big ? null : (
                "–"
            )}
            <span className={`absolute inset-x-0 bottom-0 h-[3px] ${TIER_BAR[night.tier as Tier] ?? ""}`} />
        </button>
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
