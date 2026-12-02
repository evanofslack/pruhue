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

// Score is "412 of 610", or "412 pts" compact (the home card).
export function Score({ p, compact }: { p: PrudleStanding; compact?: boolean }) {
    return (
        <span className="whitespace-nowrap tabular-nums">
            <span className="font-bold">{p.total}</span>
            <span className="text-muted">{compact ? " pts" : ` of ${p.possible}`}</span>
        </span>
    );
}

const TOP = 3;

// raised is for a Standings inside a panel, one level up from it; heading
// goes over it, and away with it when nobody's on the board.
export function Standings({ raised = false, heading }: { raised?: boolean; heading?: string }) {
    const { data } = useLeaderboard();
    if (!data || data.people.length === 0) return null;
    const top = data.people.slice(0, TOP);
    const me = data.people.find((p) => p.mine);
    const rows = me && !top.includes(me) ? [...top, me] : top;
    return (
        <div className="flex flex-col gap-2">
            {heading && <h3 className="text-lg font-bold">{heading}</h3>}
            <ol
                className={`flex flex-col divide-y divide-line rounded-xl ${raised ? "bg-raised" : "bg-panel"}`}
                aria-label="December leaderboard"
            >
                {rows.map((p) => (
                    <li key={p.user_id} className="flex min-h-12 items-center gap-3 px-4 py-2 text-lg">
                        <span className="w-10 shrink-0 text-muted">{ordinal(p.rank)}</span>
                        <span className="min-w-0 flex-1 truncate">
                            <Name p={p} />
                        </span>
                        <Score p={p} compact />
                    </li>
                ))}
            </ol>
            <Link
                href="/leaderboard"
                className="inline-flex min-h-11 items-center self-end px-2 text-lg text-muted underline-offset-4 hover:text-fg hover:underline"
            >
                See full leaderboard
            </Link>
        </div>
    );
}

// Rank is your place, "2nd of 5 · ", ahead of the Prudle card's other stats,
// once you're on the board.
export function Rank() {
    const { data } = useLeaderboard();
    const me = data?.people.find((p) => p.mine);
    if (!data || !me) return null;
    return (
        <span aria-label={`${ordinal(me.rank)} of ${data.people.length}`}>
            <span className="font-bold text-fg">{ordinal(me.rank)}</span> of {data.people.length}
            {" · "}
        </span>
    );
}
