"use client";

import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useRouter } from "next/navigation";
import { Button, Modal, Rating } from "@mantine/core";
import { IconChevronLeft, IconChevronRight, IconDownload, IconShare2, IconX } from "@tabler/icons-react";
import type {
    ReactionKind,
    WrappedNight,
    WrappedPhoto,
    WrappedPhotos,
    WrappedResponse,
} from "@/interfaces/api";
import type { Color, ColorKey } from "@/interfaces/schedule";
import type {
    Badges,
    Best,
    Colors,
    Hour,
    Interactions,
    Month,
    Nemesis,
    Prudle,
    Wrapped,
} from "@/interfaces/wrapped";
import { monthDayOf, weekday } from "@/lib/format";
import { bandsOf, swatch } from "@/lib/palette";
import { photoURL } from "@/lib/photo";
import { posterOf } from "@/lib/poster";
import {
    BADGES,
    COLOR_NAME,
    badgeName,
    clock,
    compareText,
    factsOf,
    hour12,
    interactionsText,
    nightCountsText,
    nightsText,
    placeText,
    posterFactsOf,
    sidesOf,
    totalOf,
} from "@/lib/wrapped";
import { ColorLamp } from "./Lamp";
import { Glyph, useKinds } from "./Reactions";
import { Tower } from "./Tower";

// Pruhue Wrapped: someone's December as a story, a full screen of the tower with
// the slide's number in its windows and a few words under it. Tap (the left
// third goes back), swipe, the arrow keys or the buttons move through it.
//
// Every slide has to fit a phone without scrolling: 390 × 660, and a small one's
// 375 × 550. The words are a sheet at the bottom, as tall as they need; the tower
// has the rest, slid up so its sign stays in view (.story in index.css).

type Palette = Map<ColorKey, Color>;

interface Slide {
    key: string;
    sign: string;
    bands: string[]; // the crown
    // a slide that keeps something back: the crown until then, and when (ms)
    tells?: { bands: string[]; after: number };
    body: React.ReactNode;
}

// how far apart things light up on a slide (ms), and the most lamps for a nemesis
const STEP = 60;
const LAMPS = 24;

// lit is one of a row of things that light up one by one (.lights in index.css);
// all at once with reduced motion.
const lit = (i: number, step = STEP) => ({ animationDelay: `${300 + i * step}ms` });

// the crown before the story has a color: Wrapped's own violet
const VIOLET = ["#7950f2"];

function slidesOf(
    { name, wrapped: w, best_night, photos, everyone, seen_night }: WrappedResponse,
    palette: Palette,
    kinds: ReactionKind[],
    broken: ReadonlySet<string>,
    start: () => void,
    open: (photo: WrappedPhoto) => void,
): Slide[] {
    const top = w.colors ? bandsOf([w.colors.top], palette) : VIOLET;
    const out: Slide[] = [
        {
            key: "cover",
            sign: "PRU",
            bands: VIOLET,
            body: <CoverSlide name={name} year={w.year} start={start} />,
        },
    ];
    if (w.month)
        out.push({
            key: "month",
            sign: String(w.month.seen),
            bands: VIOLET,
            body: <MonthSlide month={w.month} palette={palette} />,
        });
    if (w.colors) {
        const { top: key, all } = w.colors;
        const caught = w.month?.nights.filter((n) => n.seen && n.colors.includes(key)) ?? [];
        out.push({
            key: "color",
            sign: String(w.colors.nights),
            bands: top,
            body: <TopColorSlide colors={w.colors} first={caught[0]?.date} palette={palette} />,
        });
        if (all.length > 1)
            out.push({
                key: "colors",
                sign: String(all.length),
                bands: top,
                body: <ColorsSlide colors={w.colors} palette={palette} />,
            });
    }
    if (w.best)
        out.push({
            key: "best",
            sign: String(w.best.rating || Number(w.best.date.slice(8))),
            bands: top,
            body: <BestSlide best={w.best} night={best_night} open={open} />,
        });
    if (photos)
        out.push({
            key: "photos",
            sign: String(photos.count),
            bands: top,
            body: (
                <PhotosSlide
                    photos={photos}
                    broken={broken}
                    open={open}
                    title={`You took ${photos.count} photos`}
                />
            ),
        });
    if (w.hour)
        out.push({
            key: "hour",
            sign: `${hour12(w.hour.hour)}${w.hour.hour < 12 ? "AM" : "PM"}`,
            bands: top,
            body: <HourSlide hour={w.hour} />,
        });
    if (w.prudle) {
        const p = w.prudle;
        out.push({
            key: "prudle",
            sign: p.place ? ["1ST", "2ND", "3RD"][p.place.rank - 1] : String(p.points || p.games),
            bands: top,
            body: <PrudleSlide prudle={p} palette={palette} />,
        });
        if (p.nemesis)
            out.push({
                key: "nemesis",
                sign: String(p.nemesis.times),
                bands: bandsOf([p.nemesis.color], palette),
                tells: { bands: top, after: 700 + STEP * Math.min(p.nemesis.times, LAMPS) },
                body: <NemesisSlide nemesis={p.nemesis} palette={palette} />,
            });
    }
    if (w.badges.earned.length)
        out.push({
            key: "badges",
            sign: String(w.badges.earned.length),
            bands: top,
            body: <BadgesSlide badges={w.badges} best={w.summary.best_badge} />,
        });
    if (w.interactions)
        out.push({
            key: "interactions",
            sign: String(totalOf(w.interactions)),
            bands: top,
            body: <InteractionsSlide interactions={w.interactions} />,
        });
    if (everyone)
        out.push({
            key: "everyone",
            sign: String(everyone.count),
            bands: top,
            body: (
                <PhotosSlide
                    photos={everyone}
                    broken={broken}
                    open={open}
                    title={`31 Nights, ${everyone.count} photos`}
                    line="from everyone you watched with"
                />
            ),
        });
    if (seen_night)
        out.push({
            key: "seen",
            sign: String(seen_night.people),
            bands: bandsOf(seen_night.colors, palette),
            body: <SeenNightSlide night={seen_night} kinds={kinds} broken={broken} open={open} />,
        });
    out.push({
        key: "summary",
        sign: String(w.year),
        bands: w.summary.colors.length ? bandsOf(w.summary.colors, palette) : VIOLET,
        body: <SummarySlide name={name} wrapped={w} palette={palette} />,
    });
    return out;
}

