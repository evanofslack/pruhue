"use client";

import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import Link from "next/link";
import { useRouter, useSearchParams } from "next/navigation";
import { Button, Select, Skeleton, Switch, TextInput } from "@mantine/core";
import { IconChevronLeft, IconChevronRight } from "@tabler/icons-react";
import type {
    AuditEvent,
    AuditEvents,
    AuditIP,
    AuditPerson,
    AuditPersonDetail,
    AuditRequest,
    AuditRequests,
    UserInfo,
} from "@/interfaces/api";
import { api, useApi } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { count, eventText, KIND_WORDS, moment, placeName, timeSpan } from "@/lib/audit";
import { usePalette } from "@/lib/palette";
import { Shell } from "@/components/Shell";

// /admin/audit?tab=people|events|requests: who has been here and from where,
// what happened to accounts, and every api request. Everything picked lives in
// the url: user (a person's detail on People, a filter on the others), kind, ip,
// route and status.

const TABS = [
    ["people", "People"],
    ["events", "Events"],
    ["requests", "Requests"],
] as const;

type Params = Record<string, string | undefined>;

const href = (params: Params) => {
    const q = new URLSearchParams();
    for (const [k, v] of Object.entries(params)) if (v) q.set(k, v);
    return `/admin/audit?${q}`;
};

function AuditPage() {
    const q = useSearchParams();
    const tab = TABS.find(([key]) => key === q.get("tab"))?.[0] ?? "people";
    const user = q.get("user") ?? "";
    return (
        <div className="flex flex-col gap-6">
            <div className="flex flex-col gap-1">
                <Link
                    href="/admin"
                    className="inline-flex min-h-11 items-center gap-1 self-start text-muted hover:text-fg"
                >
                    <IconChevronLeft size={18} /> Admin
                </Link>
                <h1 className="text-3xl font-bold">Audit log</h1>
            </div>
            <nav aria-label="Audit log" className="flex gap-1 self-start rounded-lg bg-panel p-1">
                {TABS.map(([key, label]) => (
                    <Link
                        key={key}
                        href={href({ tab: key })}
                        aria-current={tab === key ? "page" : undefined}
                        className={`inline-flex min-h-11 items-center rounded-md px-4 text-base ${
                            tab === key ? "bg-raised font-bold" : "text-muted hover:text-fg"
                        }`}
                    >
                        {label}
                    </Link>
                ))}
            </nav>
            {tab === "people" && (user ? <Person key={user} id={user} /> : <People />)}
            {tab === "events" && <Events />}
            {tab === "requests" && <Requests />}
        </div>
    );
}

function Failed({ error, retry }: { error: Error; retry: () => void }) {
    return (
        <p role="alert" className="text-danger">
            Couldn&apos;t load this ({error.message}).{" "}
            <button type="button" className="underline" onClick={retry}>
                Try again
            </button>
        </p>
    );
}

const list = "flex flex-col divide-y divide-line rounded-xl bg-panel";
const linked = "underline underline-offset-4 hover:text-fg";

// --- people

function People() {
    const { data, error, reload } = useApi<AuditPerson[]>("/admin/audit/people");
    if (error) return <Failed error={error} retry={reload} />;
    if (!data) return <Skeleton height={300} radius="lg" />;
    return (
        <ul className={list} aria-label="People">
            {data.map((p) => (
                <li key={p.id}>
                    <Link
                        href={href({ tab: "people", user: String(p.id) })}
                        className="flex min-h-16 items-center gap-3 px-4 py-3 hover:bg-raised"
                    >
                        <span className="flex min-w-0 flex-1 flex-col lg:grid lg:grid-cols-[1fr_1.5fr_1.2fr_1.2fr_1fr] lg:items-center lg:gap-4">
                            <span className="text-lg font-bold">{p.name}</span>
                            <span>
                                {placeName(p.place) || <span className="text-muted">No place yet</span>}
                            </span>
                            <span className="text-muted">
                                {p.last_seen ? moment(p.last_seen) : "Not in the last 30 days"}
                            </span>
                            <span className="text-muted">{p.device}</span>
                            <span className="text-muted">{count(p.requests, "request")} this week</span>
                        </span>
                        <IconChevronRight size={20} className="shrink-0 text-muted" aria-hidden />
                    </Link>
                </li>
            ))}
        </ul>
    );
}

function Part({ title, note, children }: { title: string; note?: string; children: React.ReactNode }) {
    return (
        <section aria-label={title} className="flex flex-col gap-3">
            <h3 className="text-xl font-bold">{title}</h3>
            {note && <p className="text-muted">{note}</p>}
            {children}
        </section>
    );
}

