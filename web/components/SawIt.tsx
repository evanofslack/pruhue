"use client";

import { useEffect, useState } from "react";
import Link from "next/link";
import { Button, Rating, Textarea } from "@mantine/core";
import { useMediaQuery } from "@mantine/hooks";
import {
    IconArrowBackUp,
    IconCheck,
    IconEye,
    IconFlag,
    IconPencil,
    IconStarOff,
    IconX,
} from "@tabler/icons-react";
import type { NightSightings, NightStatsResponse, Report, Sighting, SightingRequest } from "@/interfaces/api";
import { api, json, sightingsChanged, useApi } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { usePrudle } from "@/lib/blackout";
import { MyPhoto, Thumb } from "./Photos";
import { ReportModal, useReports } from "./Report";
import { Action } from "./Action";
import { PersonLink } from "./PersonLink";
import { Reactions } from "./Reactions";
import { Replies } from "./Replies";
import { Swatches } from "./Swatches";

// SawIt is the "I saw it" panel under a night: first you (mark it seen, rate
// it, leave a note, say the colors were wrong), then everyone else, one row a
// person with their stars, note and any colors they say it really was.
// Signed out, it shows the anonymous totals.
// signIn false leaves out "Sign in to log" where another prompt already asks.
export function SawIt({
    date,
    tonight,
    signIn = true,
}: {
    date: string;
    tonight?: string;
    signIn?: boolean;
}) {
    const { me } = useAuth();
    if (me === undefined) return null;
    if (me === null) return <PublicTotals date={date} tonight={tonight} signIn={signIn} />;
    return <Members date={date} />;
}

function Stars({ value, size = "sm" }: { value: number; size?: "xs" | "sm" | "md" }) {
    return value > 0 ? (
        <Rating value={value} fractions={2} readOnly size={size} aria-label={`${value} of 5 stars`} />
    ) : null;
}

function PublicTotals({ date, tonight, signIn }: { date: string; tonight?: string; signIn: boolean }) {
    const { data } = useApi<NightStatsResponse>(`/lightings/${date}/stats`);
    const future = tonight !== undefined && date > tonight;
    return (
        <div className="flex flex-col items-center gap-3 text-muted sm:items-start">
            {data && data.seen > 0 && (
                <span className="inline-flex items-center gap-2">
                    <IconEye size={18} aria-hidden /> Seen by {data.seen}
                    {data.rated > 0 && (
                        <>
                            {" · "}
                            <Stars value={Math.round(data.average * 2) / 2} size="sm" />{" "}
                            {data.average.toFixed(1)}
                        </>
                    )}
                </span>
            )}
            {!future && signIn && (
                <Button component={Link} href="/login" variant="default" size="md">
                    Sign in to log
                </Button>
            )}
        </div>
    );
}

// Row is one other person on a night: their sighting, their color report, or both.
interface Row {
    userId: number;
    name: string;
    sighting?: Sighting;
    report?: Report;
}

// OTHERS is how many of everyone else a night shows before "N more people".
const OTHERS = 4;