export function Story({ data, palette }: { data: WrappedResponse; palette: Palette }) {
    const [at, setAt] = useState(0);
    const broken = useThumbs(data);
    const kinds = useKinds();
    // the picture open over the story
    const [photo, setPhoto] = useState<WrappedPhoto>();
    const slides = useMemo(
        () => slidesOf(data, palette, kinds, broken, () => setAt(1), setPhoto),
        [data, palette, kinds, broken],
    );
    const router = useRouter();
    const last = slides.length - 1;
    const move = useCallback((by: number) => setAt((i) => Math.max(0, Math.min(last, i + by))), [last]);
    const close = useCallback(() => router.push("/"), [router]);

    // while a picture is open the keys are its own, and the story stays put
    useEffect(() => {
        const onKey = (e: KeyboardEvent) => {
            if (e.altKey || e.ctrlKey || e.metaKey) return;
            if (photo) {
                if (e.key === "Escape") setPhoto(undefined);
                return;
            }
            if (e.key === "ArrowRight") move(1);
            else if (e.key === "ArrowLeft") move(-1);
            else if (e.key === "Escape") close();
        };
        window.addEventListener("keydown", onKey);
        return () => window.removeEventListener("keydown", onKey);
    }, [move, close, photo]);

    // a tap moves on, or back on the left third; a swipe goes the way it drags
    const from = useRef<{ x: number; y: number }>(undefined);
    const swiped = useRef(false);
    const onTap = (e: React.MouseEvent<HTMLElement>) => {
        if (swiped.current || (e.target as Element).closest("button, a")) return;
        const box = e.currentTarget.getBoundingClientRect();
        move(e.clientX - box.left < box.width / 3 ? -1 : 1);
    };

    const s = slides[at];
    // what a slide keeps back is told after a moment, or right away with reduced motion
    const [told, setTold] = useState<string>();
    const { key, tells } = s;
    const wait = tells?.after;
    useEffect(() => {
        setTold(undefined);
        if (wait === undefined) return;
        const still = window.matchMedia("(prefers-reduced-motion: reduce)").matches;
        const t = setTimeout(() => setTold(key), still ? 0 : wait);
        return () => clearTimeout(t);
    }, [key, wait]);
    const waiting = !!tells && told !== key;
    const quiet = "inline-flex min-h-12 items-center gap-1 rounded-md px-3 text-lg text-muted hover:text-fg";
    // over the night sky, in either look
    const corner =
        "absolute top-3 z-10 flex min-h-11 min-w-11 items-center justify-center px-3 text-white/80";
    return (
        <main className="fixed inset-0 flex items-center justify-center bg-surface">
            <section
                aria-label={`Your ${data.wrapped.year} Pruhue Wrapped, ${at + 1} of ${slides.length}`}
                className="story"
                data-slide={s.key}
                data-waiting={waiting || undefined}
                onClick={onTap}
                onTouchStart={(e) => {
                    swiped.current = false;
                    from.current =
                        e.touches.length === 1
                            ? { x: e.touches[0].clientX, y: e.touches[0].clientY }
                            : undefined;
                }}
                onTouchEnd={(e) => {
                    if (!from.current) return;
                    const dx = e.changedTouches[0].clientX - from.current.x;
                    const dy = e.changedTouches[0].clientY - from.current.y;
                    if (Math.abs(dx) < 40 || Math.abs(dx) < Math.abs(dy)) return;
                    swiped.current = true;
                    move(dx < 0 ? 1 : -1);
                }}
            >
                <div className="story-tower">
                    <div className="story-view">
                        <Tower
                            bands={waiting ? tells.bands : s.bands}
                            night={`${data.wrapped.year}-12-16`}
                            sign={s.sign}
                            title={`The Prudential Tower, its windows spelling ${s.sign}`}
                            className="story-art"
                        />
                    </div>
                    <div aria-hidden className="absolute inset-x-3 top-2 z-10 flex gap-1">
                        {slides.map((x, i) => (
                            <span
                                key={x.key}
                                className={`h-1 flex-1 rounded-full ${i <= at ? "bg-white/90" : "bg-white/30"}`}
                            />
                        ))}
                    </div>
                    <button type="button" aria-label="Close" onClick={close} className={`${corner} left-1`}>
                        <IconX size={24} />
                    </button>
                    {at < last && (
                        <button
                            type="button"
                            aria-label="Skip to the end"
                            onClick={() => setAt(last)}
                            className={`${corner} right-1 text-base`}
                        >
                            Skip
                        </button>
                    )}
                </div>
                <div className="story-words">
                    <div key={s.key} aria-live="polite" className="story-body">
                        {s.body}
                    </div>
                    <nav
                        aria-label="Slides"
                        className={`shrink-0 items-center justify-between px-2 ${at === 0 ? "hidden" : "flex"}`}
                    >
                        <button type="button" onClick={() => move(-1)} className={quiet}>
                            <IconChevronLeft size={20} aria-hidden /> Back
                        </button>
                        {at < last ? (
                            <button type="button" onClick={() => move(1)} className={quiet}>
                                Next <IconChevronRight size={20} aria-hidden />
                            </button>
                        ) : (
                            <button type="button" onClick={() => setAt(0)} className={quiet}>
                                Watch again
                            </button>
                        )}
                    </nav>
                </div>
            </section>
            <PhotoViewer photo={photo} onClose={() => setPhoto(undefined)} />
        </main>
    );
}

