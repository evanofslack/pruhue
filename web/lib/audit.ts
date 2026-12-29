import type { AuditEvent, AuditKind, AuditPlace } from "@/interfaces/api";
import type { Color, ColorKey } from "@/interfaces/schedule";
import { colorNames, shortDate } from "./format";
import { type Tier, TIER_WORD } from "./prudle";

// The words on /admin/audit.

// KIND_WORDS names each kind of event, for the filter.
export const KIND_WORDS: [AuditKind, string][] = [
    ["signed_up", "Signed up"],
    ["signed_in", "Signed in"],
    ["sign_in_failed", "Failed sign-in"],
    ["signed_out", "Signed out"],
    ["passkey_added", "Passkey added"],
    ["moved_domain", "Moving to the new address"],
    ["renamed", "Name changed"],
    ["visibility", "Who sees them changed"],
    ["frame_claimed", "Frame claimed"],
    ["frame_unclaimed", "Frame let go"],
    ["invite_made", "Invite made"],
    ["person_moved", "Person moved"],
    ["visibility_set", "Visibility set by an admin"],
    ["person_removed", "Person removed"],
    ["override_saved", "Correction saved"],
    ["override_deleted", "Correction deleted"],
    ["reports_accepted", "Reports accepted"],
    ["reports_dismissed", "Reports dismissed"],
    ["photo_removed", "Photo taken down"],
    ["reply_removed", "Reply taken down"],
    ["prudle_tier", "Prudle difficulty set"],
    ["scrape_requested", "Schedule check"],
    ["wrapped_rebuilt", "Wrapped rebuilt"],
    ["feedback_done", "Idea marked"],
    ["feedback_deleted", "Idea deleted"],
    ["frame_prepared", "Frame prepared"],
    ["frame_given", "Frame given"],
    ["frame_released", "Frame taken back"],
    ["frame_hidden", "Frame hidden"],
    ["frame_deleted", "Frame deleted"],
];

const VIA: Record<string, string> = {
    code: "with the family code",
    public: "with no code",
    invite: "with an invite",
};

// eventText is an event as a sentence: "Logan signed in".
export function eventText(e: AuditEvent, palette: Map<ColorKey, Color> | undefined): string {
    const d = e.detail;
    const who = e.actor || "Someone";
    const whom = e.subject || "someone";
    const whose = e.subject ? `${e.subject}'s` : "a";
    const night = d.date ? shortDate(d.date) : "a night";
    const colors = d.colors?.length ? ` to ${colorNames(d.colors, palette)}` : "";
    const named = d.frame ? `"${d.frame}"` : `#${d.device}`;
    const frame = e.subject ? `${e.subject}'s frame ${named}` : `frame ${named}`;
    const switches = [
        d.open !== undefined && `shown to everyone ${d.open ? "on" : "off"}`,
        d.private !== undefined && `shown to everyone ${d.private ? "off" : "on"}`,
        d.photos !== undefined && `photos ${d.photos ? "on" : "off"}`,
    ].filter(Boolean);
    const set = switches.length ? `: ${switches.join(", ")}` : "";
    switch (e.kind) {
        case "signed_up":
            return `${who} signed up ${VIA[d.via ?? ""] ?? ""}, into ${d.group}`;
        case "signed_in":
            return `${who} signed in`;
        case "sign_in_failed":
            return e.subject
                ? `Failed sign-in as ${e.subject}`
                : "Failed sign-in with a passkey we don't know";
        case "signed_out":
            return `${who} signed out`;
        case "passkey_added":
            return `${who} added a passkey`;
        case "moved_domain":
            return `${who} asked to move to the new address`;
        case "renamed":
            return `${who} is now called ${d.name}`;
        case "visibility":
            return `${who} changed who sees them${set}`;
        case "frame_claimed":
            return `${who} claimed ${frame}`;
        case "frame_unclaimed":
            return `${who} let go of ${frame}`;
        case "invite_made":
            return e.subject
                ? `${who} made a new passkey link for ${e.subject}`
                : `${who} made an invite${d.admin ? " for an admin" : ""}${d.group ? ` into ${d.group}` : ""}`;
        case "person_moved":
            return `${who} moved ${whom} from ${d.from} to ${d.group}`;
        case "visibility_set":
            return `${who} set who sees ${whom}${set}`;
        case "person_removed":
            return `${who} removed ${whom} and all they logged`;
        case "override_saved":
            return `${who} corrected ${night}${colors}`;
        case "override_deleted":
            return `${who} deleted the correction on ${night}`;
        case "reports_accepted":
            return `${who} accepted the reports on ${night}, correcting it${colors}`;
        case "reports_dismissed":
            return `${who} dismissed the reports on ${night}`;
        case "photo_removed":
            return `${who} took down ${whose} photo of ${night}`;
        case "reply_removed":
            return `${who} took down ${whose} reply about ${night}`;
        case "prudle_tier":
            return d.tier
                ? `${who} made ${night}'s Prudle ${TIER_WORD[d.tier as Tier] ?? d.tier}`
                : `${who} put ${night}'s Prudle back to its own difficulty`;
        case "scrape_requested":
            return `${who} checked the schedule`;
        case "wrapped_rebuilt":
            return `${who} rebuilt Wrapped ${d.year}`;
        case "feedback_done":
            return `${who} marked ${whose} idea ${d.done ? "done" : "not done"}`;
        case "feedback_deleted":
            return `${who} deleted ${whose} idea`;
        case "frame_prepared":
            return `${who} prepared frame #${d.device}${e.subject ? ` for ${e.subject}` : ""}`;
        case "frame_given":
            return `${who} gave frame ${named} to ${whom}`;
        case "frame_released":
            return `${who} took back ${frame}`;
        case "frame_hidden":
            return d.hidden
                ? `${who} hid ${frame} from its owner`
                : `${who} showed ${frame} to its owner again`;
        case "frame_deleted":
            return `${who} deleted ${frame}`;
        default:
            return `${who}: ${e.kind}`;
    }
}

const regions = new Intl.DisplayNames("en-US", { type: "region" });

function countryName(code: string): string {
    if (code === "T1") return "Tor";
    try {
        return regions.of(code) ?? code;
    } catch {
        return code;
    }
}

// placeName is "Boston, Massachusetts", with the country when it isn't the US;
// empty when nothing is known.
export function placeName(p: AuditPlace): string {
    const country = p.country && (p.country !== "US" || !p.city) ? countryName(p.country) : "";
    return [p.city, p.region !== p.city && p.region, country].filter(Boolean).join(", ");
}

// moment is when something happened, in the reader's own time: "Dec 3, 4:05 PM".
export const moment = (iso: string) =>
    new Date(iso).toLocaleString("en-US", {
        month: "short",
        day: "numeric",
        hour: "numeric",
        minute: "2-digit",
    });

// timeSpan is a visit: "Dec 3, 4:05 PM – 4:20 PM".
export function timeSpan(start: string, end: string): string {
    const [a, b] = [new Date(start), new Date(end)];
    if (b.getTime() - a.getTime() < 60_000) return moment(start);
    if (a.toDateString() !== b.toDateString()) return `${moment(start)} – ${moment(end)}`;
    return `${moment(start)} – ${b.toLocaleTimeString("en-US", { hour: "numeric", minute: "2-digit" })}`;
}

export const count = (n: number, word: string) => `${n.toLocaleString("en-US")} ${word}${n === 1 ? "" : "s"}`;