function Members({ date }: { date: string }) {
    const { data, reload } = useApi<NightSightings>(`/sightings/${date}`);
    const reports = useReports(date);
    const hidden = usePrudle().hidden(date);
    const mine = data?.sightings.find((x) => x.mine);
    const others = data?.sightings.filter((x) => !x.mine) ?? [];
    const [note, setNote] = useState("");
    const [busy, setBusy] = useState(false);
    const [error, setError] = useState<string>();
    const [reporting, setReporting] = useState(false);
    const [confirmUndo, setConfirmUndo] = useState(false);
    // once you've logged, a phone has no room beside your stars: the report
    // actions go at the end of the Undo row there
    const phone = useMediaQuery("(max-width: 40em)");
    // everyone else shows the first few; a link to one of them (#s-{id}) opens them all
    const [allOthers, setAllOthers] = useState(
        () => typeof location !== "undefined" && location.hash.startsWith("#s-"),
    );

    useEffect(() => setNote(mine?.note ?? ""), [mine?.note, date]);

    // a calendar night with your note links here as #note, and the bell to
    // someone's sighting as #s-{user_id}: bring it into view once it's there
    // (too late for the browser to follow the hash itself)
    const loaded = data?.date === date;
    useEffect(() => {
        const id = location.hash.slice(1);
        if (loaded && (id === "note" || id.startsWith("s-"))) {
            document.getElementById(id)?.scrollIntoView({ block: "center" });
        }
    }, [loaded]);

    if (!data || data.date !== date) return null;

    // run does one change, with the panel busy and any error shown
    const run = async (fn: () => Promise<unknown>) => {
        setBusy(true);
        setError(undefined);
        try {
            await fn();
        } catch (e) {
            setError((e as Error).message);
        } finally {
            setBusy(false);
        }
    };
    const changed = () => {
        reload();
        sightingsChanged();
    };
    const save = (change: { rating?: number; note?: string }) =>
        run(async () => {
            await api<Sighting>(`/me/sightings/${date}`, {
                method: "PUT",
                body: json<SightingRequest>({ rating: mine?.rating ?? 0, note: mine?.note ?? "", ...change }),
            });
            changed();
        });
    const remove = () =>
        run(async () => {
            await api<void>(`/me/sightings/${date}`, { method: "DELETE" });
            setNote("");
            changed();
        });

    // everyone else, one row each: what they saw and what they say it was
    const rows = new Map<number, Row>(
        others.map((x) => [x.user_id, { userId: x.user_id, name: x.name, sighting: x }]),
    );
    for (const r of reports?.others ?? []) {
        const row = rows.get(r.user_id);
        if (row) row.report = r;
        else rows.set(r.user_id, { userId: r.user_id, name: r.name, report: r });
    }
    // the first few shown are the ones with something to read: a report, a
    // note, a photo or replies before a bare "saw it" (sort is stable)
    const says = (x: Row) =>
        !!x.report || !!x.sighting?.note || !!x.sighting?.photo || (x.sighting?.comments.length ?? 0) > 0;
    const people = [...rows.values()].sort((a, b) => Number(says(b)) - Number(says(a)));
    const shownPeople = allOthers ? people : people.slice(0, OTHERS);
    const myReport = reports?.mine;
    const canReport = reports?.canReport ?? false;
    // "Colors wrong?" (or Change and Take back once said) sits on your line:
    // beside "I saw it", on "You saw it" once logged, or alone when you can't log
    const reportActions = canReport && (
        <span className="-mx-2 inline-flex flex-wrap items-center">
            {myReport ? (
                <>
                    <Action
                        icon={<IconPencil size={20} />}
                        word="Change"
                        hint="Change the colors you said"
                        onClick={() => setReporting(true)}
                    />
                    <Action
                        icon={<IconX size={20} />}
                        word="Take back"
                        hint="Take back the colors you said"
                        onClick={() => reports && run(reports.withdraw)}
                    />
                </>
            ) : (
                <Action
                    labeled
                    icon={<IconFlag size={20} />}
                    word="Colors wrong?"
                    hint="Say what colors you saw"
                    onClick={() => setReporting(true)}
                />
            )}
        </span>
    );

    return (
        <section aria-label="Sightings" className="flex flex-col gap-3 rounded-xl bg-panel p-4 text-left">
            {data.can_log && !mine && (
                <div className="flex flex-col gap-2 sm:flex-row sm:flex-wrap sm:items-center sm:gap-x-6">
                    <Button
                        size="lg"
                        leftSection={<IconEye size={22} />}
                        loading={busy}
                        onClick={() => save({})}
                        className="w-full sm:w-auto"
                    >
                        I saw it
                    </Button>
                    {reportActions && <span className="self-end sm:self-auto">{reportActions}</span>}
                </div>
            )}
            {!data.can_log && !mine && reportActions}
            {mine && (
                <div id={`s-${mine.user_id}`} className="flex scroll-mt-4 flex-col gap-3">
                    <div className="flex flex-wrap items-center gap-x-4 gap-y-2">
                        <span className="inline-flex shrink-0 items-center gap-1.5 text-lg font-bold text-accent">
                            <IconCheck size={20} /> You saw it
                        </span>
                        {data.can_log ? (
                            <Rating
                                value={mine.rating}
                                onChange={(rating) => save({ rating })}
                                fractions={2}
                                size="xl"
                                aria-label="Your rating"
                                readOnly={busy}
                            />
                        ) : (
                            <Stars value={mine.rating} size="md" />
                        )}
                        {reportActions && !(phone && data.can_log) && (
                            <span className="ml-auto">{reportActions}</span>
                        )}
                    </div>
                    {/* the note is there as soon as you've seen it, rated or not */}
                    {data.can_log && (
                        <div id="note" className="flex scroll-mt-4 flex-col gap-2">
                            <Textarea
                                aria-label="Your note"
                                placeholder="A note about it (optional)"
                                value={note}
                                onChange={(e) => setNote(e.currentTarget.value)}
                                maxLength={280}
                                size="md"
                                autosize
                                minRows={2}
                            />
                            <div className="flex flex-wrap items-center gap-3 empty:hidden">
                                {note.trim() !== (mine.note ?? "") && (
                                    <Button
                                        size="sm"
                                        variant="light"
                                        loading={busy}
                                        onClick={() => save({ note })}
                                    >
                                        Save note
                                    </Button>
                                )}
                                {note.length > 240 && (
                                    <span className="text-sm text-muted">{280 - note.length} left</span>
                                )}
                            </div>
                        </div>
                    )}
                    {!data.can_log && mine.note && (
                        <p id="note" className="scroll-mt-4 text-lg">
                            &ldquo;{mine.note}&rdquo;
                        </p>
                    )}
                    <MyPhoto mine={mine} canAdd={data.can_log} onChange={changed} />
                    <Reactions sighting={mine} hidden={hidden} onChange={reload} />
                    <Replies sighting={mine} onChange={reload} />
                </div>
            )}
            {myReport && (
                <div className="flex flex-col gap-1 text-muted">
                    <span className="flex flex-wrap items-center gap-2">
                        You said <Thinks report={myReport} />
                    </span>
                    {myReport.note && <span>&ldquo;{myReport.note}&rdquo;</span>}
                </div>
            )}
            {confirmUndo && mine && (
                <div role="alert" className="flex flex-col gap-3 rounded-lg bg-raised p-3">
                    <p className="text-lg">Undo this night? It also removes {attachedTo(mine)}.</p>
                    <div className="flex flex-wrap gap-2">
                        <Button
                            variant="default"
                            size="md"
                            onClick={() => {
                                setConfirmUndo(false);
                                remove();
                            }}
                        >
                            Undo anyway
                        </Button>
                        <Button variant="subtle" size="md" onClick={() => setConfirmUndo(false)}>
                            Keep it
                        </Button>
                    </div>
                </div>
            )}
            {/* the take-backs, apart from the stars so a thumb can't hit them by mistake */}
            {data.can_log && mine && (
                <div className="-mx-2 flex flex-wrap items-center gap-x-2">
                    <Action
                        icon={<IconArrowBackUp size={20} />}
                        word="Undo"
                        hint="I didn't see it"
                        onClick={() => (attachedTo(mine) ? setConfirmUndo(true) : remove())}
                    />
                    {mine.rating > 0 && (
                        <Action
                            icon={<IconStarOff size={20} />}
                            word="Clear stars"
                            hint="Clear my stars"
                            onClick={() => save({ rating: 0 })}
                        />
                    )}
                    {reportActions && phone && <span className="ml-auto px-2">{reportActions}</span>}
                </div>
            )}
            {!data.can_log && !mine && !myReport && rows.size === 0 && (
                <p className="text-muted">Nobody logged this night.</p>
            )}
            {error && <p className="text-danger">{error}</p>}
            {rows.size > 0 && (
                <ul className="flex flex-col gap-5 border-t border-line pt-3" aria-label="Everyone else">
                    {shownPeople.map((x) => {
                        const photo = !!x.sighting?.photo;
                        return (
                            <li
                                key={x.userId}
                                id={`s-${x.userId}`}
                                className={`scroll-mt-4 ${
                                    photo
                                        ? "grid gap-x-4 gap-y-2 lg:grid-cols-[14rem_minmax(0,1fr)]"
                                        : "flex flex-col"
                                }`}
                            >
                                {/* a photo: the name, then the photo big, then the rest; on a
                                    computer the photo on the left and the words beside it */}
                                <span className="flex flex-wrap items-center gap-x-2 gap-y-1 lg:col-start-2">
                                    <PersonLink id={x.userId} name={x.name} />
                                    {x.sighting && (
                                        <>
                                            saw it <Stars value={x.sighting.rating} size="sm" />
                                        </>
                                    )}
                                    {x.report && <Thinks report={x.report} />}
                                </span>
                                {photo && x.sighting && (
                                    <span className="lg:col-start-1 lg:row-span-2 lg:row-start-1">
                                        <Thumb
                                            sighting={x.sighting}
                                            covered={hidden}
                                            card={!hidden}
                                            onRemoved={reload}
                                        />
                                    </span>
                                )}
                                <span className="flex min-w-0 flex-col gap-1 lg:col-start-2">
                                    {x.sighting?.note && (
                                        <span className="text-muted">&ldquo;{x.sighting.note}&rdquo;</span>
                                    )}
                                    {x.report?.note && (
                                        <span className="inline-flex items-start gap-1.5 text-muted">
                                            <IconFlag size={16} className="mt-1 shrink-0" aria-hidden />
                                            &ldquo;{x.report.note}&rdquo;
                                        </span>
                                    )}
                                    {x.sighting && (
                                        <>
                                            <Reactions
                                                sighting={x.sighting}
                                                hidden={hidden}
                                                onChange={reload}
                                            />
                                            <Replies sighting={x.sighting} onChange={reload} />
                                        </>
                                    )}
                                </span>
                            </li>
                        );
                    })}
                </ul>
            )}
            {people.length > shownPeople.length && (
                <button
                    type="button"
                    onClick={() => setAllOthers(true)}
                    className="min-h-11 self-start text-muted underline-offset-4 hover:text-fg hover:underline"
                >
                    {people.length - shownPeople.length === 1
                        ? "1 more person"
                        : `${people.length - shownPeople.length} more people`}
                </button>
            )}
            {reports && (
                <ReportModal
                    date={date}
                    mine={myReport}
                    opened={reporting}
                    onClose={() => setReporting(false)}
                    onSent={() => {
                        setReporting(false);
                        reports.reload();
                    }}
                />
            )}
        </section>
    );
}

// Thinks is someone's "Colors wrong?" report, short: a flag and the colors
// they say it was.
// attachedTo says what people put on a sighting ("1 reply and 2 reactions"), which
// goes with it when it's taken back; empty when there's nothing.
function attachedTo(x: Sighting): string {
    const count = (n: number, one: string, many: string) =>
        n === 0 ? "" : n === 1 ? `1 ${one}` : `${n} ${many}`;
    const reactions = (x.reactions ?? []).reduce((sum, r) => sum + r.count, 0);
    return [count((x.comments ?? []).length, "reply", "replies"), count(reactions, "reaction", "reactions")]
        .filter(Boolean)
        .join(" and ");
}

function Thinks({ report }: { report: Report }) {
    return (
        <span className="inline-flex items-center gap-1.5 text-muted">
            <IconFlag size={16} aria-hidden />
            <span className="sr-only">says it was</span>
            <Swatches colors={report.colors} />
        </span>
    );
}