// useThumbs loads the small pictures (the collages' and the most seen night's) as the story opens, so they're there by
// their slides, and says which ones won't load.
function useThumbs({ photos, everyone, seen_night }: WrappedResponse): ReadonlySet<string> {
    const [broken, setBroken] = useState<ReadonlySet<string>>(new Set());
    useEffect(() => {
        const picks = [...(photos?.picks ?? []), ...(everyone?.picks ?? []), ...(seen_night?.photos ?? [])];
        const all = new Map(picks.map((p) => [p.sha256, p]));
        const images = [...all.values()].map((p) => {
            const img = new Image();
            img.onerror = () => setBroken((b) => new Set(b).add(p.sha256));
            img.src = photoURL(p, "thumb");
            return img;
        });
        return () => images.forEach((img) => (img.onerror = null));
    }, [photos, everyone, seen_night]);
    return broken;
}

// PhotoViewer is one picture as big as fits, never saying whose it is. It's
// rendered outside .story, whose taps and swipes would hear it through the
// portal. Esc is Story's to handle: the modal closing itself first would leave
// the same key press to close the story too.
function PhotoViewer({ photo: p, onClose }: { photo?: WrappedPhoto; onClose: () => void }) {
    return (
        <Modal
            opened={!!p}
            onClose={onClose}
            closeOnEscape={false}
            fullScreen
            title={p && monthDayOf(p.date)}
            closeButtonProps={{ "aria-label": "Close", size: 44, iconSize: 24 }}
            transitionProps={{ duration: 0 }}
        >
            {p && (
                /* eslint-disable-next-line @next/next/no-img-element -- a members-only api image */
                <img
                    src={photoURL(p, "full")}
                    alt={`The Pru on ${monthDayOf(p.date)}`}
                    width={p.width}
                    height={p.height}
                    className="mx-auto h-auto max-h-[calc(100dvh-6rem)] w-auto max-w-full rounded-lg"
                />
            )}
        </Modal>
    );
}

