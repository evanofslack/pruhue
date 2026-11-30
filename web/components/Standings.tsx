"use client";

import Link from "next/link";
import type { PrudleLeaderboard, PrudleStanding } from "@/interfaces/api";
import { useApi } from "@/lib/api";
import { ordinal } from "@/lib/prudle";
import { PersonLink } from "./PersonLink";

// The December leaderboard (GET /prudle/leaderboard): points over the month, a
// missed night 0. Tonight counts once you've finished it. Standings is the top
// of the board plus you, for the home page's Prudle card; /leaderboard has it all.

export function useLeaderboard(year?: number, enabled = true) {
    const path = `/prudle/leaderboard${year ? `?year=${year}` : ""}`;
    return useApi<PrudleLeaderboard>(enabled ? path : null, 5 * 60_000);
}

// Name is a standing's name: "You", or a link to their page.
export function Name({ p }: { p: PrudleStanding }) {
    return p.mine ? <span className="font-bold">You</span> : <PersonLink id={p.user_id} name={p.name} />;
}

// Score is "412 of 610".
export function Score({ p }: { p: PrudleStanding }) {
    return (
        <span>
            <span className="font-bold">{p.total}</span>
            <span className="text-muted"> of {p.possible}</span>
        </span>
    );
}

const TOP = 3;

export function Standings() {
    const { data } = useLeaderboard();
    if (!data || data.people.length === 0) return null;
    const top = data.people.slice(0, TOP);
    const me = data.people.find((p) => p.mine);
    const rows = me && !top.includes(me) ? [...top, me] : top;
    return (
        <div className="flex flex-col gap-2">
            <ol
                className="flex flex-col divide-y divide-line rounded-xl bg-panel"
                aria-label="December leaderboard"
            >
                {rows.map((p) => (
                    <li key={p.user_id} className="flex min-h-12 items-center gap-3 px-4 py-2 text-lg">
                        <span className="w-10 shrink-0 text-muted">{ordinal(p.rank)}</span>
                        <span className="min-w-0 flex-1 truncate">
                            <Name p={p} />
                        </span>
                        <Score p={p} />
                    </li>
                ))}
            </ol>
            <Link
                href="/leaderboard"
                className="inline-flex min-h-11 items-center self-end px-2 text-lg text-muted underline-offset-4 hover:text-fg hover:underline"
            >
                Whole board
            </Link>
        </div>
    );
}

// Rank is "You're 2nd of 5 this December", once you're on the board.
export function Rank() {
    const { data } = useLeaderboard();
    const me = data?.people.find((p) => p.mine);
    if (!data || !me) return null;
    return (
        <p className="text-lg">
            You&apos;re {ordinal(me.rank)} of {data.people.length} this December
            <span className="text-muted">
                {" · "}
                {me.total} of {me.possible}
            </span>
        </p>
    );
}
