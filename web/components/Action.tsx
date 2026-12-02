"use client";

import { Tooltip } from "@mantine/core";

// Action is a quiet button for a take-back: the icon and a word on a phone,
// the icon alone with a tooltip on a computer. compact is the icon alone at
// every size, small, for inside a line of text (a reply's Edit and Delete);
// labeled keeps the word on a computer too.
export function Action({
    icon,
    word,
    hint,
    onClick,
    compact = false,
    labeled = false,
}: {
    icon: React.ReactNode;
    word: string;
    hint: string;
    onClick: () => void;
    compact?: boolean;
    labeled?: boolean;
}) {
    return (
        <Tooltip label={hint} withArrow openDelay={200}>
            <button
                type="button"
                aria-label={word}
                onClick={onClick}
                className={`inline-flex items-center justify-center rounded-md text-muted transition-colors hover:bg-raised hover:text-fg ${
                    compact ? "h-8 min-w-8 px-1 align-middle" : "min-h-11 min-w-11 gap-1.5 px-2"
                }`}
            >
                {icon}
                {!compact && <span className={labeled ? "" : "sm:hidden"}>{word}</span>}
            </button>
        </Tooltip>
    );
}