// PhotoButton is a picture on a slide; a tap opens it in the viewer.
function PhotoButton({
    photo: p,
    size,
    open,
    className,
}: {
    photo: WrappedPhoto;
    size: "full" | "thumb";
    open: (photo: WrappedPhoto) => void;
    className: string;
}) {
    return (
        <button
            type="button"
            aria-label={`Photo from ${monthDayOf(p.date)}, larger`}
            onClick={(e) => {
                // Safari doesn't focus a tapped button, and closing returns focus here
                e.currentTarget.focus({ preventScroll: true });
                open(p);
            }}
            className={`story-photo block overflow-hidden ${className}`}
        >
            {/* eslint-disable-next-line @next/next/no-img-element -- a members-only api image */}
            <img
                src={photoURL(p, size)}
                alt=""
                width={p.width}
                height={p.height}
                className="h-full w-full object-cover"
            />
        </button>
    );
}

// The words' sizes: what the slide is about, its one big line (huge when there's
// little else), the rest.
const Label = ({ children }: { children: React.ReactNode }) => (
    <p className="text-lg text-muted">{children}</p>
);
const Huge = ({ children }: { children: React.ReactNode }) => (
    <h1 className="text-4xl leading-tight font-bold text-balance short:text-3xl">{children}</h1>
);
const Big = ({ children }: { children: React.ReactNode }) => (
    <h1 className="text-3xl leading-tight font-bold text-balance short:text-2xl">{children}</h1>
);
const Line = ({ children }: { children: React.ReactNode }) => (
    <p className="text-lg leading-snug text-balance">{children}</p>
);

const fillOf = (key: ColorKey, palette: Palette) => {
    const c = palette.get(key);
    return c ? swatch(c, palette) : "var(--color-raised)";
};

const labelOf = (key: ColorKey, palette: Palette) => palette.get(key)?.label ?? key;

function CoverSlide({ name, year, start }: { name: string; year: number; start: () => void }) {
    return (
        <>
            <Label>Pruhue Wrapped {year}</Label>
            <h1 className="max-w-full text-4xl leading-tight font-bold short:text-3xl">
                <span className="block truncate">{name},</span> your 31 Nights
            </h1>
            <Button size="lg" fullWidth onClick={start} className="my-3 shrink-0 short:my-1">
                Tap to start
            </Button>
        </>
    );
}

// MonthSlide is the nights you saw, each a small window in its colors.
function MonthSlide({ month: m, palette }: { month: Month; palette: Palette }) {
    return (
        <>
            <Big>
                You saw the Pru {m.seen} of {m.of} nights
            </Big>
            <div
                role="img"
                aria-label={`${m.seen} of ${m.of} nights seen`}
                className="grid w-full auto-rows-[2.25rem] grid-cols-8 gap-1.5 short:auto-rows-[1.5rem]"
            >
                {m.nights.map((n, i) => (
                    <span
                        key={n.date}
                        className={`overflow-hidden rounded-sm ring-1 ring-line ${n.seen ? "" : "opacity-70"}`}
                    >
                        {n.seen && (
                            <span className="lights flex h-full" style={lit(i, 40)}>
                                {n.colors.map((k, j) => (
                                    <span
                                        key={j}
                                        className="flex-1"
                                        style={{ background: fillOf(k, palette) }}
                                    />
                                ))}
                            </span>
                        )}
                    </span>
                ))}
            </div>
            {m.compare && <Line>{compareText(m.compare)}</Line>}
            {m.streak > 1 && m.compare?.stat !== "streak" && (
                <Label>Your best streak: {nightsText(m.streak)} in a row</Label>
            )}
        </>
    );
}