// Row is a line of a person's detail: what, how much of it, and when last.
function Row({ what, how, when }: { what: React.ReactNode; how: React.ReactNode; when: string }) {
    return (
        <li className="flex flex-col px-4 py-3 lg:grid lg:grid-cols-[1.4fr_1.4fr_1fr] lg:items-baseline lg:gap-4">
            <span className="font-bold break-words">{what}</span>
            <span>{how}</span>
            <span className="text-muted lg:text-right">{when}</span>
        </li>
    );
}

function Person({ id }: { id: string }) {
    const { data, error, reload } = useApi<AuditPersonDetail>(
        `/admin/audit/people/${encodeURIComponent(id)}`,
    );
    if (error) return <Failed error={error} retry={reload} />;
    if (!data) return <Skeleton height={400} radius="lg" />;
    return (
        <div className="flex flex-col gap-8">
            <div className="flex flex-col gap-2">
                <Link
                    href={href({ tab: "people" })}
                    className="inline-flex min-h-11 items-center gap-1 self-start text-muted hover:text-fg"
                >
                    <IconChevronLeft size={18} /> Everyone
                </Link>
                <h2 className="text-2xl font-bold">{data.name}</h2>
                <p className="text-muted">
                    {count(data.requests, "request")} in the last 30 days. Places are a guess from the
                    address: phones, VPNs and iCloud Private Relay move them.
                </p>
                <p className="flex flex-wrap gap-x-6">
                    <Link href={href({ tab: "events", user: id })} className={`py-2 ${linked}`}>
                        Their events
                    </Link>
                    <Link href={href({ tab: "requests", user: id })} className={`py-2 ${linked}`}>
                        Their requests
                    </Link>
                </p>
            </div>
            <Part title="Places">
                {data.places.length === 0 ? (
                    <p className="text-muted">No place known yet.</p>
                ) : (
                    <ul className={list}>
                        {data.places.map((p, i) => (
                            <Row
                                key={i}
                                what={placeName(p)}
                                how={`${count(p.days, "day")}, ${count(p.requests, "request")}`}
                                when={`last ${moment(p.last_seen)}`}
                            />
                        ))}
                    </ul>
                )}
            </Part>
            {data.frames.length > 0 && (
                <Part
                    title="Frames"
                    note="A frame usually stays at home, so its address is a good clue to where that is."
                >
                    {data.frames.map((f) => (
                        <div key={f.id} className="flex flex-col gap-2">
                            <h4 className="text-lg">
                                <span className="font-bold">{f.name || "Frame"}</span>{" "}
                                <span className="text-muted">
                                    #{f.id} · {count(f.requests, "request")}
                                </span>
                            </h4>
                            <Addresses ips={f.ips} />
                        </div>
                    ))}
                </Part>
            )}
            <Part title="Addresses">
                <Addresses ips={data.ips} />
            </Part>
            <Part title="Devices">
                {data.devices.length === 0 ? (
                    <p className="text-muted">None yet.</p>
                ) : (
                    <ul className={list}>
                        {data.devices.map((d) => (
                            <Row
                                key={d.device}
                                what={d.device}
                                how={count(d.requests, "request")}
                                when={`last ${moment(d.last_seen)}`}
                            />
                        ))}
                    </ul>
                )}
            </Part>
            <Part title="Visits">
                {data.visits.length === 0 ? (
                    <p className="text-muted">None yet.</p>
                ) : (
                    <ul className={list}>
                        {data.visits.map((v) => (
                            <Row
                                key={v.start}
                                what={timeSpan(v.start, v.end)}
                                how={[...v.places.map(placeName), ...v.devices].join(" · ")}
                                when={count(v.requests, "request")}
                            />
                        ))}
                    </ul>
                )}
            </Part>
        </div>
    );
}

function Addresses({ ips }: { ips: AuditIP[] }) {
    if (ips.length === 0) return <p className="text-muted">None yet.</p>;
    return (
        <ul className={list}>
            {ips.map((x) => (
                <Row
                    key={x.ip}
                    what={
                        <Link href={href({ tab: "requests", ip: x.ip })} className={`break-all ${linked}`}>
                            {x.ip}
                        </Link>
                    }
                    how={
                        <>
                            {[placeName(x.place), count(x.days, "day")].filter(Boolean).join(" · ")}
                            {x.others.length > 0 && (
                                <span className="block text-muted">
                                    Also{" "}
                                    {x.others.map((o, i) => (
                                        <span key={o.id}>
                                            {i > 0 && ", "}
                                            <Link
                                                href={href({ tab: "people", user: String(o.id) })}
                                                className={linked}
                                            >
                                                {o.name}
                                            </Link>
                                        </span>
                                    ))}
                                </span>
                            )}
                        </>
                    }
                    when={`last ${moment(x.last_seen)}`}
                />
            ))}
        </ul>
    );
}

