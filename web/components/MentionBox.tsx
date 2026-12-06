"use client";

import { useRef, useState } from "react";
import { Combobox, Textarea, useCombobox } from "@mantine/core";
import type { PersonName } from "@/interfaces/api";
import { matching, typing } from "@/lib/mentions";

// MentionBox is a reply's textarea that offers people after an @: the list
// opens above the box (clear of a phone's keyboard), big rows, filtered by
// what's typed after the @. Picking one writes @Name and a space.
export function MentionBox({
    value,
    onChange,
    people,
    max,
    label,
}: {
    value: string;
    onChange: (text: string) => void;
    people: PersonName[];
    max: number;
    label: string;
}) {
    const ref = useRef<HTMLTextAreaElement>(null);
    const combobox = useCombobox({ onDropdownClose: () => combobox.resetSelectedOption() });
    const [at, setAt] = useState<{ at: number; query: string }>();
    const options = at ? matching(people, at.query) : [];

    // look checks for an @ before the caret after each change or caret move
    const look = (el: HTMLTextAreaElement) => {
        const found = typing(el.value, el.selectionStart ?? el.value.length);
        const hits = found ? matching(people, found.query) : [];
        setAt(hits.length > 0 ? found : undefined);
        if (hits.length > 0) {
            combobox.openDropdown();
            combobox.updateSelectedOptionIndex();
            requestAnimationFrame(() => combobox.selectFirstOption());
        } else {
            combobox.closeDropdown();
        }
    };

    const pick = (id: string) => {
        const p = people.find((x) => String(x.id) === id);
        const el = ref.current;
        if (!p || !at || !el) return;
        const caret = el.selectionStart ?? value.length;
        const insert = `@${p.name} `;
        const next = (value.slice(0, at.at) + insert + value.slice(caret)).slice(0, max);
        onChange(next);
        setAt(undefined);
        combobox.closeDropdown();
        const to = Math.min(at.at + insert.length, next.length);
        requestAnimationFrame(() => {
            el.focus();
            el.setSelectionRange(to, to);
        });
    };

    return (
        <Combobox store={combobox} onOptionSubmit={pick} position="top-start" offset={4} keepMounted={false}>
            <Combobox.Target>
                <Textarea
                    ref={ref}
                    aria-label={label}
                    placeholder="Say something nice. Type @ to tag someone"
                    value={value}
                    onChange={(e) => {
                        onChange(e.currentTarget.value.slice(0, max));
                        look(e.currentTarget);
                    }}
                    onClick={(e) => look(e.currentTarget)}
                    onKeyUp={(e) => {
                        if (e.key === "ArrowLeft" || e.key === "ArrowRight") look(e.currentTarget);
                    }}
                    onBlur={() => combobox.closeDropdown()}
                    autosize
                    minRows={2}
                    size="md"
                    autoFocus
                />
            </Combobox.Target>
            <Combobox.Dropdown hidden={options.length === 0} className="min-w-64">
                <Combobox.Options aria-label="People to tag">
                    {options.map((p) => (
                        <Combobox.Option
                            key={p.id}
                            value={String(p.id)}
                            aria-label={`Tag ${p.name}`}
                            className="flex min-h-12 items-center text-lg"
                        >
                            {p.name}
                        </Combobox.Option>
                    ))}
                </Combobox.Options>
            </Combobox.Dropdown>
        </Combobox>
    );
}