// PrudleSlide is your season: points and place, and every game as a column of
// lamps, the colors that were on at the bottom.
function PrudleSlide({ prudle: p, palette }: { prudle: Prudle; palette: Palette }) {
    const most = Math.max(1, ...p.nights.map((n) => n.lamps.length));
    // 31 columns across a phone, and the tallest at most 100px
    const size = Math.max(6, Math.min(10, Math.floor(100 / most) - 1));
    const record =
        p.wins > 0 ? `Won\u00a0${p.wins}\u00a0of\u00a0${p.games}` : `Played ${nightsText(p.games)}`;
    return (
        <>
            <Label>Your December in Prudle</Label>
            <Big>
                {p.place
                    ? placeText(p.place)
                    : p.points > 0
                      ? `${p.points} points`
                      : `${nightsText(p.games)} of Prudle`}
            </Big>
            <Line>
                {p.place && p.points > 0 ? `${p.points} points · ` : ""}
                {record}
                {p.called_its > 0 && (
                    <>
                        {" · "}
                        <span className="font-bold whitespace-nowrap text-close">
                            ★ Called it{p.called_its > 1 ? ` ×${p.called_its}` : ""}
                        </span>
                    </>
                )}
            </Line>
            <div
                role="img"
                aria-label={`Your guesses over ${nightsText(p.games)}`}
                className="flex w-full items-end justify-center gap-px"
            >
                {p.nights.map((n) => (
                    <span key={n.date} className="flex max-w-3 flex-1 flex-col-reverse items-center gap-px">
                        {n.lamps.map((l) => (
                            <ColorLamp key={l.key} pick={l} palette={palette} size={size} />
                        ))}
                    </span>
                ))}
            </div>
            {p.compare && <Line>{compareText(p.compare)}</Line>}
        </>
    );
}

// NemesisSlide says how often before which color: its name, the lamps' color and
// the crown's come after the lamps are counted out (Slide.tells).
function NemesisSlide({ nemesis: n, palette }: { nemesis: Nemesis; palette: Palette }) {
    return (
        <>
            <Label>Your Prudle nemesis</Label>
            <Line>
                You guessed it {n.never ? "" : "wrong "}
                {n.times} times.{n.never && " It was never there."}
            </Line>
            <div aria-hidden className="told-color flex flex-wrap justify-center gap-2 py-1">
                {Array.from({ length: Math.min(n.times, LAMPS) }, (_, i) => (
                    <span key={i} className="lights flex" style={lit(i)}>
                        <ColorLamp pick={{ key: n.color, mark: "miss" }} palette={palette} size={26} />
                    </span>
                ))}
            </div>
            <div className="told">
                <Huge>{labelOf(n.color, palette)}</Huge>
            </div>
        </>
    );
}

// TopColorSlide is the one color you saw most, and nothing else.
function TopColorSlide({ colors: c, first, palette }: { colors: Colors; first?: string; palette: Palette }) {
    const label = labelOf(c.top, palette);
    return (
        <>
            <Label>Your most seen color is {label}</Label>
            <Huge>{COLOR_NAME[c.top] ?? label}</Huge>
            <Line>
                {c.nights === 1
                    ? first
                        ? `You caught it on ${monthDayOf(first)}.`
                        : "You caught it once."
                    : c.nights === c.of
                      ? `You saw it all ${c.of} nights it was on.`
                      : 2 * c.nights > c.of
                        ? `You saw it ${c.nights} of the ${c.of} nights it was on.`
                        : `You saw it ${nightsText(c.nights)}.`}
            </Line>
        </>
    );
}

// ColorsSlide is every color you saw, most seen first, and the one few others did.
function ColorsSlide({ colors: c, palette }: { colors: Colors; palette: Palette }) {
    const rare = c.rarest;
    return (
        <>
            <Big>You saw {c.all.length} colors</Big>
            <ul className="flex w-full flex-wrap justify-center gap-x-1 gap-y-2.5 short:gap-y-1.5">
                {c.all.map((k, i) => (
                    <li
                        key={k}
                        className="lights flex w-[19%] flex-col items-center gap-1"
                        style={lit(i, 90)}
                        data-color={k}
                    >
                        <span
                            aria-hidden
                            className={`h-10 w-12 rounded-md ring-1 ring-line short:h-7 ${rare?.color === k ? "outline-3 outline-offset-2 outline-accent" : ""}`}
                            style={{ background: fillOf(k, palette) }}
                        />
                        <span className="text-base leading-tight short:text-sm">{labelOf(k, palette)}</span>
                    </li>
                ))}
            </ul>
            {rare && (
                <Line>
                    <span className="font-bold">Rarest catch: {labelOf(rare.color, palette)}.</span>{" "}
                    {rare.people === 1 ? "Only you saw it." : `Only ${rare.people} people saw it.`}
                </Line>
            )}
        </>
    );
}

const CRITIC = {
    generous: "The most generous rater of anyone.",
    tough: "The toughest rater of anyone. High standards.",
};

