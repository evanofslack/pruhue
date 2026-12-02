"use client";

import { useEffect, useState } from "react";
import { Drawer, Popover, Tooltip } from "@mantine/core";
import { useMediaQuery } from "@mantine/hooks";
import { IconMoodPlus } from "@tabler/icons-react";
import type {
    ReactionCount,
    ReactionKind,
    ReactionKinds,
    Sighting,
    SightingReactions,
} from "@/interfaces/api";
import { useAuth } from "@/lib/auth";
import { api } from "@/lib/api";
import { swatch, usePalette } from "@/lib/palette";
import { UNLIT } from "@/lib/blackout";

// Reactions are the emoji under someone's sighting, like Slack's: a chip per
// emoji with its count (yours filled in), tap to add or take yours back, and
// a button that opens the set (a sheet on a phone). On a night whose colors
// are hidden, color reactions show unlit and can't be picked: they'd give the
// answer away.

let kindsPromise: Promise<ReactionKind[]> | undefined;

export function useKinds(): ReactionKind[] {
    const [kinds, setKinds] = useState<ReactionKind[]>([]);
    useEffect(() => {
        kindsPromise ??= api<ReactionKinds>("/reactions")
            .then((k) => k.kinds)
            .catch((e) => {
                kindsPromise = undefined;
                throw e;
            });
        kindsPromise.then(setKinds).catch(() => {});
    }, []);
    return kinds;
}

const isColor = (key: string) => key.startsWith("c:");

export function Glyph({ kind, hidden, big }: { kind: ReactionKind; hidden?: boolean; big?: boolean }) {
    const palette = usePalette();
    if (kind.emoji) {
        return (
            <span className={`leading-none ${big ? "text-[28px]" : "text-base"}`} aria-hidden>
                {kind.emoji}
            </span>
        );
    }
    const c = kind.color ? palette?.get(kind.color) : undefined;
    return (
        <span
            className={`shrink-0 ring-1 ring-line ${big ? "h-8 w-8 rounded-md" : "h-4 w-4 rounded-sm"}`}
            style={{ background: hidden ? UNLIT : c && palette ? swatch(c, palette) : "var(--color-raised)" }}
            aria-hidden
        />
    );
}

export function Reactions({
    sighting,
    hidden,
    onChange,
}: {
    sighting: Sighting;
    hidden?: boolean;
    onChange?: () => void;
}) {
    const kinds = useKinds();
    const { me } = useAuth();
    // private, you can't add to others' nights (they couldn't see it), only take yours back
    const locked = !!me?.private && !sighting.mine;
    const [reactions, setReactions] = useState<ReactionCount[]>(sighting.reactions ?? []);
    const [open, setOpen] = useState(false);
    const [busy, setBusy] = useState(false);
    const phone = useMediaQuery("(max-width: 40em)");
    useEffect(() => setReactions(sighting.reactions ?? []), [sighting.reactions]);

    const byKey = new Map(kinds.map((k) => [k.key, k]));
    const toggle = async (key: string, on: boolean) => {
        setOpen(false);
        setBusy(true);
        try {
            const res = await api<SightingReactions>(
                `/sightings/${sighting.date}/${sighting.user_id}/reactions/${key}`,
                { method: on ? "PUT" : "DELETE" },
            );
            setReactions(res.reactions);
            onChange?.();
        } catch {
            // a failed tap leaves things as they were
        } finally {
            setBusy(false);
        }
    };

    const offered = kinds.filter((k) => !(hidden && isColor(k.key)));
    const cell = (k: ReactionKind) => {
        const mine = reactions.some((r) => r.emoji === k.key && r.mine);
        return (
            <button
                key={k.key}
                type="button"
                aria-label={k.name}
                title={k.name}
                aria-pressed={mine}
                disabled={busy}
                onClick={() => toggle(k.key, !mine)}
                className={`flex h-11 w-11 items-center justify-center rounded-lg transition-transform hover:scale-110 active:scale-95 ${
                    mine ? "bg-accent/10 ring-1 ring-accent/60" : ""
                }`}
            >
                <Glyph kind={k} big />
            </button>
        );
    };
    const colors = offered.filter((k) => isColor(k.key));
    const picker = (
        <div role="group" aria-label="Reactions" className="flex flex-col gap-2">
            {colors.length > 0 && (
                <div className="grid grid-cols-7 justify-items-center gap-1">{colors.map(cell)}</div>
            )}
            {colors.length > 0 && <hr className="border-line" />}
            <div className="grid grid-cols-7 justify-items-center gap-1">
                {offered.filter((k) => !isColor(k.key)).map(cell)}
            </div>
        </div>
    );
    const add = (
        <button
            type="button"
            aria-label="Add a reaction"
            onClick={() => setOpen((o) => !o)}
            className="inline-flex h-9 min-w-9 items-center justify-center rounded-full px-2.5 text-muted ring-1 ring-line transition-colors hover:text-fg"
        >
            <IconMoodPlus size={18} aria-hidden />
        </button>
    );

    return (
        <div className="flex flex-wrap items-center gap-1.5">
            {reactions.map((r) => {
                const k = byKey.get(r.emoji);
                if (!k) return null;
                const veiled = hidden && isColor(r.emoji);
                const label = `${veiled ? "A color" : k.name}: ${r.names.join(", ")}`;
                return (
                    <Tooltip
                        key={r.emoji}
                        label={label}
                        withArrow
                        events={{ hover: true, focus: true, touch: false }}
                    >
                        <button
                            type="button"
                            aria-label={label}
                            aria-pressed={r.mine}
                            disabled={busy || ((veiled || locked) && !r.mine)}
                            onClick={() => toggle(r.emoji, !r.mine)}
                            className={`inline-flex h-9 items-center gap-1 rounded-full px-2.5 transition-colors ${
                                r.mine
                                    ? "bg-accent/10 ring-1 ring-accent/60"
                                    : "ring-1 ring-line hover:ring-muted"
                            }`}
                        >
                            <Glyph kind={k} hidden={veiled} />
                            <span className="text-sm font-bold">{r.count}</span>
                        </button>
                    </Tooltip>
                );
            })}
            {locked ? null : phone ? (
                <>
                    {add}
                    <Drawer
                        opened={open}
                        onClose={() => setOpen(false)}
                        position="bottom"
                        size="auto"
                        styles={{ content: { height: "auto", flex: "0 0 auto" } }}
                        title="React"
                        classNames={{ title: "text-xl font-bold" }}
                    >
                        <div className="pb-4">{picker}</div>
                    </Drawer>
                </>
            ) : (
                <Popover opened={open} onChange={setOpen} position="bottom-start" withArrow shadow="md">
                    <Popover.Target>{add}</Popover.Target>
                    <Popover.Dropdown>{picker}</Popover.Dropdown>
                </Popover>
            )}
        </div>
    );
}
