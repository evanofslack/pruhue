"use client";

import { useState } from "react";
import Link from "next/link";
import { ActionIcon, Drawer, Popover, Tooltip } from "@mantine/core";
import { useMediaQuery } from "@mantine/hooks";
import { IconBell } from "@tabler/icons-react";
import type { ActivityItem, ActivityResponse } from "@/interfaces/api";
import { api, useApi, useOnSightingsChanged } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { usePrudle } from "@/lib/blackout";
import { shortDate } from "@/lib/format";
import { Glyph, useKinds } from "./Reactions";

// Activity is the header's bell, signed in only: reactions and replies on your
// nights, and replies after yours under someone else's, newest first. A dot
// says something came since you last looked; opening it marks them seen (they
// stay marked new until it closes). Each opens the night at that sighting.
export function Activity() {
    const { me } = useAuth();
    if (!me) return null;
    return <Bell />;
}

function Bell() {
    const { data, reload } = useApi<ActivityResponse>("/me/activity", 2 * 60_000);
    useOnSightingsChanged(reload);
    const [open, setOpen] = useState(false);
    const phone = useMediaQuery("(max-width: 40em)");
    const unread = data?.unread ?? 0;

    const toggle = (o: boolean) => {
        setOpen(o);
        if (o && unread > 0) api<void>("/me/activity/seen", { method: "POST" }).catch(() => {});
        if (!o) reload();
    };
    const label = unread ? `Activity, ${unread} new` : "Activity";
    const list = <List items={data?.items ?? []} onPick={() => toggle(false)} />;
    const bell = (
        <Tooltip label="Activity" disabled={open}>
            <ActionIcon
                variant="subtle"
                color="gray"
                size="xl"
                radius="md"
                aria-label={label}
                onClick={() => toggle(!open)}
                className="relative"
            >
                <IconBell size={22} />
                {unread > 0 && (
                    <span
                        data-unread
                        className="absolute top-2 right-2 h-2.5 w-2.5 rounded-full bg-accent ring-2 ring-panel"
                        aria-hidden
                    />
                )}
            </ActionIcon>
        </Tooltip>
    );
    if (phone) {
        return (
            <>
                {bell}
                <Drawer
                    opened={open}
                    onClose={() => toggle(false)}
                    position="right"
                    title="Activity"
                    classNames={{ title: "text-xl font-bold" }}
                >
                    {list}
                </Drawer>
            </>
        );
    }
    return (
        <Popover opened={open} onChange={toggle} position="bottom-end" width={380} shadow="md">
            <Popover.Target>{bell}</Popover.Target>
            <Popover.Dropdown className="max-h-[70vh] overflow-y-auto">
                <h2 className="mb-2 text-xl font-bold">Activity</h2>
                {list}
            </Popover.Dropdown>
        </Popover>
    );
}

function List({ items, onPick }: { items: ActivityItem[]; onPick: () => void }) {
    if (items.length === 0) {
        return (
            <p className="py-2 text-lg text-muted">
                Nothing yet. Reactions and replies to your nights, and replies that tag you, show here.
            </p>
        );
    }
    return (
        <ul aria-label="Activity" className="-mx-2 flex flex-col">
            {items.map((x, i) => (
                <li key={`${x.kind}-${x.at}-${i}`}>
                    <Link
                        href={`/night?d=${x.date}#s-${x.owner_id}`}
                        onClick={onPick}
                        className={`flex min-h-11 flex-col gap-0.5 rounded-md px-2 py-2 transition-colors hover:bg-raised ${
                            x.unread ? "bg-raised" : ""
                        }`}
                    >
                        <Line item={x} />
                    </Link>
                </li>
            ))}
        </ul>
    );
}

function Line({ item: x }: { item: ActivityItem }) {
    const kinds = useKinds();
    const { hidden } = usePrudle();
    const night = shortDate(x.date);
    const { me } = useAuth();
    // a mention can be on anyone's night: yours, the writer's, or a third person's
    const whose =
        x.owner_id === me?.id
            ? `your ${night}`
            : x.owner_id === x.by_id
              ? `their ${night}`
              : `${x.owner_name}'s ${night}`;
    const kind = kinds.find((k) => k.key === x.emoji);
    return (
        <>
            <span className="flex flex-wrap items-center gap-x-1.5">
                {x.unread && <span className="h-2 w-2 shrink-0 rounded-full bg-accent" aria-label="new" />}
                <span className="font-bold">{x.by_name}</span>
                {x.kind === "reaction" ? (
                    <>
                        <span className="sr-only">reacted</span>
                        {kind && <Glyph kind={kind} hidden={hidden(x.date) && !kind.emoji} />} on {whose}
                    </>
                ) : x.kind === "mention" ? (
                    <>mentioned you on {whose}</>
                ) : (
                    <>replied on {whose}</>
                )}
            </span>
            {x.body && <span className="line-clamp-2 text-muted">&ldquo;{x.body}&rdquo;</span>}
        </>
    );
}
