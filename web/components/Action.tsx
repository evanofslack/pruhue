"use client";

import { Tooltip } from "@mantine/core";

// Action is a quiet button for a take-back: the icon and a word on a phone,
// the icon alone with a tooltip on a computer.
export function Action({
    icon,
    word,
    hint,
    onClick,
}: {
    icon: React.ReactNode;
    word: string;
    hint: string;
    onClick: () => void;
}) {
    return (
        <Tooltip label={hint} withArrow openDelay={200}>
            <button
                type="button"
                aria-label={word}
                onClick={onClick}
                className="inline-flex min-h-11 min-w-11 items-center justify-center gap-1.5 rounded-md px-2 text-muted transition-colors hover:bg-raised hover:text-fg"
            >
                {icon}
                <span className="sm:hidden">{word}</span>
            </button>
        </Tooltip>
    );
}