// BestSlide is your top night as it is now: a photo or note you took back is gone.
function BestSlide({
    best: b,
    night,
    open,
}: {
    best: Best;
    night?: WrappedResponse["best_night"];
    open: (photo: WrappedPhoto) => void;
}) {
    const photo = night?.photo;
    return (
        <>
            <div className={`flex w-full items-center gap-4 ${photo ? "text-left" : "justify-center"}`}>
                {photo && (
                    <PhotoButton
                        photo={{ ...photo, date: b.date }}
                        size="full"
                        open={open}
                        className="aspect-[3/4] w-32 shrink-0 rounded-lg border border-line sideways:w-20"
                    />
                )}
                <div className={`flex min-w-0 flex-col gap-1.5 ${photo ? "items-start" : "items-center"}`}>
                    <Label>{b.rating > 0 ? "Your top rated night" : "A night to remember"}</Label>
                    <Big>{monthDayOf(b.date)}</Big>
                    {b.rating > 0 && (
                        <Rating
                            value={b.rating}
                            fractions={2}
                            readOnly
                            size="lg"
                            aria-label={`${b.rating} stars`}
                        />
                    )}
                    <p className="line-clamp-2 text-lg leading-snug">
                        {b.cause ? `for ${b.cause}` : weekday(b.date)}
                    </p>
                </div>
            </div>
            {night?.note && (
                <p className="story-note text-lg leading-snug italic">&ldquo;{night.note}&rdquo;</p>
            )}
            {b.critic && <Label>{CRITIC[b.critic]}</Label>}
        </>
    );
}

// how many pictures go in a row, upright and on its side
const acrossOf = (n: number) => (n > 12 ? [6, 8] : n > 6 || n === 4 ? [4, 6] : n > 3 ? [3, 6] : [3, 3]);

// PhotosSlide is a collage, yours or everyone's, nobody named: a tap on a picture
// opens it, one beside them moves on. .story-photos (index.css) keeps it to what a phone has room for.
function PhotosSlide({
    photos,
    broken,
    open,
    title,
    line,
}: {
    photos: WrappedPhotos;
    broken: ReadonlySet<string>;
    open: (photo: WrappedPhoto) => void;
    title: string;
    line?: string;
}) {
    const picks = photos.picks.filter((p) => !broken.has(p.sha256));
    return (
        <>
            <Big>{title}</Big>
            {line && <Label>{line}</Label>}
            <Tiles picks={picks} across={acrossOf(picks.length)} open={open} />
        </>
    );
}

// Tiles are pictures as squares that open, so many to a row upright and sideways.
function Tiles({
    picks,
    across: [cols, side],
    open,
    className = "",
}: {
    picks: WrappedPhoto[];
    across: number[];
    open: (photo: WrappedPhoto) => void;
    className?: string;
}) {
    if (!picks.length) return null;
    const style = {
        "--cols": cols,
        "--rows": Math.ceil(picks.length / cols),
        "--side-cols": side,
        "--side-rows": Math.ceil(picks.length / side),
    } as React.CSSProperties;
    return (
        <ul className={`story-photos ${className}`} style={style}>
            {picks.map((p, i) => (
                <li key={p.sha256} className="lights" style={lit(i)}>
                    <PhotoButton
                        photo={p}
                        size="thumb"
                        open={open}
                        className="h-full w-full rounded-sm bg-raised ring-1 ring-line"
                    />
                </li>
            ))}
        </ul>
    );
}

// SeenNightSlide is the night the most people saw and what happened on it:
// counts, nobody named. What they wrote is on the night's page, under their names.
function SeenNightSlide({
    night: n,
    kinds,
    broken,
    open,
}: {
    night: WrappedNight;
    kinds: ReactionKind[];
    broken: ReadonlySet<string>;
    open: (photo: WrappedPhoto) => void;
}) {
    const picks = n.photos.filter((p) => !broken.has(p.sha256));
    const chips = n.reactions.flatMap((r) => {
        const kind = kinds.find((k) => k.key === r.key);
        return kind ? [{ kind, count: r.count }] : [];
    });
    const said = nightCountsText(n.notes, n.replies);
    return (
        <>
            <Label>The most seen night</Label>
            <Big>{monthDayOf(n.date)}</Big>
            {n.cause && (
                <p className="line-clamp-2 text-lg leading-snug text-balance short:text-base">
                    for {n.cause}
                </p>
            )}
            <Line>
                <span className="font-bold">{n.people} people saw it</span>
                {n.average > 0 && (
                    <span className="whitespace-nowrap"> · ★ {n.average.toFixed(1)} average</span>
                )}
            </Line>
            <Tiles picks={picks} across={[picks.length, picks.length]} open={open} className="story-row" />
            {chips.length > 0 && (
                <ul aria-label="Reactions" className="flex w-full flex-wrap justify-center gap-x-2.5 gap-y-1">
                    {chips.map(({ kind, count }) => (
                        <li
                            key={kind.key}
                            aria-label={`${kind.name}: ${count}`}
                            className="flex items-center gap-1"
                        >
                            <Glyph kind={kind} />
                            <span className="text-base font-bold">{count}</span>
                        </li>
                    ))}
                </ul>
            )}
            {said && <Label>{said}</Label>}
        </>
    );
}

