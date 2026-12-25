import type { Fact } from "@/lib/wrapped";

// The picture Pruhue Wrapped shares: the last slide as a 1080 × 1920 poster,
// always at night. It's drawn on a canvas from the slide's own tower (its svg
// layers), without their filters: browsers disagree on filters in an svg drawn
// as an image, and Safari can drop the whole element.

const W = 1080;
const H = 1920;
const UNIT = (W * 1.3) / 480; // a unit of the tower's drawing, 1.3 times the width as on the slide
const SHEET = 1130; // where the words start

// the night look's surface, text and muted text (lib/theme.ts)
const SURFACE = "#0e111b";
const FG = "#eceef4";
const MUTED = "#9a9fb0";

export interface Poster {
    year: number;
    title: string;
    facts: Fact[];
    site: string;
}

// posterOf draws the poster as a png file, from the tower element on screen.
export async function posterOf(tower: Element, p: Poster): Promise<File> {
    const layers = await Promise.all([...tower.querySelectorAll("svg")].map(layer));
    const family = getComputedStyle(document.body).fontFamily;
    await Promise.all(["400", "700"].map((w) => document.fonts.load(`${w} 40px ${family}`, p.title)));
    const canvas = document.createElement("canvas");
    canvas.width = W;
    canvas.height = H;
    const ctx = canvas.getContext("2d");
    if (!ctx) throw new Error("no canvas");

    ctx.fillStyle = SURFACE;
    ctx.fillRect(0, 0, W, H);
    for (const img of layers) ctx.drawImage(img, (W - 480 * UNIT) / 2, 0, 480 * UNIT, 760 * UNIT);
    ctx.fillStyle = SURFACE;
    ctx.beginPath();
    ctx.moveTo(0, H);
    ctx.lineTo(0, SHEET + 56);
    ctx.arcTo(0, SHEET, 56, SHEET, 56);
    ctx.arcTo(W, SHEET, W, SHEET + 56, 56);
    ctx.lineTo(W, H);
    ctx.fill();

    // write puts a line at x, shrunk to fit a width
    const write = (
        text: string,
        x: number,
        y: number,
        size: number,
        bold: boolean,
        color: string,
        max: number,
    ) => {
        const font = (px: number) => `${bold ? 700 : 400} ${px}px ${family}`;
        ctx.font = font(size);
        const wide = ctx.measureText(text).width;
        if (wide > max) ctx.font = font(Math.floor((size * max) / wide));
        ctx.fillStyle = color;
        ctx.fillText(text, x, y);
        return Math.min(wide, max);
    };
    ctx.textAlign = "center";
    write(p.title, W / 2, SHEET + 140, 84, true, FG, W - 120);
    // two to a row; one left over is in the middle
    p.facts.forEach((f, i) => {
        const alone = i === p.facts.length - 1 && i % 2 === 0;
        const x = alone ? W / 2 : i % 2 === 0 ? W * 0.27 : W * 0.73;
        const y = SHEET + 300 + 200 * Math.floor(i / 2);
        const room = W * 0.42;
        if (f.bands?.length) {
            const box = 60;
            const wide = write(f.big, x + box / 2 + 10, y, 80, true, FG, room - box - 20);
            const left = x - wide / 2 - box / 2 - 10;
            f.bands.forEach((c, k) => {
                ctx.fillStyle = c;
                ctx.fillRect(left + (k * box) / f.bands!.length, y - 58, box / f.bands!.length + 0.5, box);
            });
            ctx.strokeStyle = MUTED;
            ctx.lineWidth = 2;
            ctx.strokeRect(left, y - 58, box, box);
        } else write(f.big, x, y, 80, true, FG, room);
        write(f.small, x, y + 56, 38, false, MUTED, room);
    });
    write(`Pruhue Wrapped ${p.year} · ${p.site}`, W / 2, H - 70, 36, false, MUTED, W - 120);

    const blob = await new Promise<Blob | null>((done) => canvas.toBlob(done, "image/png"));
    if (!blob) throw new Error("no picture");
    return new File([blob], `pruhue-wrapped-${p.year}.png`, { type: "image/png" });
}

// layer is one of the tower's svgs as an image, at the size it's drawn: no
// filters, and the sign as it is once it's all lit.
async function layer(svg: SVGSVGElement): Promise<HTMLImageElement> {
    const s = svg.cloneNode(true) as SVGSVGElement;
    s.querySelectorAll(".sign-off, [filter*='#grain']").forEach((e) => e.remove());
    s.querySelectorAll("[filter]").forEach((e) => e.removeAttribute("filter"));
    s.querySelectorAll("filter").forEach((e) => e.remove());
    s.setAttribute("xmlns", "http://www.w3.org/2000/svg");
    s.setAttribute("width", String(Math.round(480 * UNIT)));
    s.setAttribute("height", String(Math.round(760 * UNIT)));
    const img = new Image();
    img.src = `data:image/svg+xml;charset=utf-8,${encodeURIComponent(new XMLSerializer().serializeToString(s))}`;
    await img.decode();
    return img;
}
