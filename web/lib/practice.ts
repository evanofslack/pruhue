"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import type {
    PracticeGameBody,
    PracticeNight,
    PracticeRoundCard,
    PracticeSummary,
    PrudleScore,
} from "@/interfaces/api";
import type { ColorKey } from "@/interfaces/schedule";
import { api, json, useApi } from "@/lib/api";
import { useAuth } from "@/lib/auth";
import { type Game, guess, newGame, score, type Tier } from "@/lib/prudle";

// Practice Prudle is played in rounds of past nights the server built ahead
// (GET /prudle/practice/rounds): the same for everyone, any one can be played.
// The browser grades each game with guess() and keeps it here: the game in
// progress (so a reload doesn't lose it) and finished ones. Signed in, a
// finished game also goes to the server, which replays and scores it; signed
// out, this is all there is, and a sign-in later sends what's here.

// Played is a game as its guesses: each guess's new colors (found ones ride along).
export interface Played {
    date: string;
    guesses: ColorKey[][];
    shown: boolean; // "Show me"
    synced?: boolean; // the server has it
}

export interface Saved {
    games: Record<string, Played>; // finished, by key(round, slot)
    playing?: Played & { round: number; slot: number };
}

export const key = (round: number, slot: number) => `${round}:${slot}`;

// replay is a game from its guesses.
export function replay(answer: ColorKey[], guesses: ColorKey[][]): Game {
    return guesses.reduce(guess, newGame(answer));
}

// scoreOf is a finished game's points on its night.
export function scoreOf(n: PracticeNight, p: Played): PrudleScore {
    const g = replay(n.colors as ColorKey[], p.guesses);
    return score(g.turns, g.won, n.tier as Tier);
}

// v2 held rounds dealt on demand, which are gone; its games mean nothing now.
const STORE = "prulights.practice.v3";

export function load(): Saved {
    try {
        const s = JSON.parse(localStorage.getItem(STORE) ?? "null");
        if (s && s.games && typeof s.games === "object") return { games: s.games, playing: s.playing };
    } catch {}
    return { games: {} };
}

function store(s: Saved) {
    try {
        localStorage.setItem(STORE, JSON.stringify(s));
    } catch {}
}

export const put = (round: number, slot: number, body: PracticeGameBody) =>
    api<PracticeSummary>(`/me/prudle/practice/${round}/${slot}`, { method: "PUT", body: json(body) });

// usePractice is this browser's games, sent to the server once signed in
// (then mine is your rounds there).
export function usePractice() {
    const { me } = useAuth();
    const [saved, setSaved] = useState<Saved>();
    useEffect(() => setSaved(load()), []);
    const update = useCallback(
        (f: (s: Saved) => Saved) =>
            setSaved((s) => {
                if (!s) return s;
                const next = f(s);
                store(next);
                return next;
            }),
        [],
    );
    // signed in: send what this browser played first, then ask the server
    const [synced, setSynced] = useState(false);
    const syncing = useRef(false);
    useEffect(() => {
        if (!me || !saved || syncing.current) return;
        syncing.current = true;
        (async () => {
            const sent: string[] = [];
            for (const [k, p] of Object.entries(saved.games)) {
                if (p.synced) continue;
                const [round, slot] = k.split(":").map(Number);
                // a game the server won't take (a resting night) stays here only
                await put(round, slot, { date: p.date, guesses: p.guesses, shown: p.shown }).catch(() => {});
                sent.push(k);
            }
            if (sent.length)
                update((s) => ({
                    ...s,
                    games: Object.fromEntries(
                        Object.entries(s.games).map(([k, p]) => [
                            k,
                            sent.includes(k) ? { ...p, synced: true } : p,
                        ]),
                    ),
                }));
            setSynced(true);
        })();
    }, [me, saved, update]);
    const mine = useApi<PracticeSummary>(me && synced ? "/me/prudle/practice" : null);
    return { me, saved, update, mine };
}

// played is how many of a round's nights you've played: the server's count
// signed in, this browser's signed out.
export function played(c: PracticeRoundCard, saved: Saved | undefined, signedIn: boolean): number {
    if (signedIn) return c.played;
    return c.nights.filter((n) => saved?.games[key(c.round, n.slot)]?.date === n.date).length;
}

export type Sort = "next" | "easiest" | "newest" | "hardest";

// sortRounds is the list in a sort. "next" (the default): rounds you've
// started, then ones you haven't played, easiest first, then finished ones.
// "easiest" is every round easiest first, played or not.
export function sortRounds(cards: PracticeRoundCard[], n: (c: PracticeRoundCard) => number, sort: Sort) {
    const stage = (c: PracticeRoundCard) => {
        const p = n(c);
        return p > 0 && p < c.nights.length ? 0 : p === 0 ? 1 : 2;
    };
    const out = [...cards];
    if (sort === "newest") return out.sort((a, b) => b.to.localeCompare(a.to));
    if (sort === "hardest") return out.sort((a, b) => b.possible - a.possible || a.round - b.round);
    if (sort === "easiest") return out.sort((a, b) => a.possible - b.possible || a.round - b.round);
    return out.sort((a, b) => stage(a) - stage(b) || a.possible - b.possible || a.round - b.round);
}

// nextRound is the round to play: the first of the default sort you haven't finished.
export function nextRound(cards: PracticeRoundCard[], n: (c: PracticeRoundCard) => number) {
    return sortRounds(cards, n, "next").find((c) => n(c) < c.nights.length);
}