// --- lists that page backwards

// usePages loads a list's newest page, and older ones after it on more().
function usePages<P extends { more: boolean }, T extends { id: number }>(
    path: string,
    rowsOf: (page: P) => T[],
) {
    const [state, setState] = useState<{ path: string; rows: T[]; more: boolean }>();
    const [error, setError] = useState<Error>();
    const [loading, setLoading] = useState(false);
    const latest = useRef(path);
    latest.current = path;
    const read = useRef(rowsOf);
    const load = useCallback(
        async (after: T[]) => {
            setError(undefined);
            setLoading(true);
            const before = after.length ? `&before=${after[after.length - 1].id}` : "";
            try {
                const page = await api<P>(path + before);
                if (latest.current !== path) return;
                setState({ path, rows: [...after, ...read.current(page)], more: page.more });
            } catch (e) {
                if (latest.current === path) setError(e as Error);
            }
            if (latest.current === path) setLoading(false);
        },
        [path],
    );
    useEffect(() => {
        load([]);
    }, [load]);
    const current = state?.path === path ? state : undefined;
    const rows = current?.rows;
    return { rows, error, loading, more: current?.more ?? false, next: () => load(rows ?? []) };
}

function Older({ list }: { list: { more: boolean; loading: boolean; next: () => void } }) {
    if (!list.more) return null;
    return (
        <Button
            variant="default"
            size="md"
            className="self-center"
            loading={list.loading}
            onClick={list.next}
        >
            Show older
        </Button>
    );
}

// useFilters reads the filters from the url, and changes one of them in place.
function useFilters(tab: string, names: string[]) {
    const router = useRouter();
    const q = useSearchParams();
    const now: Params = Object.fromEntries(names.map((n) => [n, q.get(n) ?? ""]));
    const set = (change: Params) => router.replace(href({ tab, ...now, ...change }), { scroll: false });
    const api = new URLSearchParams();
    for (const n of names) if (now[n]) api.set(n, now[n]);
    return { now, set, query: api.toString() };
}

function PersonFilter({ value, onChange }: { value: string; onChange: (id: string) => void }) {
    const { data } = useApi<UserInfo[]>("/admin/users");
    return (
        <Select
            label="Person"
            placeholder="Everyone"
            data={(data ?? []).map((u) => ({ value: String(u.id), label: u.name }))}
            value={value || null}
            onChange={(v) => onChange(v ?? "")}
            searchable
            clearable
            className="w-full sm:w-56"
        />
    );
}

// TextFilter is a filter you type, used on enter or when you leave it.
function TextFilter({
    label,
    value,
    onChange,
}: {
    label: string;
    value: string;
    onChange: (v: string) => void;
}) {
    const use = (v: string) => v.trim() !== value && onChange(v.trim());
    return (
        <TextInput
            key={value}
            label={label}
            defaultValue={value}
            placeholder="Any"
            onBlur={(e) => use(e.currentTarget.value)}
            onKeyDown={(e) => e.key === "Enter" && use(e.currentTarget.value)}
            className="w-full sm:w-56"
        />
    );
}

function Events() {
    const palette = usePalette();
    const { now, set, query } = useFilters("events", ["user", "kind"]);
    const events = usePages<AuditEvents, AuditEvent>(`/admin/audit/events?${query}`, (p) => p.events);
    return (
        <section aria-label="Events" className="flex flex-col gap-4">
            <div className="flex flex-wrap items-end gap-3">
                <PersonFilter value={now.user ?? ""} onChange={(user) => set({ user })} />
                <Select
                    label="Kind"
                    placeholder="Anything"
                    data={KIND_WORDS.map(([value, label]) => ({ value, label }))}
                    value={now.kind || null}
                    onChange={(kind) => set({ kind: kind ?? "" })}
                    searchable
                    clearable
                    className="w-full sm:w-64"
                />
            </div>
            {events.error && <Failed error={events.error} retry={events.next} />}
            {!events.rows ? (
                !events.error && <Skeleton height={300} radius="lg" />
            ) : events.rows.length === 0 ? (
                <p className="text-muted">Nothing here yet.</p>
            ) : (
                <ul className={list} aria-label="Events">
                    {events.rows.map((e) => (
                        <li
                            key={e.id}
                            className="flex flex-col gap-0.5 px-4 py-3 lg:flex-row lg:items-baseline lg:justify-between lg:gap-6"
                        >
                            <span className="min-w-0 break-words">
                                <span className="font-bold">{eventText(e, palette)}</span>
                                <span className="text-muted" title={e.user_agent}>
                                    {[e.place.city || placeName(e.place), e.device]
                                        .filter(Boolean)
                                        .map((x) => ` · ${x}`)
                                        .join("")}
                                </span>
                            </span>
                            <span className="shrink-0 text-muted">
                                {moment(e.at)}
                                {e.ip && (
                                    <>
                                        {" · "}
                                        <Link
                                            href={href({ tab: "requests", ip: e.ip })}
                                            className={`break-all ${linked}`}
                                        >
                                            {e.ip}
                                        </Link>
                                    </>
                                )}
                            </span>
                        </li>
                    ))}
                </ul>
            )}
            <Older list={events} />
        </section>
    );
}

