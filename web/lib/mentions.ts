import type { PersonName } from "@/interfaces/api";

// Mentions in replies. The server keeps one as <@id> in the body and sends
// the names of the ones you see; the box you type in shows @Name.

const TAG = /<@(\d+)>/g;

export type Part = string | { id: number; name?: string };

// parts splits a body into text and mentions (no name: someone you don't see).
export function parts(body: string, mentions: PersonName[] = []): Part[] {
    const out: Part[] = [];
    let last = 0;
    for (const m of body.matchAll(TAG)) {
        if (m.index > last) out.push(body.slice(last, m.index));
        const id = Number(m[1]);
        out.push({ id, name: mentions.find((p) => p.id === id)?.name });
        last = m.index + m[0].length;
    }
    if (last < body.length) out.push(body.slice(last));
    return out;
}

// readable is a body as you'd type it: tags as @Name.
export function readable(body: string, mentions: PersonName[] = []): string {
    return parts(body, mentions)
        .map((p) => (typeof p === "string" ? p : `@${p.name ?? "someone"}`))
        .join("");
}

const escape = (s: string) => s.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

// tagged turns the @Names of these people back into tags, longest name first
// so "@Logan Roy" wins over "@Logan". A name must end at a word's end.
export function tagged(text: string, people: PersonName[]): string {
    if (people.length === 0) return text;
    const ids = new Map(people.map((p) => [p.name.toLowerCase(), p.id]));
    const names = [...ids.keys()].sort((a, b) => b.length - a.length).map(escape);
    const re = new RegExp(`@(${names.join("|")})(?![\\p{L}\\p{N}])`, "giu");
    return text.replace(re, (all, name: string) => {
        const id = ids.get(name.toLowerCase());
        return id ? `<@${id}>` : all;
    });
}

// typing finds an @ being typed just before the caret: what's after it.
export function typing(text: string, caret: number): { at: number; query: string } | undefined {
    const m = /(^|\s)@([^@\n]{0,30})$/.exec(text.slice(0, caret));
    if (!m) return undefined;
    return { at: m.index + m[1].length, query: m[2] };
}

// matching is who a query could mean, names starting with it first.
export function matching(people: PersonName[], query: string, max = 6): PersonName[] {
    const q = query.toLowerCase();
    const hits = people.filter((p) => p.name.toLowerCase().includes(q));
    const starts = (p: PersonName) => (p.name.toLowerCase().startsWith(q) ? 0 : 1);
    return hits.sort((a, b) => starts(a) - starts(b)).slice(0, max);
}
