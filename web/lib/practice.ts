import type { PracticeNight, PrudleScore } from "@/interfaces/api";
import type { ColorKey } from "@/interfaces/schedule";
import { type Game, guess, newGame, score, type Tier } from "@/lib/prudle";

// Practice Prudle (/prudle) is played in rounds the server deals
// (GET /prudle/practice/rounds/{n}): five past nights ramped by size, the same
// for everyone, never a cause this December lists. The browser grades each
// game with guess() and keeps it here: the game in progress (so a reload
// doesn't lose it) and finished ones. Signed in, a finished game also goes
// to the server, which replays and scores it; signed out, this is all there is,
// and a sign-in later sends what's here.

// Played is a game as its guesses: each guess's new colors (found ones ride along).
export interface Played {
    date: string;
    guesses: ColorKey[][];
    shown: boolean; // "Show me"
    synced?: boolean; // the server has it
}

export interface Saved {
    round: number; // the round being played, signed out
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

const STORE = "prulights.practice.v2";

export function load(): Saved {
    const fresh: Saved = { round: 1, games: {} };
    try {
        const s = JSON.parse(localStorage.getItem(STORE) ?? "null");
        if (s && typeof s.round === "number" && s.games && typeof s.games === "object") {
            return { round: s.round, games: s.games, playing: s.playing };
        }
    } catch {}
    return fresh;
}

export function save(s: Saved) {
    try {
        localStorage.setItem(STORE, JSON.stringify(s));
    } catch {}
}
