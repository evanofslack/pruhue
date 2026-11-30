import type { PrudleScore } from "@/interfaces/api";
import { type Tier, TIER_PIPS, TIER_WORD, receipt } from "@/lib/prudle";

// Small Prudle pieces shared by tonight's result, practice, the leaderboard and
// person pages: a night's difficulty as a chip, the Called it chip, and a
// score as a little receipt.

const TIER_TEXT: Record<Tier, string> = { easy: "text-easy", medium: "text-medium", hard: "text-hard" };

// Pips are a tier's 1, 2 or 3 filled dots out of 3.
export function Pips({ tier, size = 8 }: { tier: Tier; size?: number }) {
    const n = TIER_PIPS[tier] ?? 0;
    const r = size / 2;
    return (
        <span className={`inline-flex items-center gap-0.5 ${TIER_TEXT[tier] ?? ""}`} aria-hidden>
            {[0, 1, 2].map((i) => (
                <svg key={i} width={size} height={size} viewBox={`0 0 ${size} ${size}`}>
                    <circle
                        cx={r}
                        cy={r}
                        r={r - 1}
                        fill={i < n ? "currentColor" : "none"}
                        stroke="currentColor"
                        strokeWidth={1.5}
                        opacity={i < n ? 1 : 0.45}
                    />
                </svg>
            ))}
        </span>
    );
}

// TierChip is "●●○ Medium", and its worth when asked: "●●○ Medium 20".
export function TierChip({ tier, worth, size = "md" }: { tier: string; worth?: number; size?: "sm" | "md" }) {
    const t = tier as Tier;
    const sm = size === "sm";
    return (
        <span
            className={`inline-flex shrink-0 items-center rounded-full bg-raised font-bold whitespace-nowrap ring-1 ring-line ${
                sm ? "gap-1.5 px-2.5 py-0.5 text-sm" : "gap-2 px-3 py-1 text-base"
            }`}
        >
            <Pips tier={t} size={sm ? 7 : 9} />
            {TIER_WORD[t] ?? tier}
            {worth !== undefined && <span className="font-normal text-muted">{worth}</span>}
        </span>
    );
}

// CalledItChip is the badge for a game won on its first guess.
export function CalledItChip({ size = "md" }: { size?: "sm" | "md" }) {
    return (
        <span
            className={`inline-flex shrink-0 items-center gap-1 rounded-full bg-raised font-bold whitespace-nowrap text-close ${
                size === "sm" ? "px-2.5 py-0.5 text-sm" : "px-3 py-1 text-base"
            }`}
        >
            ★ Called it
        </span>
    );
}

export const STATUS_WORD: Record<string, string> = { won: "Won", lost: "Out of guesses", passed: "Peeked" };

// ResultHeading is how a game ended in a word under a small label ("Prudle",
// "Practice"), or the Called it chip alone when it was won in one.
export function ResultHeading({
    label,
    status,
    calledIt,
}: {
    label: string;
    status: string;
    calledIt: boolean;
}) {
    return (
        <div className="flex flex-col items-start gap-1">
            <span className="text-sm text-muted">{label}</span>
            {calledIt ? (
                <CalledItChip />
            ) : (
                <p className="text-2xl font-bold">{STATUS_WORD[status] ?? status}</p>
            )}
        </div>
    );
}

// ScoreReceipt is a score worked out a line at a time:
//
//   ●●● Hard          30
//   2 wrong colors    −4
//   ★ Called it       +6
//   ───────────────────
//   Points            26
export function ScoreReceipt({ score, status }: { score: PrudleScore; status: "won" | "lost" | "passed" }) {
    const lines = receipt(score, status);
    return (
        <dl
            aria-label="Points"
            className="grid w-full max-w-xs grid-cols-[1fr_auto] items-center gap-x-6 gap-y-2 text-lg tabular-nums"
        >
            <dt>
                <TierChip tier={score.tier} />
            </dt>
            <dd className="text-right">{score.worth}</dd>
            {lines.map((l) => (
                <div key={l.kind} className="contents">
                    <dt className={l.kind === "called" ? "font-bold text-close" : "text-muted"}>
                        {l.kind === "called" && "★ "}
                        {l.label}
                    </dt>
                    <dd className={`text-right ${l.kind === "called" ? "font-bold text-close" : ""}`}>
                        {l.value}
                    </dd>
                </div>
            ))}
            <dt className="border-t border-line pt-2 font-bold">Points</dt>
            <dd className="border-t border-line pt-2 text-right text-2xl font-bold">{score.points}</dd>
        </dl>
    );
}
