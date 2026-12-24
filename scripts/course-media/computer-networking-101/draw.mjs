// Draws the images of the course Computer Networking 101. Rules, sizes and colours: README.md.
// Run from the repository root: node scripts/course-media/computer-networking-101/draw.mjs [name ...]
import { createRequire } from "node:module";
import { mkdirSync } from "node:fs";
import { resolve } from "node:path";

const sharp = createRequire(resolve("frontend/package.json"))("sharp");
const OUT = "backend/content/courses/media/computer-networking-101";

const INK = "#0F172A";
const GREY = "#64748B";
const LIGHT = "#F1F5F9";
const APP = "#2563EB"; // the message, the program
const LINK = "#B45309"; // Ethernet, Wi-Fi
const TCP = "#7C3AED"; // TCP, UDP, ports
const IP = "#0F766E"; // IP, routing
const BAD = "#BE185D"; // loss, attack
const KERNEL = "#4D7C0F"; // the kernel, inside the computer
const PALE = {
  [APP]: "#DBEAFE", [LINK]: "#FEF3C7", [TCP]: "#EDE9FE", [IP]: "#CCFBF1",
  [BAD]: "#FCE7F3", [KERNEL]: "#ECFCCB", [GREY]: LIGHT, [INK]: "#FFFFFF",
};

const escape = (value) => String(value).replace(/&/g, "&amp;").replace(/</g, "&lt;").replace(/>/g, "&gt;");

/** Text centred on (x, y); a line break in `value` starts a new line. */
function text(x, y, value, { size = 32, color = INK, bold = false, anchor = "middle", mono = false } = {}) {
  const lines = String(value).split("\n");
  const top = y - ((lines.length - 1) * size * 1.2) / 2 + size * 0.35;
  return lines
    .map((line, index) =>
      `<text x="${x}" y="${top + index * size * 1.2}" font-family="${mono ? "Consolas, monospace" : "Segoe UI, Arial, sans-serif"}" ` +
      `font-size="${size}" font-weight="${bold ? 700 : 400}" fill="${color}" text-anchor="${anchor}">${escape(line)}</text>`)
    .join("");
}

function box(x, y, width, height, label = "", { color = INK, fill, size = 32, bold = true, radius = 14, dash = false, stroke = 4, textColor } = {}) {
  return (
    `<rect x="${x}" y="${y}" width="${width}" height="${height}" rx="${radius}" fill="${fill ?? PALE[color]}" stroke="${color}" ` +
    `stroke-width="${stroke}"${dash ? ' stroke-dasharray="14 10"' : ""}/>` +
    (label ? text(x + width / 2, y + height / 2, label, { size, bold, color: textColor ?? color }) : "")
  );
}

/** A line through `points`, with an arrow head at the end (and at the start with `both`). */
function arrow(points, { color = INK, width = 6, dash = false, both = false, head = true } = {}) {
  const tip = (from, to) => {
    const angle = Math.atan2(to[1] - from[1], to[0] - from[0]);
    const length = width * 3.6;
    const wing = (turn) => `${to[0] - length * Math.cos(angle + turn)},${to[1] - length * Math.sin(angle + turn)}`;
    return `<polygon points="${to[0]},${to[1]} ${wing(0.45)} ${wing(-0.45)}" fill="${color}"/>`;
  };
  const shorten = (from, to) => {
    const angle = Math.atan2(to[1] - from[1], to[0] - from[0]);
    return [to[0] - width * 2.4 * Math.cos(angle), to[1] - width * 2.4 * Math.sin(angle)];
  };
  const drawn = points.map((point) => [...point]);
  if (head) drawn[drawn.length - 1] = shorten(points.at(-2), points.at(-1));
  if (both) drawn[0] = shorten(points[1], points[0]);
  return (
    `<polyline points="${drawn.map((point) => point.join(",")).join(" ")}" fill="none" stroke="${color}" stroke-width="${width}" ` +
    `stroke-linejoin="round"${dash ? ` stroke-dasharray="${width * 2.6} ${width * 2}"` : ""}/>` +
    (head ? tip(points.at(-2), points.at(-1)) : "") + (both ? tip(points[1], points[0]) : "")
  );
}