const COLUMNS =
    "lg:grid lg:grid-cols-[9rem_8rem_minmax(0,1fr)_3.5rem_4.5rem_13rem] lg:items-baseline lg:gap-4";

function Requests() {
    const { now, set, query } = useFilters("requests", ["user", "ip", "route", "status"]);
    const requests = usePages<AuditRequests, AuditRequest>(
        `/admin/audit/requests?${query}`,
        (p) => p.requests,
    );
    return (
        <section aria-label="Requests" className="flex flex-col gap-4">
            <div className="flex flex-wrap items-end gap-3">
                <PersonFilter value={now.user ?? ""} onChange={(user) => set({ user })} />
                <TextFilter label="Address" value={now.ip ?? ""} onChange={(ip) => set({ ip })} />
                <TextFilter label="Route" value={now.route ?? ""} onChange={(route) => set({ route })} />
                <Switch
                    label="Errors only"
                    checked={now.status === "error"}
                    onChange={(e) => set({ status: e.currentTarget.checked ? "error" : "" })}
                    className="py-2"
                />
            </div>
            {requests.error && <Failed error={requests.error} retry={requests.next} />}
            {!requests.rows ? (
                !requests.error && <Skeleton height={300} radius="lg" />
            ) : requests.rows.length === 0 ? (
                <p className="text-muted">Nothing here yet.</p>
            ) : (
                <div className="rounded-xl bg-panel">
                    <div
                        aria-hidden
                        className={`hidden border-b border-line px-4 py-2 text-muted ${COLUMNS}`}
                    >
                        <span>When</span>
                        <span>Who</span>
                        <span>What</span>
                        <span>Status</span>
                        <span>Took</span>
                        <span>From</span>
                    </div>
                    <ul className="flex flex-col divide-y divide-line" aria-label="Requests">
                        {requests.rows.map((r) => (
                            <RequestRow key={r.id} r={r} set={set} />
                        ))}
                    </ul>
                </div>
            )}
            <Older list={requests} />
        </section>
    );
}

// RequestRow is a request: a table's row on a computer, stacked on a phone. Its
// person, route and address filter the list.
function RequestRow({ r, set }: { r: AuditRequest; set: (change: Params) => void }) {
    const gone = r.status === 499; // the browser left before the answer
    return (
        <li className={`flex flex-wrap gap-x-3 gap-y-0.5 px-4 py-3 ${COLUMNS}`}>
            <span className="text-muted">{moment(r.at)}</span>
            <span className="break-words">
                {r.user_id ? (
                    <button type="button" className={linked} onClick={() => set({ user: String(r.user_id) })}>
                        {r.user}
                    </button>
                ) : r.device_id ? (
                    `${r.frame || "Frame"} #${r.device_id}`
                ) : (
                    <span className="text-muted">Signed out</span>
                )}
            </span>
            <button
                type="button"
                title={r.route}
                className={`w-full text-left font-bold break-all ${linked}`}
                onClick={() => set({ route: r.route })}
            >
                {r.method} {(r.path || r.route).replace(/^\/api/, "")}
            </button>
            <span
                className={r.status >= 400 && !gone ? "font-bold text-danger" : ""}
                title={gone ? "The browser left before the answer" : undefined}
            >
                {gone ? "left" : r.status}
            </span>
            <span className="text-muted">{r.dur_ms} ms</span>
            <span className="w-full min-w-0 text-muted" title={r.user_agent}>
                {r.ip && (
                    <button type="button" className={`break-all ${linked}`} onClick={() => set({ ip: r.ip })}>
                        {r.ip}
                    </button>
                )}
                {[placeName(r.place), r.device].filter(Boolean).map((x) => (
                    <span key={x} className="lg:block">
                        <span className="lg:hidden"> · </span>
                        {x}
                    </span>
                ))}
            </span>
        </li>
    );
}

export default function Page() {
    const { me } = useAuth();
    return (
        <Shell wide>
            {me === undefined ? (
                <Skeleton height={400} radius="lg" />
            ) : !me?.is_admin ? (
                <p className="text-lg text-muted">Admins only.</p>
            ) : (
                <Suspense fallback={<Skeleton height={400} radius="lg" />}>
                    <AuditPage />
                </Suspense>
            )}
        </Shell>
    );
}
