"use client";

import { createContext, useCallback, useContext, useEffect, useMemo, useState } from "react";
import type { PrudleGameBody, PrudleSummary, TonightResponse } from "@/interfaces/api";
import type { ColorKey } from "@/interfaces/schedule";
import { ApiError, api, json, useApi, useMeta } from "./api";
import { useAuth } from "./auth";
import { type Guest, anyGame, clearGuest, loadGame, loadOff, saveGame, saveOff } from "./guest";
import { type Game, guess, lost, newGame } from "./prudle";

// The Prudle blackout: in December a night's colors stay hidden until it's
// played. Tonight shows once your game is over (won, lost or "just show me");
// later nights stay hidden until they're tonight. Earlier nights show, played
// or not. Signed in, the server keeps the game and /settings turns Prudle off;
// signed out, the browser plays tonight's game (lib/guest.ts) and "Every night"
// turns it off here, and a sign-in sends the game over. The public api and
// /display still show every color; a frame hides them from its owner the same
// way, on the server (framePrudleHidden).

// GuestPrudle is tonight's game signed out, graded here.
export interface GuestPrudle {
    night: TonightResponse | undefined;
    loading: boolean; // tonight is still on its way
    playable: boolean; // tonight has a Prudle: listed, with a cause and colors
    guesses: ColorKey[][];
    shown: boolean;
    game: Game | undefined;
    over: boolean; // won, lost or shown
    off: boolean; // "Every night": December's colors show without playing
    play: (picks: ColorKey[]) => void;
    show: () => void;
    setOff: (off: boolean) => void;
}

interface Prudle {
    summary: PrudleSummary | undefined;
    tonight: string | undefined;
    // hidden is whether a night's colors are hidden from you right now. While
    // it isn't known yet, December nights are hidden, so nothing flashes.
    hidden: (date: string) => boolean;
    reload: () => void;
    guest: GuestPrudle;
}

const PrudleContext = createContext<Prudle | undefined>(undefined);

export const inSeason = (date: string) => date.slice(5, 7) === "12";

export function PrudleProvider({ children }: { children: React.ReactNode }) {
    const { me } = useAuth();
    const meta = useMeta();
    const [mounted, setMounted] = useState(false);
    useEffect(() => setMounted(true), []);

    // signed in: a game played signed out goes over first, so the summary
    // already counts it (and a fresh board never flashes)
    const [synced, setSynced] = useState(false);
    useEffect(() => {
        if (!me || synced) return;
        const g = anyGame();
        if (!g || (g.guesses.length === 0 && !g.shown)) {
            clearGuest();
            setSynced(true);
            return;
        }
        api(`/me/prudle/${g.date}`, {
            method: "PUT",
            body: json<PrudleGameBody>({ guesses: g.guesses, shown: g.shown }),
        })
            .then(() => clearGuest())
            .catch((e) => {
                if (e instanceof ApiError) clearGuest(); // a night gone by, or nothing to take
            })
            .finally(() => setSynced(true));
    }, [me, synced]);
    const { data, error, reload } = useApi<PrudleSummary>(me && synced ? "/me/prudle" : null, 10 * 60_000);
    const summary = me ? data : undefined;
    const tonight = summary?.tonight ?? meta?.tonight;

    // signed out in December: tonight's night, to play here
    const season = !!meta && inSeason(meta.tonight);
    const night = useApi<TonightResponse>(me === null && season ? "/tonight" : null, 10 * 60_000);
    const [saved, setSaved] = useState<Guest>();
    const [off, setOffState] = useState(false);
    const date = night.data?.date;
    const year = meta?.tonight.slice(0, 4); // the December "Every night" is for
    useEffect(() => {
        if (me !== null || !year) return;
        setOffState(loadOff(year));
        if (date) setSaved(loadGame(date));
    }, [me, date, year]);
    const guest = useMemo<GuestPrudle>(() => {
        const l = night.data?.lighting;
        const answer = (l?.colors ?? []) as ColorKey[];
        const playable = !!l && l.scheduled && !!l.cause && answer.length > 0;
        const guesses = saved?.guesses ?? [];
        const shown = !!saved?.shown;
        const game = playable ? guesses.reduce(guess, newGame(answer)) : undefined;
        const over = !!game && (game.won || lost(game) || shown);
        const put = (g: Guest) => {
            saveGame(g);
            setSaved(g);
        };
        return {
            night: night.data,
            loading: !night.data && !night.error,
            playable,
            guesses,
            shown,
            game,
            over,
            off,
            play: (picks) => date && put({ date, guesses: [...guesses, picks], shown }),
            show: () => date && put({ date, guesses, shown: true }),
            setOff: (o) => {
                if (year) saveOff(year, o);
                setOffState(o);
            },
        };
    }, [night.data, night.error, saved, off, date, year]);

    const hidden = useCallback(
        (d: string) => {
            if (!inSeason(d)) return false;
            if (me === null) {
                if (!mounted || !tonight) return true;
                if (off || d < tonight) return false;
                if (d > tonight) return true;
                if (night.error && !night.data) return false; // never lock the page on a failed load
                return !night.data || (guest.playable && !guest.over);
            }
            if (error && !summary) return false;
            if (me === undefined || !summary || !tonight) return true;
            if (summary.off || d < tonight) return false;
            if (d === tonight) return summary.playable && !summary.done;
            return true;
        },
        [me, summary, error, tonight, mounted, off, guest, night.error, night.data],
    );
    return (
        <PrudleContext.Provider value={{ summary, tonight, hidden, reload, guest }}>
            {children}
        </PrudleContext.Provider>
    );
}

export function usePrudle(): Prudle {
    const p = useContext(PrudleContext);
    if (!p) throw new Error("usePrudle outside PrudleProvider");
    return p;
}

// HIDDEN is a hidden night's crown: one unlit band.
export const UNLIT = "#3b3f4a";
export const HIDDEN = [UNLIT];
export const HIDDEN_NAME = "Colors hidden";