const line = (points, options = {}) => arrow(points, { ...options, head: false });

/** A numbered step marker. */
const step = (x, y, number, color = INK) =>
  `<circle cx="${x}" cy="${y}" r="27" fill="${color}"/>` + text(x, y, number, { size: 32, bold: true, color: "#FFFFFF" });

/** A laptop, a server or a router, drawn in outline and centred on x with its top at y. */
function laptop(x, y, width = 180, color = INK) {
  const height = width * 0.62;
  return `<rect x="${x - width / 2}" y="${y}" width="${width}" height="${height}" rx="12" fill="#FFFFFF" stroke="${color}" stroke-width="6"/>` +
    `<path d="M${x - width * 0.66} ${y + height + 20} h${width * 1.32} l-18 -20 h${-(width * 1.32 - 36)} z" fill="${color}"/>`;
}
function server(x, y, width = 150, color = INK) {
  return [0, 1, 2].map((row) =>
    `<rect x="${x - width / 2}" y="${y + row * 46}" width="${width}" height="40" rx="8" fill="#FFFFFF" stroke="${color}" stroke-width="6"/>` +
    `<circle cx="${x - width / 2 + 24}" cy="${y + row * 46 + 20}" r="6" fill="${color}"/>` +
    `<line x1="${x}" x2="${x + width / 2 - 20}" y1="${y + row * 46 + 20}" y2="${y + row * 46 + 20}" stroke="${color}" stroke-width="5"/>`).join("");
}
function router(x, y, size = 52, color = IP) {
  const arm = (dx, dy) => arrow([[x + dx * size * 0.18, y + dy * size * 0.18], [x + dx * size * 0.78, y + dy * size * 0.78]], { color, width: 6 });
  return `<circle cx="${x}" cy="${y}" r="${size}" fill="${PALE[color]}" stroke="${color}" stroke-width="6"/>` + arm(1, 0) + arm(-1, 0) + arm(0, 1) + arm(0, -1);
}

