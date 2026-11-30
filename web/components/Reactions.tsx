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
import { api } from "@/lib/api";
import { usePalette } from "@/lib/palette";
import { UNLIT } from "@/lib/blackout";
import { swatch } from "./Prudle";

// Reactions are the emoji under someone's sighting, like Slack's: a chip per
// emoji with its count (yours filled in), tap to add or take yours back, and
// a button that opens the set (a sheet on a phone). On a night whose colors
// are hidden, color reactions show unlit and can't be picked: they'd give the
// answer away.

let kindsPromise: Promise<ReactionKind[]> | undefined;

function useKinds(): ReactionKind[] {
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

function Glyph({ kind, hidden }: { kind: ReactionKind; hidden?: boolean }) {
    const palette = usePalette();
    if (kind.emoji) {
        return (
            <span className="text-xl leading-none" aria-hidden>
                {kind.emoji}
            </span>
        );
    }
    const c = kind.color ? palette?.get(kind.color) : undefined;
    return (
        <span
            className="h-5 w-5 shrink-0 rounded-sm ring-1 ring-line"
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
    const picker = (
        <div role="group" aria-label="Reactions" className="grid grid-cols-5 gap-2 sm:grid-cols-8">
            {offered.map((k) => {
                const mine = reactions.some((r) => r.emoji === k.key && r.mine);
                return (
                    <button
                        key={k.key}
                        type="button"
                        aria-label={k.name}
                        aria-pressed={mine}
                        disabled={busy}
                        onClick={() => toggle(k.key, !mine)}
                        className={`flex h-12 items-center justify-center rounded-lg transition-colors hover:bg-panel ${
                            mine ? "bg-panel ring-2 ring-accent" : "bg-raised"
                        }`}
                    >
                        <Glyph kind={k} />
                    </button>
                );
            })}
        </div>
    );
    const add = (
        <button
            type="button"
            aria-label="Add a reaction"
            onClick={() => setOpen((o) => !o)}
            className="inline-flex h-11 min-w-11 items-center justify-center rounded-full bg-raised px-3 text-muted transition-colors hover:text-fg"
        >
            <IconMoodPlus size={20} aria-hidden />
        </button>
    );

    return (
        <div className="flex flex-wrap items-center gap-2">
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
                            disabled={busy || (veiled && !r.mine)}
                            onClick={() => toggle(r.emoji, !r.mine)}
                            className={`inline-flex h-11 items-center gap-1.5 rounded-full px-3 transition-colors ${
                                r.mine ? "bg-panel ring-2 ring-accent" : "bg-raised hover:bg-panel"
                            }`}
                        >
                            <Glyph kind={k} hidden={veiled} />
                            <span className="font-bold">{r.count}</span>
                        </button>
                    </Tooltip>
                );
            })}
            {phone ? (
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