// the strip runs from 4pm to midnight, in minutes from noon, a stack of dots
// for each half hour, two to a row
const FROM = 240;
const TO = 720;
const HALVES = (TO - FROM) / 30;

function HourSlide({ hour: h }: { hour: Hour }) {
    const stacks = Array.from({ length: HALVES }, () => 0);
    for (const m of h.minutes) stacks[Math.max(0, Math.min(HALVES - 1, Math.floor((m - FROM) / 30)))]++;
    const size = Math.min(9, Math.floor(90 / Math.ceil(Math.max(...stacks) / 2)) - 1);
    const n = hour12(h.hour);
    const when = h.hour === 0 ? "midnight" : h.hour < 12 ? `${n}\u00a0a.m.` : `${n}\u00a0o'clock`;
    const lights = ((h.lights_on - FROM) / (TO - FROM)) * 100;
    return (
        <>
            <Big>
                You&apos;re {[8, 11].includes(n) ? "an" : "a"} {when} regular
            </Big>
            <div role="img" aria-label="When you looked, from 4 PM to midnight" className="w-full pt-6">
                <div className="relative flex h-24 items-end border-b-2 border-line">
                    {lights >= 0 && lights < 100 && (
                        <span
                            className="absolute -top-6 bottom-0 border-l-2 border-dashed border-accent pl-2 text-base leading-tight whitespace-nowrap text-muted"
                            style={{ left: `${lights}%` }}
                        >
                            Lights on
                        </span>
                    )}
                    {stacks.map((count, i) => (
                        <span key={i} className="z-10 flex flex-1 justify-center pb-1">
                            <span className="flex flex-wrap-reverse gap-px" style={{ width: 2 * size + 1 }}>
                                {Array.from({ length: count }, (_, k) => (
                                    <span
                                        key={k}
                                        className="shrink-0 rounded-full bg-fg"
                                        style={{ width: size, height: size }}
                                    />
                                ))}
                            </span>
                        </span>
                    ))}
                </div>
                <div className="flex justify-between pt-1 text-base text-muted">
                    {["4 PM", "6", "8", "10", "12"].map((t) => (
                        <span
                            key={t}
                            className="flex w-0 justify-center whitespace-nowrap first:justify-start last:justify-end"
                        >
                            {t}
                        </span>
                    ))}
                </div>
            </div>
            <Line>
                Earliest {clock(h.earliest)}, latest {clock(h.latest)}
            </Line>
        </>
    );
}

// BadgesSlide is the whole set as windows: the ones you earned are lit with
// their names, the rest dark. Tap a lit one for why, or point at it with a mouse;
// your best is picked first.
function BadgesSlide({ badges: b, best }: { badges: Badges; best: string }) {
    const earned = new Map(b.earned.map((x) => [x.key, x.count]));
    const [picked, setPicked] = useState(best || b.earned[0].key);
    return (
        <>
            <Big>
                You earned {b.earned.length} of {b.total} badges
            </Big>
            <ul className="grid w-[calc(100%+1rem)] grid-cols-4 gap-1 sideways:grid-cols-6">
                {Object.keys(BADGES).map((k, i) =>
                    earned.has(k) ? (
                        <li key={k} className="lights flex" style={lit(i, 40)}>
                            <button
                                type="button"
                                aria-pressed={picked === k}
                                onClick={() => setPicked(k)}
                                onPointerEnter={(e) => e.pointerType === "mouse" && setPicked(k)}
                                onFocus={() => setPicked(k)}
                                className={`badge-lit ${picked === k ? "outline-3 outline-offset-1 outline-accent" : ""}`}
                            >
                                {badgeName(k)}
                            </button>
                        </li>
                    ) : (
                        <li key={k} className="badge-dark">
                            <span className="sr-only">Not earned</span>
                            <span aria-hidden>?</span>
                        </li>
                    ),
                )}
            </ul>
            <p className="min-h-[2lh] text-lg leading-snug text-balance short:text-base">
                <span className="font-bold">{badgeName(picked)}:</span>{" "}
                {BADGES[picked]?.why(earned.get(picked) ?? 0)}
            </p>
        </>
    );
}

