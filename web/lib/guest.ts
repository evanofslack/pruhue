import type { ColorKey } from "@/interfaces/schedule";

// Tonight's Prudle signed out: the browser grades it (lib/prudle.ts's guess(),
// Go's mirror) on the colors /tonight already shows the public, and keeps it
// here. On sign-in it goes to the server (PUT /me/prudle/{date}) and is
// cleared. "Every night" (off) shows December's colors without playing; it's
// this browser's, dropped on sign-in, where the account's setting takes over.

// Guest is tonight's game as its guesses, like practice's Played.
export interface Guest {
    date: string;
    guesses: ColorKey[][];
    shown: boolean; // "Just show me"
}

const GAME = "prulights.prudle.tonight";
const OFF = "prulights.prudle.off";

// loadGame is the game kept for a night; one from another night is gone.
export function loadGame(date: string): Guest | undefined {
    try {
        const g = JSON.parse(localStorage.getItem(GAME) ?? "null");
        if (g && g.date === date && Array.isArray(g.guesses))
            return { date, guesses: g.guesses, shown: !!g.shown };
    } catch {}
    return undefined;
}

// anyGame is whatever game is kept, for sending on sign-in.
export function anyGame(): Guest | undefined {
    try {
        const g = JSON.parse(localStorage.getItem(GAME) ?? "null");
        if (g && typeof g.date === "string" && Array.isArray(g.guesses)) return { ...g, shown: !!g.shown };
    } catch {}
    return undefined;
}

export function saveGame(g: Guest) {
    try {
        localStorage.setItem(GAME, JSON.stringify(g));
    } catch {}
}

// off is kept as the year of the December it's for, so next December plays again.
export const loadOff = (year: string) => {
    try {
        return localStorage.getItem(OFF) === year;
    } catch {
        return false;
    }
};

export function saveOff(year: string, off: boolean) {
    try {
        if (off) localStorage.setItem(OFF, year);
        else localStorage.removeItem(OFF);
    } catch {}
}

export function clearGuest() {
    try {
        localStorage.removeItem(GAME);
        localStorage.removeItem(OFF);
    } catch {}
}