const drawings = {
  "one-question": () => {
    let svg = "";
    svg += text(500, 50, "Two programs, one question", { size: 44, bold: true });
    svg += laptop(170, 150, 210) + box(88, 175, 164, 80, "program", { color: APP, size: 32 });
    svg += text(170, 345, "Nia's laptop", { size: 34, bold: true });
    svg += server(830, 145, 200) + box(748, 178, 164, 80, "program", { color: APP, size: 32 });
    svg += text(830, 345, "Otto's server", { size: 34, bold: true });
    const dots = [[170, 480], [360, 450], [500, 570], [640, 450], [830, 480]];
    svg += line([[170, 375], dots[0]], { color: GREY }) + line([[830, 375], dots[4]], { color: GREY });
    svg += line(dots.slice(0, 5), { color: GREY, width: 5 }) + line([dots[1], dots[3]], { color: GREY, width: 5 });
    svg += dots.map(([x, y]) => router(x, y, 44)).join("");
    svg += text(500, 650, "the network: links, and machines that pass things on", { size: 32, color: IP, bold: true });
    svg += arrow([[262, 195], [738, 195]], { color: APP, width: 8 }) + text(500, 160, "“Is there cake?”", { size: 38, bold: true, color: APP });
    svg += arrow([[738, 245], [262, 245]], { color: APP, width: 8, dash: true }) + text(500, 290, "“Yes. One slice.”", { size: 38, bold: true, color: APP });
    return [svg, 700];
  },
  "sharing-one-link": () => {
    let svg = text(500, 45, "One link, three senders", { size: 44, bold: true });
    const row = (y, title, parcels) => {
      svg += text(40, y, title, { size: 34, bold: true, anchor: "start" });
      svg += `<rect x="40" y="${y + 40}" width="920" height="110" rx="16" fill="${LIGHT}" stroke="${GREY}" stroke-width="4"/>`;
      let x = 60;
      for (const [width, color, label] of parcels) {
        svg += box(x, y + 55, width, 80, label, { color, size: 30 });
        x += width + 10;
      }
    };
    const film = (width, label = "film") => [width, GREY, label];
    const cake = [110, APP, "cake?"];
    row(120, "Without packets: the film goes first, all of it", [film(740, "the whole film"), cake]);
    row(330, "With packets: everyone gets a turn", [film(110), cake, film(110), [110, TCP, "song"], film(110), film(110), film(110)]);
    svg += arrow([[60, 540], [940, 540]], { color: INK }) + text(500, 585, "time", { size: 32 });
    return [svg, 620];
  },
  "envelopes": () => {
    let svg = text(500, 45, "One message, three wrappers", { size: 44, bold: true });
    const message = (x, y, width) => box(x, y, width, 90, "Is there cake?", { color: APP, size: 34 });
    const rows = [
      ["Program", 390, [], "14 bytes"],
      ["TCP", 390, [["TCP", TCP, 130]], "+ 20 = 34"],
      ["IP", 390, [["IP", IP, 130], ["TCP", TCP, 130]], "+ 20 = 54"],
      ["Ethernet", 390, [["Eth", LINK, 130], ["IP", IP, 130], ["TCP", TCP, 130]], "+ 18 = 72"],
    ];
    rows.forEach(([, , headers, size], index) => {
      const y = 110 + index * 150;
      let x = 430 - headers.length * 130;
      for (const [label, color, width] of headers) {
        svg += box(x, y, width, 90, label, { color, size: 34, radius: 4 });
        x += width;
      }
      svg += message(430, y, 280);
      if (index === 3) svg += box(710, y, 60, 90, "✓", { color: LINK, size: 34, radius: 4 });
      svg += text(index === 3 ? 885 : 860, y + 45, size, { size: 32, bold: true });
      if (index < 3) svg += arrow([[570, y + 94], [570, y + 146]], { color: GREY });
    });
    svg += text(500, 700, "The message never changes. Each layer adds its own header in front.", { size: 30 });
    return [svg, 740];
  },
  "signal": () => {
    let svg = text(500, 45, "The letter I becomes a signal", { size: 44, bold: true });
    const wave = (bits, y, color) => {
      const width = 100;
      const points = [];
      [...bits].forEach((bit, index) => {
        const level = bit === "1" ? y : y + 100;
        points.push([130 + index * width, level], [130 + (index + 1) * width, level]);
        svg += text(180 + index * width, y - 45, bit, { size: 44, bold: true, color });
        svg += line([[130 + index * width, y - 15], [130 + index * width, y + 120]], { color: "#CBD5E1", width: 2 });
      });
      svg += line(points, { color, width: 9 });
      svg += text(65, y, "high", { size: 30 }) + text(65, y + 100, "low", { size: 30 });
    };
    wave("01001001", 170, APP);
    svg += text(500, 340, "I = 73 = 01001001", { size: 34, bold: true, color: APP });
    wave("10000000", 470, BAD);
    svg += arrow([[240, 620], [920, 620]], { color: BAD, both: true }) + text(580, 665, "How many zeros? The receiver can only count time.", { size: 32, bold: true, color: BAD });
    return [svg, 710];
  },
  "hidden-node": () => {
    let svg = text(500, 45, "Hidden from each other", { size: 44, bold: true });
    const reach = (x, color) => `<circle cx="${x}" cy="365" r="262" fill="${PALE[color]}" fill-opacity="0.65" stroke="${color}" stroke-width="5" stroke-dasharray="16 12"/>`;
    svg += reach(275, APP) + reach(725, TCP);
    svg += laptop(180, 310, 130) + text(180, 455, "Nia\nin the garden", { size: 32, bold: true });
    svg += laptop(820, 310, 130) + text(820, 455, "Lena\nupstairs", { size: 32, bold: true });
    svg += router(500, 365, 48) + box(445, 435, 110, 50, "Bram", { color: IP, size: 34, stroke: 0, fill: "#FFFFFF" });
    svg += arrow([[275, 355], [436, 363]], { color: APP, width: 9 }) + arrow([[725, 355], [564, 363]], { color: TCP, width: 9 });
    svg += box(390, 210, 220, 96, "both arrive\nat once", { color: BAD, size: 34, stroke: 4, fill: "#FFFFFF" });
    svg += text(500, 675, "Each circle shows how far one laptop can be heard.", { size: 32 });
    return [svg, 710];
  },
  "blocks": () => {
    let svg = text(500, 45, "/27 makes blocks of 32", { size: 44, bold: true });
    for (let index = 0; index < 8; index++) {
      const x = 40 + index * 115;
      svg += box(x, 170, 115, 100, String(index * 32), { color: index === 0 ? LINK : index === 1 ? IP : GREY, size: 40, radius: 0 });
    }
    svg += text(960, 300, "255", { size: 30, color: GREY, anchor: "end" });
    svg += text(122, 100, ".23", { size: 36, bold: true, color: LINK }) + arrow([[122, 122], [122, 166]], { color: LINK });
    svg += text(184, 100, ".40", { size: 36, bold: true, color: IP }) + arrow([[184, 122], [184, 166]], { color: IP });
    svg += line([[155, 272], [40, 400]], { color: IP, width: 4, dash: true }) + line([[270, 272], [960, 400]], { color: IP, width: 4, dash: true });
    svg += box(40, 400, 170, 110, ".32", { color: IP, size: 40, radius: 0, fill: "#FFFFFF" });
    svg += box(210, 400, 580, 110, ".33 to .62", { color: IP, size: 40, radius: 0 });
    svg += box(790, 400, 170, 110, ".63", { color: IP, size: 40, radius: 0, fill: "#FFFFFF" });
    svg += text(125, 545, "network", { size: 32 }) + text(500, 545, "30 hosts", { size: 32, bold: true }) + text(875, 545, "broadcast", { size: 32 });
    return [svg, 590];
  },
  "pipe": () => {
    let svg = text(500, 45, "Otto sends the recipe", { size: 42, bold: true });
    const road = (y, title, full) => {
      svg += text(40, y, title, { size: 34, bold: true, anchor: "start" });
      svg += laptop(100, y + 60, 110) + server(900, y + 45, 110);
      svg += `<rect x="190" y="${y + 45}" width="630" height="56" fill="${LIGHT}" stroke="${GREY}" stroke-width="3"/>`;
      svg += `<rect x="190" y="${y + 121}" width="630" height="56" fill="${LIGHT}" stroke="${GREY}" stroke-width="3"/>`;
      for (let index = 0; index < 9; index++) {
        const x = 200 + index * 69;
        if (full || index === 4) svg += box(x, y + 52, 58, 42, "", { color: APP, stroke: 3, radius: 6 });
        if (full) svg += box(x + 14, y + 135, 30, 28, "", { color: TCP, stroke: 3, radius: 6 });
      }
    };
    road(110, "One piece, then wait: most of the road is empty", false);
    road(360, "Many pieces on the way: the road is used", true);
    svg += box(150, 590, 44, 34, "", { color: APP, stroke: 3, radius: 6 }) + arrow([[300, 607], [210, 607]], { color: APP }) + text(320, 607, "recipe", { size: 32, anchor: "start" });
    svg += box(540, 593, 30, 28, "", { color: TCP, stroke: 3, radius: 6 }) + arrow([[584, 607], [674, 607]], { color: TCP }) + text(694, 607, "\u201cgot it\u201d", { size: 32, anchor: "start" });
    return [svg, 650];
  },
  "sawtooth": () => {
    let svg = text(500, 45, "Faster, faster, too fast, slower", { size: 42, bold: true });
    const x = (round) => 110 + round * 48;
    const y = (size) => 590 - size * 9;
    svg += line([[110, 110], [110, 590], [960, 590]], { color: INK, width: 5 });
    svg += line([[110, y(42)], [960, y(42)]], { color: BAD, width: 5, dash: true }) + text(955, y(42) - 28, "the road is full", { size: 32, bold: true, color: BAD, anchor: "end" });
    const points = [[x(0), y(10)], [x(1), y(20)], [x(2), y(40)], [x(2.3), y(42)], [x(2.3), y(21)], [x(7.5), y(42)], [x(7.5), y(21)], [x(12.7), y(42)], [x(12.7), y(21)], [x(16.5), y(36.5)]];
    svg += line(points, { color: TCP, width: 9 });
    for (const round of [2.3, 7.5, 12.7]) svg += `<circle cx="${x(round)}" cy="${y(42)}" r="16" fill="${BAD}"/>`;
    svg += text(x(2.6), y(42) - 28, "loss", { size: 32, bold: true, color: BAD, anchor: "start" });
    svg += text(x(1.3), y(9), "doubles", { size: 32, bold: true, color: TCP, anchor: "start" });
    svg += text(x(5.2), y(15), "grows slowly", { size: 32, bold: true, color: TCP, anchor: "start" });
    svg += text(535, 630, "time", { size: 32 }) + `<g transform="rotate(-90 55 350)">${text(55, 350, "segments on the road", { size: 32 })}</g>`;
    return [svg, 670];
  },
  "arrival": () => {
    let svg = text(500, 45, "A packet arrives", { size: 44, bold: true });
    svg += box(340, 100, 300, 760, "", { color: GREY, stroke: 4 }) + text(490, 135, "Memory", { size: 34, bold: true });
    svg += box(720, 100, 240, 760, "", { color: GREY, stroke: 4, fill: "#FFFFFF" }) + text(840, 135, "Processor", { size: 34, bold: true });
    svg += box(365, 170, 250, 110, "the program's\nown memory", { color: APP, size: 32, fill: "#FFFFFF" });
    svg += box(365, 400, 250, 110, "socket buffer", { color: TCP, size: 32 });
    svg += box(365, 660, 250, 150, "", { color: LINK, fill: "#FFFFFF" }) + text(490, 690, "ring of slots", { size: 32, bold: true, color: LINK });
    for (let index = 0; index < 4; index++) svg += box(379 + index * 57, 730, 50, 60, "", { color: LINK, stroke: 3, radius: 6, fill: index === 1 ? LINK : "#FFFFFF" });
    svg += box(740, 170, 200, 110, "program", { color: APP, size: 34 });
    svg += box(740, 400, 200, 410, "kernel", { color: KERNEL, size: 36 });
    svg += box(40, 660, 200, 150, "network\ncard", { color: LINK, size: 36 });
    svg += arrow([[140, 540], [140, 656]], { color: LINK, width: 8 }) + step(140, 505, "1", LINK) + text(140, 445, "from the wire", { size: 32 });
    svg += arrow([[244, 760], [361, 760]], { color: LINK, width: 8 }) + step(292, 715, "2", LINK);
    svg += arrow([[140, 814], [140, 920], [840, 920], [840, 864]], { color: INK, width: 8, dash: true }) + step(490, 920, "3", INK) + text(300, 965, "interrupt", { size: 32, bold: true });
    svg += arrow([[619, 740], [736, 740]], { color: KERNEL, width: 8 }) + step(680, 695, "4", KERNEL);
    svg += arrow([[736, 455], [619, 455]], { color: TCP, width: 8 }) + step(680, 410, "5", TCP);
    svg += arrow([[840, 396], [840, 286]], { color: KERNEL, width: 8, dash: true }) + step(890, 340, "6", KERNEL);
    svg += arrow([[490, 396], [490, 286]], { color: APP, width: 8 }) + step(540, 340, "7", APP);
    return [svg, 1000];
  },
  "journey": () => {
    let svg = text(500, 45, "The whole journey", { size: 44, bold: true });
    svg += box(20, 90, 250, 750, "", { color: GREY }) + text(145, 125, "Nia's laptop", { size: 34, bold: true });
    svg += box(730, 90, 250, 750, "", { color: GREY }) + text(855, 125, "Otto's server", { size: 34, bold: true });
    const rows = [["program", APP, 160], ["socket", TCP, 290], ["TCP", TCP, 420], ["IP", IP, 550], ["card", LINK, 690]];
    svg += box(32, 272, 226, 390, "", { color: KERNEL, stroke: 5 }) + box(742, 272, 226, 390, "", { color: KERNEL, stroke: 5 });
    for (const [name, color, y] of rows) for (const x of [50, 760]) svg += box(x, y, 190, 86, name, { color, size: 36, fill: "#FFFFFF" });
    for (let index = 0; index < 4; index++) {
      const from = rows[index][2] + 88;
      const to = rows[index + 1][2] - 3;
      svg += arrow([[110, from], [110, to]], { color: APP, width: 8 }) + arrow([[180, to], [180, from]], { color: GREY, width: 6 });
      svg += arrow([[890, to], [890, from]], { color: APP, width: 8 }) + arrow([[820, from], [820, to]], { color: GREY, width: 6 });
    }
    svg += text(500, 105, "the message on each floor", { size: 30, color: GREY });
    const headers = [[], [], [["TCP", TCP]], [["IP", IP], ["TCP", TCP]], [["Eth", LINK], ["IP", IP], ["TCP", TCP]]];
    rows.forEach(([, , y], index) => {
      const width = 84;
      const total = headers[index].length * width + 170;
      let x = 500 - total / 2;
      for (const [label, color] of headers[index]) {
        svg += box(x, y + 8, width, 70, label, { color, size: 32, radius: 4 });
        x += width;
      }
      svg += box(x, y + 8, 170, 70, "cake?", { color: APP, size: 34, radius: 4 });
    });
    svg += text(500, 393, "kernel", { size: 34, bold: true, color: KERNEL }) + arrow([[425, 393], [264, 393]], { color: KERNEL, width: 4 }) + arrow([[575, 393], [736, 393]], { color: KERNEL, width: 4 });
    const y = 950;
    const stops = [[250, "Bram"], [420, "A"], [580, "B"], [750, "Otto's\nrouter"]];
    svg += arrow([[110, 780], [110, y], [890, y], [890, 780]], { color: APP, width: 8 });
    svg += arrow([[860, 780], [860, y - 24], [140, y - 24], [140, 780]], { color: GREY, width: 6 });
    for (const [x, label] of stops) svg += router(x, y - 10, 50) + text(x, y + (label.includes("\n") ? 86 : 70), label, { size: 32, bold: true, color: IP });
    svg += line([[250, 1100], [330, 1100]], { color: APP, width: 8 }) + text(350, 1100, "the question", { size: 32, anchor: "start" });
    svg += line([[580, 1100], [660, 1100]], { color: GREY, width: 6 }) + text(680, 1100, "the answer", { size: 32, anchor: "start" });
    return [svg, 1140];
  },
};

mkdirSync(OUT, { recursive: true });
const wanted = process.argv.slice(2);
for (const [name, draw] of Object.entries(drawings)) {
  if (wanted.length > 0 && !wanted.includes(name)) continue;
  const [body, height] = draw();
  const svg = `<svg xmlns="http://www.w3.org/2000/svg" width="1000" height="${height}" viewBox="0 0 1000 ${height}"><rect width="1000" height="${height}" fill="#FFFFFF"/>${body}</svg>`;
  await sharp(Buffer.from(svg), { density: 144 }).resize({ width: 2000 }).webp({ quality: 90 }).toFile(`${OUT}/${name}.webp`);
  console.log(name);
}