// InteractionsSlide is how much you and everyone else talked: counts, nobody named.
function InteractionsSlide({ interactions: i }: { interactions: Interactions }) {
    return (
        <>
            <Big>You had {interactionsText(totalOf(i))}</Big>
            <dl className="flex w-full justify-around gap-3 py-1">
                {sidesOf(i).map((side) => (
                    <div key={side.title} className="flex min-w-0 flex-col gap-1">
                        <dt className="text-lg text-muted">{side.title}</dt>
                        {side.lines.map((line) => (
                            <dd key={line} className="text-xl leading-snug font-bold">
                                {line}
                            </dd>
                        ))}
                    </div>
                ))}
            </dl>
            {i.compare && <Line>{compareText(i.compare)}</Line>}
        </>
    );
}

// SummarySlide is the poster: your December in a few facts, and a picture
// of them to share.
function SummarySlide({ name, wrapped: w, palette }: { name: string; wrapped: Wrapped; palette: Palette }) {
    const facts = factsOf(w.summary, palette, w.interactions);
    return (
        <>
            <h1 className="flex max-w-full gap-2 text-3xl leading-tight font-bold short:text-2xl">
                <span className="truncate">{name}&apos;s</span>
                <span className="shrink-0">31 Nights</span>
            </h1>
            <dl className="grid w-full grid-cols-2 gap-x-3 gap-y-2.5 py-1 short:gap-y-1">
                {facts.map((f) => (
                    <div
                        key={f.key}
                        data-fact={f.key}
                        className="flex min-w-0 flex-col-reverse last:odd:col-span-2"
                    >
                        <dt className="text-base text-muted">{f.small}</dt>
                        <dd className="flex items-center justify-center gap-2 text-3xl leading-tight font-bold short:text-2xl">
                            {f.key === "color" && (
                                <span
                                    aria-hidden
                                    className="h-6 w-6 rounded-sm ring-1 ring-line"
                                    style={{ background: fillOf(w.summary.colors[0], palette) }}
                                />
                            )}
                            {f.big}
                        </dd>
                    </div>
                ))}
            </dl>
            <ShareButton name={name} wrapped={w} palette={palette} />
            <p className="text-lg text-muted short:hidden">See you next December</p>
        </>
    );
}

// ShareButton shares the poster as a picture, and only that: no words or link
// beside it, so Messages sends one picture. It's drawn as the slide opens, since
// a phone's share sheet only opens straight from a tap. Where there's no sheet
// for pictures (most computers) it saves the png; if drawing fails, no button.
function ShareButton({ name, wrapped: w, palette }: { name: string; wrapped: Wrapped; palette: Palette }) {
    const me = useRef<HTMLButtonElement>(null);
    const [file, setFile] = useState<File>();
    const [failed, setFailed] = useState(false);
    const [saved, setSaved] = useState(false);
    useEffect(() => {
        let gone = false;
        const tower = me.current?.closest(".story")?.querySelector(".story-art");
        if (!tower) return;
        posterOf(tower, {
            year: w.year,
            name,
            facts: posterFactsOf(w, palette),
            bands: bandsOf(w.summary.colors.slice(0, 1), palette),
            site: window.location.host,
        }).then(
            (f) => !gone && setFile(f),
            () => !gone && setFailed(true),
        );
        return () => {
            gone = true;
        };
    }, [name, w, palette]);
    useEffect(() => {
        if (!saved) return;
        const t = setTimeout(() => setSaved(false), 2500);
        return () => clearTimeout(t);
    }, [saved]);

    if (failed) return null;
    const sheet = !file || !!navigator.canShare?.({ files: [file] });
    const share = () => {
        if (!file) return;
        if (sheet) {
            // closing the sheet is no error
            navigator.share({ files: [file] }).catch(() => {});
            return;
        }
        const url = URL.createObjectURL(file);
        const a = document.createElement("a");
        a.href = url;
        a.download = file.name;
        a.click();
        setTimeout(() => URL.revokeObjectURL(url), 10_000);
        setSaved(true);
    };
    return (
        <Button
            ref={me}
            variant="default"
            size="md"
            onClick={share}
            loading={!file}
            leftSection={
                sheet ? <IconShare2 size={20} aria-hidden /> : <IconDownload size={20} aria-hidden />
            }
            className="h-11 shrink-0"
        >
            {sheet ? "Share" : saved ? "Saved" : "Save picture"}
        </Button>
    );
}
