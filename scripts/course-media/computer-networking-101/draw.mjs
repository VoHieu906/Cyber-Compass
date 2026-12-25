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
  "postcards": () => {
    let svg = text(500, 45, "Six pieces leave, trouble arrives", { size: 44, bold: true });
    const card = (x, y, label, options = {}) => box(x, y, 120, 84, label, { color: APP, size: 40, radius: 8, ...options });
    svg += text(40, 125, "Otto sends", { size: 34, bold: true, anchor: "start" });
    for (let index = 0; index < 6; index++) svg += card(40 + index * 160, 155, String(index + 1));
    const landing = [[0, 40], [2, 200], [1, 360], [3, 520], [3, 680]];
    for (const [from, x] of landing) svg += arrow([[100 + from * 160, 245], [x + 60, 440]], { color: from === 1 || from === 2 ? TCP : GREY, width: 5 });
    svg += arrow([[740, 245], [790, 320]], { color: BAD, width: 5, dash: true, head: false }) + text(800, 345, "✗", { size: 60, bold: true, color: BAD });
    svg += arrow([[900, 245], [900, 440]], { color: BAD, width: 5 });
    svg += text(40, 620, "Nia gets", { size: 34, bold: true, anchor: "start" });
    [["1", 40, {}], ["3", 200, { color: TCP }], ["2", 360, { color: TCP }], ["4", 520, {}], ["4", 680, {}], ["6?", 840, { color: BAD, dash: true }]].forEach(([label, x, options]) => { svg += card(x, 446, label, options); });
    svg += line([[200, 552], [480, 552]], { color: TCP, width: 6 }) + text(340, 700, "wrong order", { size: 34, bold: true, color: TCP }) + line([[340, 552], [340, 672]], { color: TCP, width: 4 });
    svg += line([[520, 552], [800, 552]], { color: INK, width: 6 }) + text(660, 620, "the same twice", { size: 34, bold: true }) + line([[660, 552], [660, 592]], { width: 4 });
    svg += text(890, 700, "damaged", { size: 34, bold: true, color: BAD }) + line([[900, 540], [900, 672]], { color: BAD, width: 4 });
    svg += text(832, 395, "lost", { size: 34, bold: true, color: BAD });
    return [svg, 750];
  },
  "tcp-ends": () => {
    let svg = text(500, 45, "The ends remember, the middle forgets", { size: 42, bold: true });
    svg += server(170, 100, 170) + text(170, 275, "Otto sends", { size: 36, bold: true });
    svg += laptop(830, 105, 180) + text(830, 275, "Nia receives", { size: 36, bold: true });
    svg += line([[260, 170], [715, 170]], { color: GREY, width: 6 });
    for (const x of [385, 500, 615]) svg += router(x, 170, 44);
    svg += text(500, 260, "routers: pass it on, forget it", { size: 32, bold: true, color: IP });
    const note = (x, rows) => {
      svg += box(x, 330, 430, 350, "", { color: TCP, fill: "#FFFFFF" });
      rows.forEach(([title, detail], index) => {
        svg += text(x + 24, 375 + index * 112, title, { size: 34, bold: true, color: TCP, anchor: "start" }) + text(x + 24, 418 + index * 112, detail, { size: 30, anchor: "start" });
      });
    };
    note(40, [["A copy", "of all that is not confirmed"], ["A clock", "how long is too long?"], ["A number", "the next byte to send"]]);
    note(530, [["A number", "the next byte I want"], ["A shelf", "for pieces that came early"], ["A sum", "is this piece damaged?"]]);
    return [svg, 720];
  },
  "byte-ruler": () => {
    let svg = text(500, 45, "TCP counts bytes, not segments", { size: 44, bold: true });
    const at = (byte) => 60 + (byte - 1501) * 0.22;
    const pieces = [[1501, 2501, APP, "1,000 bytes"], [2501, 3001, TCP, "500"], [3001, 4501, IP, "1,500 bytes"]];
    for (const [from, to, color, label] of pieces) {
      svg += box(at(from), 200, at(to) - at(from), 110, label, { color, size: 34, radius: 4 });
      svg += line([[at(from), 130], [at(from), 200]], { color, width: 5 }) + text(at(from) + 8, 150, from.toLocaleString("en"), { size: 34, bold: true, color, anchor: "start" });
    }
    svg += box(at(4501), 200, 210, 110, "not here yet", { color: GREY, size: 32, radius: 4, dash: true, fill: "#FFFFFF", bold: false });
    svg += text(60, 96, "each segment names its first byte", { size: 32, anchor: "start" });
    svg += arrow([[at(4501), 480], [at(4501), 318]], { color: BAD, width: 8 });
    svg += box(at(4501) - 250, 484, 440, 90, "ACK 4501: this one next", { color: BAD, size: 34 });
    svg += line([[at(1501), 420], [at(4501) - 24, 420]], { color: KERNEL, width: 6 }) + text(330, 460, "all of this has arrived", { size: 34, bold: true, color: KERNEL });
    return [svg, 610];
  },
  "two-holes": () => {
    let svg = text(500, 45, "Seven pieces sent, two lost", { size: 44, bold: true });
    const starts = [6501, 7501, 8501, 9501, 10501, 11501, 12501];
    starts.forEach((start, index) => {
      const lost = index === 1 || index === 4;
      const x = 34 + index * 134;
      svg += box(x, 130, 128, 110, lost ? "lost" : "here", { color: lost ? BAD : KERNEL, size: 34, radius: 6, dash: lost, fill: lost ? "#FFFFFF" : undefined });
      svg += text(x + 64, 105, start.toLocaleString("en"), { size: 32, bold: true, color: lost ? BAD : INK });
    });
    const row = (y, title, detail, color) => { svg += box(34, y, 932, 116, "", { color, fill: "#FFFFFF" }) + text(60, y + 38, title, { size: 34, bold: true, color, anchor: "start" }) + text(60, y + 82, detail, { size: 32, anchor: "start" }); };
    svg += arrow([[232, 350], [232, 248]], { color: BAD, width: 8 });
    row(356, "ACK 7501", "“I want 7,501 next.” Only the first hole is known.", BAD);
    for (const [from, to] of [[2, 3], [5, 6]]) svg += line([[34 + from * 134, 268], [34 + to * 134 + 128, 268]], { color: KERNEL, width: 8 });
    svg += line([[430, 268], [430, 310], [832, 310], [832, 268]], { color: KERNEL, width: 5 });
    row(500, "SACK 8501-10501 and 11501-13501", "“And these I already have.” Now both holes are known.", KERNEL);
    svg += line([[980, 310], [832, 310]], { color: KERNEL, width: 5 }) + line([[980, 308], [980, 558], [970, 558]], { color: KERNEL, width: 5 });
    return [svg, 650];
  },
  "envelope-near-far": () => {
    let svg = text(500, 45, "Same laptop, two envelopes", { size: 44, bold: true });
    const row = (y, title, color, frame, packet, draw) => {
      svg += text(40, y, title, { size: 36, bold: true, color, anchor: "start" });
      svg += laptop(120, y + 60, 130) + draw(y);
      svg += arrow([[215, y + 105], [770, y + 105]], { color, width: 8 });
      svg += box(270, y + 128, 430, 150, "", { color: LINK, fill: PALE[LINK] }) + text(485, y + 158, `frame to: ${frame}`, { size: 32, bold: true, color: LINK });
      svg += box(300, y + 186, 370, 72, `packet to: ${packet}`, { color: IP, size: 32 });
    };
    row(110, "Near: straight to the machine", LINK, "the printer", ".30", (y) => box(790, y + 50, 180, 110, "printer\n.30", { color: INK, size: 34 }));
    row(440, "Far: to the router first", IP, "Bram", "Otto", (y) => router(860, y + 95, 56) + text(860, y + 185, "Bram", { size: 34, bold: true, color: IP }) + arrow([[860, y + 215], [860, y + 270]], { color: IP }) + text(860, y + 300, "Otto", { size: 34, bold: true }));
    svg += text(500, 800, "The packet always names the last stop.\nThe frame names only the next one.", { size: 34, bold: true });
    return [svg, 860];
  },
  "stencil": () => {
    let svg = text(500, 45, "The mask is a stencil", { size: 44, bold: true });
    const bits = (y, value, colors) => [...value].forEach((bit, index) => { svg += box(330 + index * 80, y, 72, 90, bit, { color: colors(index), size: 46, radius: 6, fill: colors(index) === GREY ? LIGHT : undefined }); });
    const label = (y, title, detail) => { svg += text(40, y + 28, title, { size: 36, bold: true, anchor: "start" }) + text(40, y + 68, detail, { size: 32, anchor: "start" }); };
    label(110, "Address", "ends in 40"); bits(110, "00101000", () => APP);
    label(270, "Mask /27", "ends in 224"); bits(270, "11100000", (index) => (index < 3 ? IP : GREY));
    label(470, "Network", "ends in 32"); bits(470, "00100000", (index) => (index < 3 ? IP : GREY));
    for (let index = 0; index < 8; index++) {
      const x = 366 + index * 80;
      svg += index < 3 ? arrow([[x, 366], [x, 462]], { color: IP, width: 6 }) : line([[x - 18, 412], [x + 18, 412]], { color: GREY, width: 6 });
    }
    svg += text(445, 610, "1 = window:\nthe bit shows", { size: 32, bold: true, color: IP }) + text(770, 610, "0 = covered:\nit becomes 0", { size: 32, bold: true, color: GREY });
    return [svg, 670];
  },
  "cake-cuts": () => {
    let svg = text(500, 45, "The biggest slice first", { size: 44, bold: true });
    const x = (value) => 40 + value * 3.6;
    const slices = [[0, 128, APP, "desks\n/25"], [128, 192, TCP, "phones\n/26"], [192, 224, LINK, "lamps\n/27"]];
    for (const [from, to, color, label] of slices) svg += box(x(from), 160, x(to) - x(from), 190, label, { color, size: 34, radius: 0 }) + text(x(from) + 4, 130, `.${from}`, { size: 32, bold: true, color, anchor: "start" });
    svg += box(x(224), 160, x(256) - x(224), 190, "", { color: IP, radius: 0 }) + text(x(224) + 4, 130, ".224", { size: 32, bold: true, color: IP, anchor: "start" });
    svg += line([[x(224), 352], [150, 470]], { color: IP, width: 4, dash: true }) + line([[x(256), 352], [890, 470]], { color: IP, width: 4, dash: true });
    svg += box(150, 470, 130, 130, "link\n/30", { color: IP, size: 34, radius: 0 }) + box(280, 470, 610, 130, "28 addresses still free", { color: GREY, size: 36, radius: 0, fill: "#FFFFFF" });
    svg += text(150, 635, ".224", { size: 32, bold: true, color: IP, anchor: "start" }) + text(280, 635, ".228", { size: 32, bold: true, color: GREY, anchor: "start" }) + text(890, 635, ".255", { size: 32, bold: true, color: GREY, anchor: "end" });
    return [svg, 675];
  },
  "flats": () => {
    let svg = text(500, 48, "First the building, then the door", { size: 44, bold: true });
    svg += text(250, 118, "A block of flats", { size: 36, bold: true }) + text(750, 118, "A laptop", { size: 36, bold: true });
    svg += `<path d="M80 215 L250 145 L420 215 z" fill="${LIGHT}" stroke="${INK}" stroke-width="6" stroke-linejoin="round"/>` + box(100, 215, 300, 370, "", { fill: "#FFFFFF", stroke: 6, radius: 4 });
    ["Lena", "Nia", "Tom"].forEach((name, row) => (svg += box(130, 240 + row * 112, 240, 92, name, { color: name === "Nia" ? APP : GREY, size: 34 })));
    svg += box(600, 145, 300, 440, "", { fill: "#FFFFFF", stroke: 6 });
    [["music", GREY], ["cake", APP], ["mail", GREY]].forEach(([name, color], row) => (svg += box(630, 240 + row * 112, 240, 92, name, { color, size: 34 })));
    svg += text(750, 192, "three programs", { size: 32, color: GREY });
    svg += arrow([[20, 640], [250, 640], [250, 592]], { color: LINK, width: 8 }) + arrow([[520, 640], [750, 640], [750, 592]], { color: LINK, width: 8 });
    svg += step(60, 640, 1, LINK) + step(560, 640, 1, LINK) + text(250, 690, "the street address", { color: LINK, bold: true }) + text(750, 690, "the address of the machine", { color: LINK, bold: true });
    svg += arrow([[60, 398], [126, 398]], { color: APP, width: 8 }) + step(36, 398, 2, APP) + arrow([[560, 398], [626, 398]], { color: APP, width: 8 }) + step(530, 398, 2, APP);
    svg += text(250, 740, "the name on the door", { color: APP, bold: true }) + text(750, 740, "the right program", { color: APP, bold: true });
    return [svg, 780];
  },
  "mesh-and-star": () => {
    let svg = text(500, 48, "Six hosts, two ways to join them", { size: 44, bold: true });
    const at = (cx, index) => [cx + 170 * Math.cos((index * Math.PI) / 3 - Math.PI / 2), 330 + 170 * Math.sin((index * Math.PI) / 3 - Math.PI / 2)];
    for (let a = 0; a < 6; a++) for (let b = a + 1; b < 6; b++) svg += line([at(250, a), at(250, b)], { color: BAD, width: 5 });
    for (let a = 0; a < 6; a++) svg += line([at(750, a), [750, 330]], { color: LINK, width: 7 });
    for (const cx of [250, 750]) for (let a = 0; a < 6; a++) { const [x, y] = at(cx, a); svg += box(x - 36, y - 26, 72, 52, String.fromCharCode(65 + a), { size: 34 }); }
    svg += router(750, 330, 50);
    svg += text(250, 575, "a cable for every pair", { size: 34 }) + text(250, 625, "15 cables", { size: 44, bold: true, color: BAD });
    svg += text(750, 575, "one cable each to a middle", { size: 34 }) + text(750, 625, "6 cables", { size: 44, bold: true, color: LINK });
    return [svg, 670];
  },
  "train": () => {
    let svg = text(500, 48, "One file over three links", { size: 44, bold: true });
    const x = (seconds) => 170 + seconds * 330;
    const rows = (top) => ["link 1", "link 2", "link 3"].map((name, row) => text(150, top + 32 + row * 76, name, { size: 32, anchor: "end" }) + line([[170, top + 66 + row * 76], [975, top + 66 + row * 76]], { color: GREY, width: 2 })).join("");
    svg += text(30, 112, "As one big piece: 2.4 s", { size: 36, bold: true, color: BAD, anchor: "start" }) + rows(145);
    for (let row = 0; row < 3; row++) svg += box(x(row * 0.8), 149 + row * 76, 264, 58, "the whole file", { color: BAD, size: 32, radius: 6 });
    svg += text(30, 430, "As small packets: about 0.8 s", { size: 36, bold: true, color: IP, anchor: "start" }) + rows(463);
    for (let row = 0; row < 3; row++) for (let n = 0; n < 6; n++) svg += box(x(row * 0.133 + n * 0.133), 467 + row * 76, 40, 58, n + 1, { color: IP, size: 32, radius: 6 });
    svg += arrow([[170, 725], [980, 725]], { color: INK, width: 5 }) + text(575, 765, "time", { size: 34, bold: true });
    svg += text(975, 496, "all links work at once", { size: 34, bold: true, color: IP, anchor: "end" });
    return [svg, 800];
  },
  "slots": () => {
    let svg = text(500, 48, "Three people, one link", { size: 44, bold: true });
    const colors = { L: LINK, N: APP, T: TCP };
    const rowOf = (top, items) => items.forEach((who, index) => { const x = 30 + index * 79; svg += who ? box(x, top, 73, 90, who, { color: colors[who], size: 40, radius: 8 }) : box(x, top, 73, 90, "", { color: GREY, fill: "#FFFFFF", dash: true, radius: 8, stroke: 3 }); });
    svg += text(30, 115, "Reserved turns: always L, N, T", { size: 36, bold: true, anchor: "start" });
    rowOf(145, ["L", "N", "", "L", "", "", "L", "", "T", "L", "", ""]);
    svg += text(500, 270, "6 of 12 turns stay empty", { size: 34, color: BAD, bold: true });
    svg += text(30, 345, "Packets: whoever has something", { size: 36, bold: true, anchor: "start" });
    rowOf(375, ["L", "N", "L", "L", "T", "L", "L", "L", "L", "L", "L", "L"]);
    svg += text(500, 500, "no turn stays empty, and the film is done sooner", { size: 34, color: IP, bold: true });
    svg += text(500, 565, "L = Lena's film,  N = Nia,  T = Tom", { size: 32 });
    return [svg, 600];
  },
  "queue-fills": () => {
    let svg = text(500, 48, "How a queue fills", { size: 44, bold: true });
    const row = (top, label, waiting, note, color) => {
      svg += text(30, top + 40, label, { size: 34, bold: true, anchor: "start" });
      for (let place = 0; place < 5; place++) svg += place < waiting ? box(330 + place * 74, top, 66, 80, "", { color: IP, radius: 8 }) : box(330 + place * 74, top, 66, 80, "", { color: GREY, fill: "#FFFFFF", radius: 8, dash: true, stroke: 3 });
      svg += text(720, top + 40, note, { size: 34, bold: true, color, anchor: "start" });
    };
    row(95, "quiet", 0, "no waiting", IP); row(205, "a small crowd", 2, "a short wait", IP); row(315, "a long crowd", 5, "a long wait", LINK); row(425, "one more", 5, "dropped", BAD);
    svg += box(900, 425, 66, 80, "", { color: BAD, radius: 8 }) + line([[905, 430], [961, 500]], { color: BAD }) + line([[961, 430], [905, 500]], { color: BAD });
    svg += text(500, 560, "This queue has room for five packets.", { size: 34 });
    return [svg, 600];
  },
  "hourglass": () => {
    let svg = text(500, 48, "Many programs, one IP, many links", { size: 44, bold: true });
    svg += `<path d="M20 90 H980 L640 370 L980 690 H20 L360 370 z" fill="${LIGHT}"/>`;
    ["web", "email", "cake", "calls", "games"].forEach((name, index) => (svg += box(60 + index * 180, 110, 160, 72, name, { color: APP, size: 34 })));
    svg += box(300, 225, 185, 72, "TCP", { color: TCP, size: 36 }) + box(515, 225, 185, 72, "UDP", { color: TCP, size: 36 });
    svg += box(385, 335, 230, 84, "IP", { color: IP, size: 50, stroke: 8 });
    [["Ethernet", 60], ["Wi-Fi", 285], ["fibre", 510], ["mobile", 735]].forEach(([name, x]) => (svg += box(x, 590, 205, 72, name, { color: LINK, size: 34 })));
    svg += text(500, 505, "new kinds of links: IP stays the same", { size: 34, bold: true, color: LINK });
    svg += text(840, 380, "everybody\nspeaks this", { size: 34, bold: true, color: IP }) + arrow([[745, 377], [628, 377]], { color: IP });
    return [svg, 715];
  },
  "seven-and-four": () => {
    let svg = text(500, 48, "Seven layers and four", { size: 44, bold: true });
    svg += text(290, 112, "OSI", { size: 36, bold: true }) + text(760, 112, "Internet", { size: 36, bold: true });
    const y = (row) => 140 + row * 82;
    [["7", "Application", APP], ["6", "Presentation", APP], ["5", "Session", APP], ["4", "Transport", TCP], ["3", "Network", IP], ["2", "Data link", LINK], ["1", "Physical", GREY]]
      .forEach(([number, name, color], row) => (svg += box(60, y(row), 70, 74, number, { color, size: 40 }) + box(140, y(row), 330, 74, name, { color, size: 36 })));
    svg += box(560, y(0), 400, 238, "Application\n(the work of three)", { color: APP, size: 34 }) + box(560, y(3), 400, 74, "Transport", { color: TCP, size: 36 }) + box(560, y(4), 400, 74, "Internet", { color: IP, size: 36 }) + box(560, y(5), 400, 74, "Link", { color: LINK, size: 36 });
    svg += text(760, y(6) + 37, "the signal itself:\nbelow the four layers", { size: 32, color: GREY });
    [[1, 0], [3, 3], [4, 4], [5, 5]].forEach(([row]) => (svg += line([[474, y(row) + 37], [556, y(row) + 37]], { color: GREY, width: 5 })));
    return [svg, 735];
  },
  "beat": () => {
    let svg = text(500, 48, "A signal with a beat", { size: 44, bold: true });
    const bits = [0, 1, 0, 0, 0, 0, 0, 1]; const x = (n) => 170 + n * 100;
    bits.forEach((bit, n) => { svg += text(x(n) + 50, 115, bit, { size: 40, bold: true, color: bit ? APP : INK }) + line([[x(n), 90], [x(n), 560]], { color: "#CBD5E1", width: 2 }); });
    svg += line([[x(8), 90], [x(8), 560]], { color: "#CBD5E1", width: 2 });
    let plain = [], beat = [];
    bits.forEach((bit, n) => { const y = bit ? 170 : 270; plain.push([x(n), y], [x(n + 1), y]); const [a, b] = bit ? [400, 500] : [500, 400]; beat.push([x(n), a], [x(n) + 50, a], [x(n) + 50, b], [x(n + 1), b]); });
    svg += line(plain, { color: LINK, width: 9 }) + line(beat, { color: IP, width: 9 });
    svg += text(85, 220, "simple", { size: 34, bold: true, color: LINK }) + text(85, 450, "with a\nbeat", { size: 34, bold: true, color: IP });
    svg += text(570, 325, "nothing to hear for five bits", { size: 34, color: BAD, bold: true });
    bits.forEach((bit, n) => (svg += `<circle cx="${x(n) + 50}" cy="450" r="11" fill="${BAD}"/>`));
    svg += text(500, 605, "In the middle of every bit, the signal jumps:", { size: 34 }) + text(500, 652, "up for 0, down for 1", { size: 36, bold: true, color: IP });
    return [svg, 695];
  },
  "frame-strip": () => {
    let svg = text(500, 48, "Nia's frame, from front to end", { size: 44, bold: true });
    const parts = [["start signal", "8 bytes", "wakes Bram's card", GREY, 74], ["to", "6 bytes", "Bram's card", LINK, 74], ["from", "6 bytes", "Nia's card", LINK, 74], ["type", "2 bytes", "“inside is IP”", LINK, 74], ["Pim", "54 bytes", "the packet itself", IP, 170], ["check", "4 bytes", "finds damage", LINK, 74]];
    let y = 95;
    for (const [name, size, use, color, height] of parts) { svg += box(200, y, 250, height, name, { color, size: 36, radius: 6, dash: color === GREY }) + text(185, y + height / 2, size, { size: 34, anchor: "end" }) + text(480, y + height / 2, use, { size: 34, anchor: "start", color }); y += height + 8; }
    svg += line([[900, 177], [930, 177], [930, y - 12], [900, y - 12]], { color: INK, width: 5 });
    svg += box(800, 330, 190, 110, "72 bytes", { size: 38, fill: "#FFFFFF", color: INK });
    return [svg, y + 20];
  },
  "shared-or-switched": () => {
    const names = ["laptop", "printer", "television", "phone"], x = [130, 377, 623, 870];
    let svg = text(500, 45, "One shared cable", { size: 42, bold: true, color: LINK });
    names.forEach((name, n) => { const wait = n > 1; svg += box(x[n] - 100, 85, 200, 80, name, { color: wait ? GREY : APP }) + line([[x[n], 165], [x[n], 230]], { color: wait ? GREY : LINK }); });
    svg += line([[60, 235], [940, 235]], { color: LINK, width: 16 }) + arrow([[150, 290], [357, 290]], { color: APP, both: true, width: 7 }) + text(253, 335, "talking", { size: 34, bold: true, color: APP }) + text(746, 300, "waiting", { size: 34, bold: true, color: GREY });
    svg += line([[40, 385], [960, 385]], { color: "#CBD5E1", width: 3 });
    svg += text(500, 435, "A switch in the middle", { size: 42, bold: true, color: LINK });
    names.forEach((name, n) => { const color = n > 1 ? TCP : APP; svg += box(x[n] - 100, 475, 200, 80, name, { color }); });
    svg += box(60, 660, 880, 160, "", { color: LINK }) + text(500, 790, "switch", { size: 36, bold: true, color: LINK });
    svg += arrow([[130, 560], [130, 725], [377, 725], [377, 560]], { color: APP, both: true, width: 8 }) + arrow([[623, 560], [623, 725], [870, 725], [870, 560]], { color: TCP, both: true, width: 8 });
    svg += text(253, 615, "talking", { size: 34, bold: true, color: APP }) + text(746, 615, "talking too", { size: 34, bold: true, color: TCP });
    return [svg, 850];
  },
  "storm": () => {
    let svg = laptop(130, 60, 170) + text(130, 215, "one broadcast", { size: 32, bold: true });
    svg += arrow([[130, 245], [130, 330]], { color: INK, width: 8 });
    svg += box(40, 335, 200, 330, "switch\nA", { color: LINK, size: 38 }) + box(760, 335, 200, 330, "switch\nB", { color: LINK, size: 38 });
    svg += line([[240, 400], [760, 400]], { color: "#CBD5E1", width: 30 }) + line([[240, 600], [760, 600]], { color: "#CBD5E1", width: 30 });
    svg += text(500, 300, "cable 1", { size: 34, color: GREY, bold: true }) + text(500, 700, "cable 2", { size: 34, color: GREY, bold: true });
    svg += arrow([[270, 385], [735, 385]], { color: BAD, width: 8 }) + arrow([[735, 585], [270, 585]], { color: BAD, width: 8 });
    svg += arrow([[735, 416], [270, 416]], { color: TCP, width: 8 }) + arrow([[270, 616], [735, 616]], { color: TCP, width: 8 });
    svg += text(500, 470, "copy 1 goes round this way", { size: 32, bold: true, color: BAD }) + text(500, 530, "copy 2 goes round the other way", { size: 32, bold: true, color: TCP });
    svg += text(620, 130, "Nobody ever takes them out.", { size: 40, bold: true, color: BAD });
    return [svg, 740];
  },
  "arp-letters": () => {
    let svg = "";
    const form = (x, title, to, color, rows) => {
      svg += box(x, 20, 465, 610, "", { color, fill: "#FFFFFF" }) + box(x, 20, 465, 90, title, { color, size: 42 }) + text(x + 232, 145, to, { size: 34, color: GREY });
      rows.forEach(([name, value, tone], n) => { const y = 180 + n * 110; svg += text(x + 18, y + 45, name, { size: 34, anchor: "start" }) + box(x + 182, y, 270, 90, value, { color: tone, size: 33, dash: value === "?" }); });
    };
    form(15, "Question", "to everybody", LINK, [["my MAC", "53:23", APP], ["my IP", "192.168.1.23", APP], ["your MAC", "?", BAD], ["your IP", "192.168.1.1", IP]]);
    form(520, "Answer", "only to 53:23", LINK, [["my MAC", "53:01", IP], ["my IP", "192.168.1.1", IP], ["your MAC", "53:23", APP], ["your IP", "192.168.1.23", APP]]);
    svg += box(190, 660, 280, 66, "Nia's laptop", { color: APP, size: 34 }) + box(530, 660, 280, 66, "Bram", { color: IP, size: 34 });
    return [svg, 750];
  },
  "channels": () => {
    let svg = "";
    const home = (x, y, name, color, ch, talk) => {
      svg += `<polygon points="${x},${y + 90} ${x + 215},${y} ${x + 430},${y + 90}" fill="${LIGHT}" stroke="${INK}" stroke-width="4"/>` + box(x + 25, y + 90, 380, 215, "", { color: INK, fill: "#FFFFFF" });
      svg += text(x + 215, y + 62, name, { size: 32, bold: true });
      svg += box(x + 50, y + 115, 330, 66, ch, { color, size: 36 });
      svg += text(x + 215, y + 240, talk, { size: 38, bold: true, color: talk === "waits" ? GREY : color });
    };
    svg += text(500, 40, "The same channel", { size: 42, bold: true, color: BAD });
    home(40, 70, "Nia", LINK, "channel 1", "speaks"); home(530, 70, "neighbour", LINK, "channel 1", "waits");
    svg += line([[40, 415], [960, 415]], { color: "#CBD5E1", width: 3 });
    svg += text(500, 465, "Two different channels", { size: 42, bold: true, color: IP });
    home(40, 495, "Nia", LINK, "channel 1", "speaks"); home(530, 495, "neighbour", TCP, "channel 6", "speaks");
    return [svg, 820];
  },
  "byte-lamps": () => {
    let svg = text(500, 48, "23 = 00010111", { size: 48, bold: true });
    [128, 64, 32, 16, 8, 4, 2, 1].forEach((value, n) => {
      const on = Boolean(23 & value), x = 75 + n * 121;
      svg += `<circle cx="${x}" cy="180" r="48" fill="${on ? "#FDE68A" : LIGHT}" stroke="${on ? LINK : GREY}" stroke-width="5"/>` + box(x - 20, 228, 40, 32, "", { color: on ? LINK : GREY, radius: 5 });
      svg += text(x, 180, value, { size: 38, bold: true, color: on ? LINK : GREY });
      svg += text(x, 310, on ? 1 : 0, { size: 54, bold: true, color: on ? LINK : GREY }) + text(x, 370, on ? "on" : "off", { size: 32, color: on ? LINK : GREY });
    });
    svg += text(500, 455, "16 + 4 + 2 + 1 = 23", { size: 48, bold: true, color: LINK });
    return [svg, 510];
  },
  "header-hex": () => {
    const rows = [["45", "00", "00", "36"], ["00", "00", "40", "00"], ["40", "06", "4e", "bb"], ["c0", "a8", "01", "17"], ["c6", "33", "64", "14"]];
    let svg = text(270, 45, "20 bytes", { size: 42, bold: true });
    rows.forEach((row, r) => { const color = r === 3 ? APP : r === 4 ? IP : GREY; row.forEach((byte, c) => (svg += box(20 + c * 125, 90 + r * 105, 115, 90, byte, { color, size: 42 }))); });
    svg += text(545, 240, "other fields:\nlength, checks, …\n(later lessons)", { size: 34, color: GREY, anchor: "start" });
    svg += text(545, 450, "from", { size: 34, color: APP, anchor: "start" }) + text(640, 450, "192.168.1.23", { size: 42, bold: true, color: APP, anchor: "start" });
    svg += text(545, 555, "to", { size: 34, color: IP, anchor: "start" }) + text(640, 555, "198.51.100.20", { size: 42, bold: true, color: IP, anchor: "start" });
    return [svg, 650];
  },
  "dhcp-letter": () => {
    let svg = box(15, 20, 970, 700, "", { color: LINK, fill: "#FFFBEB" }) + text(45, 62, "Frame", { size: 38, bold: true, color: LINK, anchor: "start" });
    svg += text(45, 118, "to ff:ff:ff:ff:ff:ff", { size: 34, anchor: "start", mono: true }) + text(955, 118, "everybody", { size: 34, anchor: "end", bold: true, color: LINK });
    svg += text(45, 164, "from …53:41", { size: 34, anchor: "start", mono: true }) + text(955, 164, "Tom's phone", { size: 34, anchor: "end", bold: true, color: LINK });
    svg += box(45, 200, 910, 495, "", { color: IP, fill: "#F0FDFA" }) + text(75, 242, "IP", { size: 38, bold: true, color: IP, anchor: "start" });
    svg += text(75, 298, "to 255.255.255.255", { size: 34, anchor: "start", mono: true }) + text(925, 298, "everybody", { size: 34, anchor: "end", bold: true, color: IP });
    svg += text(75, 344, "from 0.0.0.0", { size: 34, anchor: "start", mono: true }) + text(925, 344, "no address yet", { size: 34, anchor: "end", bold: true, color: IP });
    svg += box(75, 380, 850, 290, "", { color: TCP, fill: "#F5F3FF" }) + text(105, 422, "UDP", { size: 38, bold: true, color: TCP, anchor: "start" });
    svg += text(105, 476, "to 67, from 68", { size: 34, anchor: "start", mono: true }) + text(895, 476, "server, client", { size: 34, anchor: "end", bold: true, color: TCP });
    svg += box(105, 515, 790, 130, "DISCOVER: who can help 00:00:5e:00:53:41?", { color: APP, size: 34 });
    return [svg, 740];
  },
  "nat-desk": () => {
    let svg = text(190, 45, "inside", { size: 42, bold: true, color: LINK }) + text(810, 45, "outside", { size: 42, bold: true, color: IP });
    [["Nia's laptop", "192.168.1.23", "51000", "40001"], ["Tom's phone", "192.168.1.130", "51000", "40002"], ["Ana's phone", "192.168.1.131", "49812", "40003"]].forEach(([name, address, port, out], n) => {
      const y = 90 + n * 190;
      svg += box(15, y, 350, 160, "", { color: LINK, fill: "#FFFBEB" }) + text(190, y + 35, name, { size: 34, bold: true }) + text(190, y + 80, address, { size: 34, color: LINK, bold: true }) + text(190, y + 125, ": " + port, { size: 36, color: APP, bold: true });
      svg += arrow([[372, y + 80], [430, y + 80]], { color: INK, both: true, width: 7 }) + arrow([[570, y + 80], [628, y + 80]], { color: INK, both: true, width: 7 });
      svg += text(810, y + 95, ": " + out, { size: 40, color: APP, bold: true });
    });
    svg += box(435, 90, 130, 540, "", { color: IP }) + router(500, 290, 45) + text(500, 385, "Bram", { size: 36, bold: true, color: IP });
    svg += box(640, 90, 345, 540, "", { color: IP, fill: "none" }) + text(812, 130, "203.0.113.7", { size: 44, bold: true, color: IP });
    return [svg, 650];
  },
  "v6-bits": () => {
    const strip = (y, count, color, fill) => { let out = ""; for (let n = 0; n < count; n++) out += `<rect x="${20 + n * 30}" y="${y}" width="26" height="40" rx="5" fill="${fill}" stroke="${color}" stroke-width="3"/>`; return out; };
    let svg = text(20, 40, "IPv4: 32 bits", { size: 44, bold: true, anchor: "start", color: LINK }) + strip(80, 32, LINK, "#FDE68A");
    svg += text(20, 200, "IPv6: 128 bits", { size: 44, bold: true, anchor: "start", color: IP });
    svg += strip(240, 32, IP, "#99F6E4") + strip(290, 32, IP, "#99F6E4") + strip(410, 32, APP, "#DBEAFE") + strip(460, 32, APP, "#DBEAFE");
    svg += text(500, 365, "64 bits: which network", { size: 40, bold: true, color: IP }) + text(500, 540, "64 bits: which host", { size: 40, bold: true, color: APP });
    return [svg, 575];
  },
  "five-frames": () => {
    let svg = "";
    [["1", "Nia's laptop", "Bram, inside", "192.168.1.23", true], ["2", "Bram, outside", "provider A", "203.0.113.7", false], ["3", "provider A", "provider B", "203.0.113.7", false], ["5", "Otto's router", "Otto's server", "203.0.113.7", false]].forEach(([link, from, to, ip, first], n) => {
      const y = 15 + n * 225;
      svg += step(45, y + 100, link, INK) + box(95, y, 890, 200, "", { color: LINK, fill: "#FFFBEB" });
      svg += text(120, y + 45, "frame: " + from + " → " + to, { size: 38, bold: true, anchor: "start", color: LINK });
      svg += box(120, y + 70, 840, 110, "", { color: IP, fill: "#F0FDFA" });
      svg += text(145, y + 138, "from", { size: 34, anchor: "start", color: INK }) + text(240, y + 138, ip, { size: 40, bold: true, anchor: "start", color: first ? BAD : IP });
      svg += text(555, y + 138, "to", { size: 34, anchor: "start", color: INK }) + text(605, y + 138, "198.51.100.20", { size: 40, bold: true, anchor: "start", color: IP });
    });
    return [svg, 910];
  },
  "news-wave": () => {
    let svg = "";
    const places = [["West", 165, 190], ["North", 500, 90], ["South", 500, 290], ["East", 835, 190]];
    [["1", [0], []], ["2", [0, 1, 2], [[0, 1], [0, 2]]], ["3", [0, 1, 2, 3], [[1, 3], [2, 3]]]].forEach(([number, know, arrows], n) => {
      const y = n * 390;
      svg += box(10, y + 10, 980, 370, "", { color: GREY, fill: "#FFFFFF" }) + step(55, y + 55, number, INK);
      [[0, 1], [0, 2], [1, 3], [2, 3], [1, 2]].forEach(([a, b]) => { svg += line([[places[a][1], y + places[a][2]], [places[b][1], y + places[b][2]]], { color: "#CBD5E1", width: 5 }); });
      arrows.forEach(([a, b]) => { const [, x1, y1] = places[a], [, x2, y2] = places[b], t = 0.3, u = 0.68; svg += arrow([[x1 + (x2 - x1) * t, y + y1 + (y2 - y1) * t], [x1 + (x2 - x1) * u, y + y1 + (y2 - y1) * u]], { color: TCP, width: 9 }) + text((x1 + x2) / 2, y + (y1 + y2) / 2 + (b === 1 || a === 1 ? -48 : 48), "no. 8", { size: 34, bold: true, color: TCP }); });
      if (n === 2) svg += arrow([[478, y + 140], [478, y + 240]], { color: TCP, width: 8 }) + arrow([[522, y + 240], [522, y + 140]], { color: TCP, width: 8 }) + text(605, y + 190, "no. 8", { size: 34, bold: true, color: TCP });
      places.forEach(([name, x, py], k) => { const on = know.includes(k); svg += box(x - 85, y + py - 42, 170, 84, "", { color: on ? TCP : GREY, fill: on ? "#EDE9FE" : "#F8FAFC", radius: 42 }) + text(x, y + py, name, { size: 40, bold: true, color: on ? TCP : INK }); });
    });
    return [svg, 1170];
  },
  "who-pays": () => {
    const coin = (x, y) => `<circle cx="${x}" cy="${y}" r="26" fill="#FDE68A" stroke="${LINK}" stroke-width="5"/>` + text(x, y, "$", { size: 38, bold: true, color: LINK });
    let svg = box(60, 30, 340, 120, "Large provider 1", { color: IP, size: 38 }) + box(600, 30, 340, 120, "Large provider 2", { color: IP, size: 38 });
    svg += line([[400, 90], [600, 90]], { color: IP, width: 8 }) + text(500, 65, "equal", { size: 36, bold: true, color: IP }) + text(500, 135, "nobody pays", { size: 32, color: IP });
    svg += box(10, 430, 280, 120, "A school", { color: APP, size: 38 }) + box(360, 430, 280, 120, "A company", { color: APP, size: 38 }) + box(710, 430, 280, 120, "Otto's provider", { color: APP, size: 36 });
    [[150, 180], [450, 300], [550, 700], [850, 820]].forEach(([from, to]) => { svg += arrow([[from, 424], [to, 158]], { color: LINK, width: 7 }) + coin((from + to) / 2, 291); });
    return [svg, 570];
  },
  "icmp-note": () => {
    let svg = box(15, 15, 970, 680, "", { color: IP, fill: "#F0FDFA" }) + text(45, 60, "IP packet: the note", { size: 42, bold: true, anchor: "start", color: IP });
    svg += text(45, 125, "from 203.0.113.1", { size: 38, anchor: "start", mono: true }) + text(955, 125, "provider A", { size: 36, anchor: "end", color: IP, bold: true });
    svg += text(45, 175, "to   203.0.113.7", { size: 38, anchor: "start", mono: true }) + text(955, 175, "Bram, for Nia", { size: 36, anchor: "end", color: IP, bold: true });
    svg += box(45, 215, 910, 455, "", { color: BAD, fill: "#FDF2F8" }) + text(75, 262, "ICMP", { size: 42, bold: true, anchor: "start", color: BAD }) + text(75, 320, "type 11: the counter reached 0", { size: 38, anchor: "start" });
    svg += box(75, 360, 850, 285, "", { color: APP, fill: "#EFF6FF", dash: "14 10" }) + text(105, 405, "copy of Pim's first bytes", { size: 40, bold: true, anchor: "start", color: APP });
    svg += text(105, 468, "from 203.0.113.7", { size: 36, anchor: "start", mono: true }) + text(105, 516, "to   198.51.100.20", { size: 36, anchor: "start", mono: true }) + text(105, 590, "port 40001 → port 7000", { size: 36, anchor: "start", mono: true });
    svg += text(900, 492, "which way?", { size: 34, anchor: "end", color: APP, bold: true }) + text(900, 590, "which talk?", { size: 34, anchor: "end", color: APP, bold: true });
    return [svg, 710];
  },
  "udp-bytes": () => {
    const cell = (x, y, value, color, fill, below) => box(x, y, 110, 84, "", { color, fill }) + text(x + 55, y + 42, value, { size: 44, mono: true, bold: true, color }) + (below ? text(x + 55, y + 108, below, { size: 36, color: INK, bold: true }) : "");
    let svg = text(20, 35, "Header: 8 bytes", { size: 42, bold: true, anchor: "start", color: TCP });
    ["c7", "38", "1b", "58", "00", "16", "05", "6a"].forEach((value, n) => { svg += cell(20 + n * 120, 70, value, n < 4 ? TCP : n < 6 ? LINK : GREY, n < 4 ? "#EDE9FE" : n < 6 ? "#FFFBEB" : "#F1F5F9"); });
    [["from port", "51000", TCP], ["to port", "7000", TCP], ["length", "22", LINK], ["checksum", "", GREY]].forEach(([name, value, color], n) => { svg += text(135 + n * 240, 185, name, { size: 34, color }) + text(135 + n * 240, 225, value, { size: 40, bold: true, color }); });
    svg += text(20, 305, "Data: 14 bytes", { size: 42, bold: true, anchor: "start", color: APP });
    ["49 I", "73 s", "20", "74 t", "68 h", "65 e", "72 r", "65 e", "20", "63 c", "61 a", "6b k", "65 e", "3f ?"].forEach((item, n) => { const [value, letter] = item.split(" "); svg += cell(20 + (n % 7) * 138, 340 + Math.floor(n / 7) * 160, value, APP, "#EFF6FF", letter || "space"); });
    return [svg, 650];
  },
  "bike-truck": () => {
    const x = (minute) => 60 + minute * 13.2;
    let svg = text(500, 40, "Same bakery, same party", { size: 42, bold: true });
    const row = (y, name, color, fill, end, load, stay) => {
      svg += text(20, y, name, { size: 40, bold: true, anchor: "start", color });
      svg += line([[x(0), y + 60], [x(60), y + 60]], { color: "#CBD5E1", width: 14 }) + arrow([[x(0), y + 60], [x(end) - 8, y + 60]], { color, width: 14 });
      svg += box(stay, y + 100, load.length * 24 + 40, 74, load, { color, fill, size: 38 });
    };
    row(110, "Bicycle", APP, "#EFF6FF", 10, "1 slice after 10 minutes", 20);
    row(330, "Truck", LINK, "#FFFBEB", 60, "10,000 slices after 60 minutes", 220);
    svg += line([[x(0), 560], [x(60), 560]], { color: INK, width: 5 });
    [0, 10, 20, 30, 40, 50, 60].forEach((minute) => { svg += line([[x(minute), 548], [x(minute), 572]], { color: INK, width: 5 }) + text(x(minute), 605, String(minute), { size: 36 }); });
    svg += text(500, 655, "minutes", { size: 36 });
    return [svg, 690];
  },
  "receive-buffer": () => {
    let svg = text(500, 42, "Nia's buffer: 8,000 bytes", { size: 44, bold: true });
    svg += arrow([[985, 190], [905, 190]], { color: APP, width: 14 }) + text(945, 130, "in", { size: 38, bold: true, color: APP });
    svg += arrow([[95, 190], [15, 190]], { color: KERNEL, width: 14 }) + text(55, 130, "out", { size: 38, bold: true, color: KERNEL });
    svg += box(105, 110, 490, 160, "", { color: APP, fill: "#DBEAFE" }) + box(595, 110, 300, 160, "", { color: TCP, fill: "#FFFFFF", dash: "14 10" });
    svg += text(350, 165, "5,000", { size: 52, bold: true, color: APP }) + text(350, 222, "waiting to be read", { size: 36, color: APP });
    svg += text(745, 165, "3,000", { size: 52, bold: true, color: TCP }) + text(745, 222, "free", { size: 36, color: TCP });
    svg += arrow([[745, 280], [745, 365]], { color: TCP, width: 8 });
    svg += box(330, 370, 640, 110, "", { color: TCP, fill: "#EDE9FE" }) + text(650, 425, "answer: window 3000", { size: 44, bold: true, color: TCP, mono: true });
    svg += text(20, 340, "The program", { size: 36, bold: true, anchor: "start", color: KERNEL }) + text(20, 385, "reads here", { size: 36, anchor: "start", color: KERNEL });
    svg += text(650, 520, "\u201cYou may send this much, not more.\u201d", { size: 36 });
    return [svg, 550];
  },
  "real-sawtooth": () => {
    const data = [[0.12,54],[0.23,47],[0.32,47],[0.44,24],[0.54,27],[0.64,30],[0.73,32],[0.83,35],[0.94,37],[1.04,39],[1.14,41],[1.23,43],[1.33,45],[1.43,47],[1.52,26],[1.62,27],[1.72,29],[1.82,32],[1.91,34],[2.02,37],[2.12,39],[2.22,41],[2.32,43],[2.42,45],[2.52,47],[2.62,45],[2.72,25],[2.82,28],[2.92,31],[3.02,33],[3.12,36],[3.22,38],[3.32,40],[3.42,41],[3.52,43],[3.62,45],[3.72,47],[3.82,27],[3.91,26],[4.02,29],[4.12,32],[4.22,34],[4.32,37],[4.41,39],[4.52,41],[4.62,43],[4.72,45],[4.82,47],[4.92,31],[5.02,26],[5.12,29],[5.22,31],[5.34,34],[5.45,37],[5.55,39],[5.64,41],[5.75,43],[5.85,44],[5.94,46],[6.05,36],[6.14,25],[6.25,28],[6.34,31],[6.46,33],[6.56,36],[6.66,38],[6.76,40],[6.86,42],[6.97,44],[7.06,46],[7.16,48],[7.26,24],[7.36,27],[7.45,30],[7.55,32],[7.65,35],[7.76,37],[7.86,39],[7.96,41]];
    const x = (second) => 110 + second * 107, y = (size) => 500 - size * 6.6;
    let svg = text(500, 42, "Measured, not invented", { size: 44, bold: true });
    svg += line([[110, 85], [110, 500], [985, 500]], { color: INK, width: 5 });
    [0, 20, 40, 60].forEach((size) => { svg += line([[100, y(size)], [120, y(size)]], { color: INK, width: 4 }) + text(90, y(size), String(size), { size: 34, anchor: "end" }); });
    svg += line([[110, y(47)], [970, y(47)]], { color: BAD, width: 4, dash: true }) + text(970, y(47) - 28, "here the queue is full", { size: 34, bold: true, color: BAD, anchor: "end" });
    svg += line(data.map(([second, size]) => [x(second), y(size)]), { color: TCP, width: 7 });
    svg += text(545, y(11), "each fall: cut to half", { size: 36, bold: true, color: TCP });
    svg += text(545, 590, "seconds", { size: 36 }) + `<g transform="rotate(-90 25 320)">${text(25, 320, "segments on the road", { size: 34 })}</g>`;
    [0, 2, 4, 6, 8].forEach((second) => { svg += text(x(second), 540, String(second), { size: 34 }); });
    return [svg, 620];
  },
  "fair-shares": () => {
    const rounds = [["full", 36, 4], ["loss: half", 18, 2], ["10 trips later", 28, 12], ["loss: half", 14, 6], ["10 trips later", 24, 16], ["loss: half", 12, 8], ["10 trips later", 22, 18]];
    let svg = text(305, 40, "Lena", { size: 40, bold: true, anchor: "start", color: LINK }) + text(975, 40, "Nia", { size: 40, bold: true, anchor: "end", color: APP });
    rounds.forEach(([name, lena, nia], n) => {
      const y = 75 + n * 88, unit = 16.75;
      svg += text(285, y + 35, name, { size: 34, anchor: "end", bold: name.startsWith("loss"), color: name.startsWith("loss") ? BAD : INK });
      svg += box(305, y, lena * unit, 70, String(lena), { color: LINK, fill: "#FFFBEB", size: 38, radius: 6 });
      svg += box(975 - nia * unit, y, nia * unit, 70, String(nia), { color: APP, fill: "#EFF6FF", size: nia < 3 ? 30 : 38, radius: 6 });
    });
    return [svg, 700];
  },
  "no-brakes": () => {
    const data = [9.4, 9.6, 9.5, 9.6, 0.6, 0.1, 0.2, 0.1, 7.2, 9.6];
    let svg = text(500, 42, "A polite download meets a rude sender", { size: 40, bold: true });
    svg += box(110 + 4 * 86, 85, 4 * 86, 425, "", { color: BAD, fill: "#FDF2F8", stroke: 3, radius: 6 }) + text(110 + 6 * 86, 120, "rude sender is on", { size: 34, bold: true, color: BAD });
    data.forEach((value, n) => { const h = Math.max(4, value * 34); svg += box(122 + n * 86, 510 - h, 62, h, "", { color: TCP, fill: "#EDE9FE", stroke: 4, radius: 4 }) + text(153 + n * 86, 510 - h - 24, String(value), { size: 34, bold: true, color: TCP }); });
    svg += line([[110, 85], [110, 510], [980, 510]], { color: INK, width: 5 });
    [0, 4, 8, 12, 16, 20].forEach((second) => { svg += text(110 + second * 43, 545, String(second), { size: 34 }); });
    svg += text(545, 590, "seconds", { size: 36 }) + `<g transform="rotate(-90 55 300)">${text(55, 300, "download, Mbit/s", { size: 34 })}</g>`;
    return [svg, 620];
  },
  "cloakroom": () => {
    let svg = box(15, 15, 970, 210, "", { color: APP, fill: "#EFF6FF" }) + text(40, 50, "The programs", { size: 38, bold: true, anchor: "start", color: APP });
    svg += box(15, 330, 970, 330, "", { color: KERNEL, fill: "#F7FEE7" }) + text(40, 630, "The kernel: only Kit can go here", { size: 38, bold: true, anchor: "start", color: KERNEL });
    const program = (x, name, numbers) => { svg += box(x, 80, 280, 125, "", { color: APP, fill: "#FFFFFF" }) + text(x + 140, 110, name, { size: 36, bold: true }); numbers.forEach((n, k) => { svg += box(x + 140 - numbers.length * 45 + k * 90 + 10, 138, 70, 56, String(n), { color: LINK, fill: "#FFFBEB", size: 38 }); }); };
    program(40, "Cake program", [3]); program(360, "Browser", [3, 4]); program(680, "Mail", [3]);
    const shelf = (x, name, port) => { svg += box(x, 360, 220, 220, "", { color: KERNEL, fill: "#FFFFFF" }) + text(x + 110, 392, name, { size: 34, bold: true, color: KERNEL }) + text(x + 110, 432, port, { size: 34, mono: true }) + box(x + 15, 460, 190, 48, "shelf out", { size: 32, color: GREY, fill: "#F1F5F9", stroke: 3 }) + box(x + 15, 518, 190, 48, "shelf in", { size: 32, color: GREY, fill: "#F1F5F9", stroke: 3 }); };
    shelf(30, "socket", "51000"); shelf(270, "socket", "51002"); shelf(510, "socket", "51003"); shelf(750, "socket", "51007");
    [[180, 140], [455, 380], [545, 620], [820, 860]].forEach(([from, to]) => { svg += arrow([[from, 200], [to, 354]], { color: LINK, width: 7 }); });
    return [svg, 680];
  },
  "one-door-many-tables": () => {
    let svg = "";
    svg += text(500, 40, "Three guests, one port", { size: 42, bold: true });
    const guest = (x, who, address, port) => { svg += box(x, 75, 300, 150, "", { color: APP, fill: "#EFF6FF" }) + text(x + 150, 108, who, { size: 36, bold: true, color: APP }) + text(x + 150, 152, address, { size: 32, mono: true }) + text(x + 150, 195, port, { size: 38, mono: true, bold: true, color: TCP }); };
    guest(20, "Nia", "203.0.113.7", "40001"); guest(350, "Tom's phone", "203.0.113.7", "40002"); guest(680, "A stranger", "192.0.2.88", "51000");
    svg += box(15, 300, 970, 460, "", { color: KERNEL, fill: "#F7FEE7" }) + text(40, 727, "Otto's server, 198.51.100.20", { size: 38, bold: true, anchor: "start", color: KERNEL });
    svg += box(40, 580, 920, 105, "", { color: GREY, fill: "#FFFFFF", dash: true }) + text(500, 615, "The door: port 7000, LISTEN", { size: 38, bold: true }) + text(500, 658, "only says: next, please. It carries no data", { size: 32, color: GREY });
    const table = (x, name, port) => { svg += box(x, 340, 280, 215, "", { color: KERNEL, fill: "#FFFFFF" }) + text(x + 140, 375, name, { size: 38, bold: true, color: KERNEL }) + text(x + 140, 420, "here: 7000", { size: 34, mono: true }) + text(x + 140, 462, "there: " + port, { size: 34, mono: true, color: TCP, bold: true }) + box(x + 20, 490, 115, 48, "out", { size: 32, color: GREY, fill: "#F1F5F9", stroke: 3 }) + box(x + 145, 490, 115, 48, "in", { size: 32, color: GREY, fill: "#F1F5F9", stroke: 3 }); };
    table(40, "Table 1", "40001"); table(360, "Table 2", "40002"); table(680, "Table 3", "51000");
    [[170, 180], [500, 500], [830, 820]].forEach(([from, to]) => { svg += arrow([[from, 232], [to, 334]], { color: APP, width: 7, both: true }); });
    return [svg, 775];
  },
  "one-waiter-or-helpers": () => {
    let svg = "";
    const bar = (x, y, w, label, color, fill) => { svg += box(x, y, w, 58, label, { color, fill, size: 32, radius: 8 }); };
    const X = (s) => 220 + s * 145;
    const axis = (y) => { svg += line([[220, y], [960, y]], { color: GREY, width: 3 }); [0, 1, 2, 3, 4, 5].forEach((s) => { svg += line([[X(s), y - 8], [X(s), y + 8]], { color: GREY, width: 3 }) + text(X(s), y + 32, s + " s", { size: 32, color: GREY }); }); };
    svg += text(20, 40, "One after the other", { size: 40, bold: true, anchor: "start" });
    svg += text(20, 105, "Guest 1", { size: 34, anchor: "start" }) + text(20, 180, "Guest 2", { size: 34, anchor: "start" });
    bar(X(0), 76, 725, "at the table, says nothing", BAD, "#FDF2F8"); bar(X(0), 151, 725, "stands in the line", GREY, "#F1F5F9"); svg += box(X(5) + 2, 151, 28, 58, "", { color: IP, fill: "#0F766E", radius: 4 });
    axis(235);
    svg += text(20, 345, "A helper for each guest", { size: 40, bold: true, anchor: "start" });
    svg += text(20, 410, "Guest 1", { size: 34, anchor: "start" }) + text(20, 485, "Guest 2", { size: 34, anchor: "start" });
    bar(X(0), 381, 725, "at the table, says nothing", BAD, "#FDF2F8"); svg += box(X(0), 456, 28, 58, "", { color: IP, fill: "#0F766E", radius: 4 }) + text(X(0) + 50, 485, "answered after 0.003 seconds", { size: 34, anchor: "start", color: IP, bold: true });
    axis(540);
    svg += box(220, 605, 28, 44, "", { color: IP, fill: "#0F766E", radius: 4 }) + text(265, 628, "the moment guest 2 gets an answer", { size: 34, anchor: "start", color: IP });
    return [svg, 670];
  },
  "who-works-when": () => {
    let svg = "";
    const lanes = [["The card", LINK, "#FFFBEB"], ["The kernel", KERNEL, "#F7FEE7"], ["Otto's program", APP, "#EFF6FF"], ["A backup", GREY, "#F1F5F9"]];
    lanes.forEach(([name, color], k) => { svg += text(15, 90 + k * 125, name, { size: 36, bold: true, anchor: "start", color }) + line([[15, 145 + k * 125], [985, 145 + k * 125]], { color: "#CBD5E1", width: 2 }); });
    const work = (lane, from, to, label, number) => { const [, color, fill] = lanes[lane]; const y = 48 + lane * 125; svg += box(from, y, to - from, 84, label, { color, fill, size: 32, radius: 8 }); if (number) svg += step(from + 4, y - 2, number, color); };
    work(3, 300, 535, "computes", null);
    work(0, 340, 505, "fills ring", 1);
    work(1, 540, 720, "opens Pim", 2);
    work(3, 725, 775, "", null);
    work(2, 780, 970, "reads", 3);
    svg += arrow([[508, 90], [622, 90], [622, 166]], { color: BAD, width: 6 }) + text(640, 90, "interrupt", { size: 32, bold: true, color: BAD, anchor: "start" });
    svg += arrow([[722, 215], [860, 215], [860, 290]], { color: BAD, width: 6 }) + text(878, 215, "wake", { size: 32, bold: true, color: BAD, anchor: "start" });
    svg += text(315, 340, "asleep", { size: 32, color: GREY, anchor: "start" });
    svg += arrow([[300, 565], [985, 565]], { color: GREY, width: 4 }) + text(300, 600, "time", { size: 32, color: GREY, anchor: "start" });
    return [svg, 625];
  },
  "room-in-front": () => {
    let svg = "";
    const widths = { eth: 150, ip: 150, tcp: 150, data: 300 };
    const rows = [["1", "Socket", ["", "", "", "data"]], ["2", "TCP", ["", "", "tcp", "data"]], ["3", "IP", ["", "ip", "tcp", "data"]], ["4", "Ethernet", ["eth", "ip", "tcp", "data"]]];
    svg += text(500, 36, "One place in memory, four moments", { size: 40, bold: true });
    rows.forEach(([number, who, cells], k) => {
      const y = 85 + k * 125; svg += step(38, y + 40, number, KERNEL) + text(72, y + 40, who, { size: 32, bold: true, anchor: "start" });
      const left = 230; svg += box(left, y, 750, 80, "", { color: GREY, fill: "#F8FAFC", dash: true, radius: 6, stroke: 3 });
      const names = { tcp: ["TCP, 20", TCP, "#F5F3FF"], ip: ["IP, 20", IP, "#F0FDFA"], eth: ["MAC, 14", LINK, "#FFFBEB"], data: ["Yes. One slice.", APP, "#EFF6FF"] };
      const order = ["eth", "ip", "tcp", "data"]; let x = left;
      cells.forEach((cell, c) => { const w = widths[order[c]]; if (cell) { const [label, color, fill] = names[cell]; svg += box(x, y, w, 80, label, { color, fill, size: 32, radius: 6 }); } x += w; });
      const empty = cells.filter((cell) => !cell).length; if (empty) svg += text(left + empty * 75, y + 40, empty === 1 ? "empty" : "empty room", { size: 32, color: GREY });
    });
    svg += arrow([[640, 590], [240, 590]], { color: KERNEL, width: 7 }) + text(660, 590, "it grows to the front", { size: 32, color: KERNEL, bold: true, anchor: "start" });
    return [svg, 625];
  },
  "longer-line": () => {
    let svg = text(500, 34, "How long guests waited, second by second", { size: 40, bold: true });
    const waits = [0.29, 0.84, 1.4, 1.95, 2.51, 3.06, 3.61, 4.16, 4.72]; const base = 545; const Y = (s) => base - s * 84;
    [1, 2, 3, 4, 5].forEach((s) => { svg += line([[110, Y(s)], [985, Y(s)]], { color: s === 5 ? BAD : "#CBD5E1", width: s === 5 ? 5 : 2, dash: s === 5 }) + text(55, Y(s), s + " s", { size: 32, color: s === 5 ? BAD : GREY }); });
    svg += text(125, Y(5) - 28, "here a guest gives up", { size: 32, bold: true, color: BAD, anchor: "start" });
    waits.forEach((w, k) => { svg += box(125 + k * 86, Y(w), 66, w * 84, "", { color: KERNEL, fill: "#ECFCCB", radius: 4 }); });
    svg += box(125 + 9 * 86, Y(5), 66, 5 * 84, "", { color: BAD, fill: "#FDF2F8", radius: 4 });
    svg += line([[110, base], [985, base]], { color: INK, width: 4 });
    for (let k = 0; k < 10; k += 1) svg += text(158 + k * 86, base + 30, String(k + 1), { size: 32 });
    svg += text(545, base + 74, "second in which the guest came", { size: 32, color: GREY });
    return [svg, 645];
  },
  "narrow-places": () => {
    let svg = "";
    const place = (y, inset, number, name, full, stop, color, fill) => { svg += box(45 + inset, y, 450 - inset * 2, 100, "", { color, fill }) + step(45 + inset, y + 6, number, color) + text(270, y + 34, name, { size: 36, bold: true, color }) + text(270, y + 72, full, { size: 32 }) + text(520, y + 34, "Stop it here:", { size: 30, color: GREY, anchor: "start" }) + text(520, y + 72, stop, { size: 32, bold: true, anchor: "start" }); };
    place(20, 0, 1, "The link", "full of bits", "at the provider, before it", LINK, "#FFFBEB");
    place(165, 18, 2, "The ring", "full of frames", "refuse early, little work", KERNEL, "#F7FEE7");
    place(310, 36, 3, "Half-open list", "full of SYNs", "SYN cookies", TCP, "#F5F3FF");
    place(455, 54, 4, "Accept queue", "full of guests", "a faster program", TCP, "#F5F3FF");
    place(600, 72, 5, "The program", "too much work", "a second server", APP, "#EFF6FF");
    [120, 265, 410, 555].forEach((y) => { svg += arrow([[270, y + 3], [270, y + 41]], { color: GREY, width: 7 }); });
    return [svg, 720];
  },
  "two-staircases": () => {
    let svg = box(15, 15, 970, 640, "", { color: KERNEL, fill: "#F7FEE7" }) + text(40, 625, "Otto's server", { size: 36, bold: true, anchor: "start", color: KERNEL });
    svg += box(520, 45, 440, 430, "", { color: TCP, fill: "#F5F3FF" }) + text(740, 75, "Virtual machine", { size: 36, bold: true, color: TCP });
    const floor = (x, y, w, label, color, fill) => { svg += box(x, y, w, 66, label, { color, fill, size: 32, radius: 8 }); };
    floor(600, 105, 280, "The shop", APP, "#EFF6FF"); floor(600, 195, 280, "Inner kernel: TCP", TCP, "#FFFFFF"); floor(600, 285, 280, "Inner kernel: IP", TCP, "#FFFFFF"); floor(600, 375, 280, "Card of software", LINK, "#FFFBEB");
    floor(60, 105, 330, "A normal program", APP, "#EFF6FF"); floor(60, 285, 330, "Outer kernel: TCP, IP", KERNEL, "#FFFFFF");
    floor(230, 510, 440, "Bridge, in the outer kernel", KERNEL, "#ECFCCB"); 
    svg += box(230, 720, 440, 70, "The real network card", { color: LINK, fill: "#FFFBEB", size: 34 });
    [[740, 372, 354], [740, 282, 264], [740, 192, 174]].forEach(([x, from, to]) => { svg += arrow([[x, from], [x, to]], { color: BAD, width: 8 }); });
    svg += arrow([[450, 717], [450, 582]], { color: BAD, width: 8 }) + arrow([[674, 543], [740, 543], [740, 447]], { color: BAD, width: 8 });
    svg += arrow([[300, 507], [225, 507], [225, 357]].slice(1), { color: GREY, width: 6 }) + arrow([[225, 282], [225, 177]], { color: GREY, width: 6 });
    svg += step(415, 680, "1", BAD) + step(705, 580, "2", BAD) + step(918, 318, "3", BAD) + step(918, 228, "4", BAD) + step(918, 138, "5", BAD);
    return [svg, 805];
  },
  "reading-dig": () => {
    let svg = box(15, 15, 970, 575, "", { color: GREY, fill: "#F8FAFC", stroke: 3 });
    const mono = (y, value, color = INK, bold = false) => { svg += text(40, y, value, { size: 34, mono: true, anchor: "start", color, bold }); };
    mono(60, "$ dig cake.example.com", GREY);
    mono(130, "status:"); svg += box(195, 100, 200, 60, "", { color: KERNEL, fill: "#ECFCCB", radius: 8 }); svg += text(295, 130, "NOERROR", { size: 34, mono: true, bold: true, color: KERNEL });
    mono(270, "cake.example.com."); svg += box(395, 240, 100, 60, "", { color: LINK, fill: "#FFFBEB", radius: 8 }) + text(445, 270, "200", { size: 34, mono: true, bold: true, color: LINK }); svg += text(520, 270, "IN", { size: 34, mono: true, anchor: "start" }) + box(580, 240, 60, 60, "", { color: TCP, fill: "#F5F3FF", radius: 8 }) + text(610, 270, "A", { size: 34, mono: true, bold: true, color: TCP }) + text(660, 270, "198.51.100.20", { size: 34, mono: true, anchor: "start", bold: true, color: APP });
    mono(420, "Query time: 21 msec");
    mono(500, "SERVER:"); svg += box(195, 470, 230, 60, "", { color: BAD, fill: "#FDF2F8", radius: 8 }) + text(310, 500, "192.0.2.53", { size: 34, mono: true, bold: true, color: BAD });
    svg += step(430, 130, "1", KERNEL) + text(465, 130, "it worked", { size: 32, color: KERNEL, bold: true, anchor: "start" });
    svg += step(445, 325, "2", LINK) + text(412, 327, "seconds left", { size: 32, color: LINK, bold: true, anchor: "end" }) + step(610, 325, "3", TCP) + text(645, 327, "kind of record", { size: 32, color: TCP, bold: true, anchor: "start" });
    svg += step(455, 500, "4", BAD) + text(490, 500, "who has answered", { size: 32, color: BAD, bold: true, anchor: "start" });
    return [svg, 605];
  },
  "request-response": () => {
    let svg = "";
    const row = (x, y, w, h, value, color, fill) => { svg += box(x, y, w, h, "", { color, fill, radius: 6, stroke: 3 }); value.forEach((v, k) => { svg += text(x + 18, y + 30 + k * 42, v, { size: 32, mono: true, anchor: "start" }); }); };
    svg += text(20, 32, "The question", { size: 40, bold: true, anchor: "start", color: APP }) + text(20, 412, "The answer", { size: 40, bold: true, anchor: "start", color: KERNEL });
    row(20, 65, 640, 62, ["GET /today HTTP/1.1"], APP, "#DBEAFE"); row(20, 137, 640, 104, ["Host: cake.example.com", "Accept-Language: en"], TCP, "#F5F3FF"); row(20, 251, 640, 50, [""], BAD, "#FDF2F8");
    svg += text(340, 276, "an empty line", { size: 32, color: BAD, bold: true });
    row(20, 445, 640, 62, ["HTTP/1.1 200 OK"], KERNEL, "#ECFCCB"); row(20, 517, 640, 104, ["Content-Type: text/html", "Content-Length: 80"], TCP, "#F5F3FF"); row(20, 631, 640, 50, [""], BAD, "#FDF2F8"); row(20, 691, 640, 62, ["<h1>Cake today</h1> ..."], LINK, "#FFFBEB");
    svg += text(340, 656, "an empty line", { size: 32, color: BAD, bold: true });
    const note = (y, number, value, color) => { svg += step(700, y, number, color) + text(735, y, value, { size: 34, bold: true, color, anchor: "start" }); };
    note(96, "1", "what I want", APP); note(189, "2", "remarks", TCP); note(276, "3", "that was all", BAD); note(476, "4", "how it went", KERNEL); note(569, "2", "remarks", TCP); note(722, "5", "the thing", LINK);
    return [svg, 775];
  },
  "four-ways": () => {
    let svg = text(20, 34, "One page, 30 small pictures", { size: 40, bold: true, anchor: "start" });
    const rows = [["A new connection each time", 1240, 1284, BAD, "#FDF2F8"], ["One connection, one by one", 640, 660, LINK, "#FFFBEB"], ["Six connections", 160, 171, TCP, "#F5F3FF"], ["All questions at once", 60, 82, IP, "#F0FDFA"]];
    rows.forEach(([name, planned, measured, color, fill], k) => { const y = 80 + k * 140; svg += text(20, y + 14, name, { size: 34, bold: true, anchor: "start", color }); svg += box(20, y + 38, measured * 0.55, 62, "", { color, fill, radius: 6 }); svg += line([[20 + planned * 0.55, y + 32], [20 + planned * 0.55, y + 106]], { color: INK, width: 5 }); svg += text(Math.max(20 + measured * 0.55 + 18, 60), y + 69, measured + " ms", { size: 36, bold: true, anchor: "start" }); });
    svg += line([[26, 650], [26, 690]], { color: INK, width: 5 }) + text(45, 670, "calculated", { size: 32, anchor: "start" }) + box(300, 652, 50, 36, "", { color: GREY, fill: "#F1F5F9", radius: 4 }) + text(365, 670, "measured", { size: 32, anchor: "start" });
    return [svg, 705];
  },
  "same-bytes": () => {
    let svg = text(20, 34, "One request, seen by two people", { size: 42, bold: true, anchor: "start" });
    svg += box(20, 70, 960, 340, "", { color: BAD, fill: "#FDF2F8" }) + text(45, 108, "On the way: what Mallory can record", { size: 36, bold: true, anchor: "start", color: BAD });
    svg += box(45, 140, 210, 62, "17 03 03 00 71", { size: 28, bold: true, color: INK, fill: "#FFFFFF", radius: 6 }) + text(275, 171, "the only open part: a piece with 113 bytes", { size: 30, anchor: "start" });
    ["d0 d3 2f 32 b8 58 f5 44 62 95 45 59 c7 54 ad 64", "a0 3e 42 69 66 75 e8 c3 eb c0 23 ab 0d 1b 00 06", "a2 b1 40 74 92 64 5e 0a … and so on"].forEach((row, k) => { svg += text(45, 245 + k * 52, row, { size: 36, anchor: "start", color: BAD }); });
    svg += arrow([[500, 415], [500, 495]], { color: IP, width: 6 }) + text(530, 455, "with the key", { size: 34, bold: true, anchor: "start", color: IP });
    svg += box(20, 505, 960, 210, "", { color: IP, fill: "#F0FDFA" }) + text(45, 543, "At the end: what the server reads", { size: 36, bold: true, anchor: "start", color: IP });
    svg += text(45, 605, "GET /secret-cake HTTP/1.1", { size: 38, bold: true, anchor: "start" }) + text(45, 662, "Host: cake.example.com", { size: 38, anchor: "start" });
    return [svg, 735];
  },
  "jumping-numbers": () => {
    const rest = [5, 2, 10, 4, 20, 8, 17, 16, 11, 9, 22, 18, 21, 13, 19, 3, 15, 6, 7, 12, 14, 1];
    let svg = text(20, 34, "5 × 5 × 5 …, and only the rest after dividing by 23", { size: 38, bold: true, anchor: "start" });
    rest.forEach((value, k) => { const x = 20 + k * 44; const mark = k === 5 || k === 14; svg += box(x, 480 - value * 16, 36, value * 16, "", { color: mark ? (k === 5 ? APP : TCP) : GREY, fill: mark ? (k === 5 ? "#DBEAFE" : "#EDE9FE") : "#F1F5F9", radius: 4 }); svg += text(x + 18, 460 - value * 16, String(value), { size: 30, bold: mark, color: mark ? (k === 5 ? APP : TCP) : INK }); if (k % 2 === 0 || mark) svg += text(x + 18, 508, String(k + 1), { size: 30, bold: mark, color: mark ? (k === 5 ? APP : TCP) : GREY }); });
    svg += text(20, 560, "Below: how many fives. Above: the rest.", { size: 34, anchor: "start" });
    svg += text(20, 615, "Nia: 6 fives, rest 8", { size: 36, bold: true, anchor: "start", color: APP }) + text(520, 615, "Otto: 15 fives, rest 19", { size: 36, bold: true, anchor: "start", color: TCP });
    svg += text(20, 672, "No pattern: from the 8, nobody can see the 6.", { size: 36, bold: true, anchor: "start", color: BAD });
    return [svg, 700];
  },
  "certificate-card": () => {
    let svg = box(20, 20, 960, 690, "", { color: KERNEL, fill: "#FCFDF5", width: 5 }) + text(500, 66, "Certificate", { size: 48, bold: true, color: KERNEL });
    const rows = [["1", "Name", "cake.example.com", APP], ["2", "Public key of the owner", "04 7a c1 … (everybody may know it)", TCP], ["3", "Valid", "20 Nov 2026 to 18 Feb 2027", LINK], ["4", "Signed by", "Example Web CA", IP]];
    rows.forEach(([number, title, value, color], k) => { const y = 115 + k * 108; svg += box(45, y, 66, 84, number, { size: 40, bold: true, color, fill: "#FFFFFF" }) + text(135, y + 22, title, { size: 32, anchor: "start", color }) + text(135, y + 64, value, { size: 38, bold: true, anchor: "start" }); });
    svg += box(45, 560, 910, 125, "", { color: BAD, fill: "#FDF2F8" }) + text(70, 598, "5  Signature of the CA over 1, 2, 3 and 4", { size: 36, bold: true, anchor: "start", color: BAD }) + text(70, 648, "Change one letter above, and it does not fit any more.", { size: 34, anchor: "start" });
    return [svg, 730];
  },
  "greeting-race": () => {
    let svg = text(20, 34, "From the click to the first byte, round trip 250 ms", { size: 38, bold: true, anchor: "start" });
    const scale = 1.2;
    const lane = (y, title, color, fill, parts, total) => { svg += text(20, y, title, { size: 36, bold: true, anchor: "start", color }); let x = 20; for (const [name, ms, useful] of parts) { svg += box(x, y + 28, ms * scale, 96, "", { color: useful ? IP : color, fill: useful ? "#F0FDFA" : fill, radius: 6 }) + text(x + ms * scale / 2, y + 77, name, { size: 32, bold: true, color: useful ? IP : color }); x += ms * scale; } svg += text(20, y + 160, "measured: " + total, { size: 36, bold: true, anchor: "start" }); };
    lane(95, "HTTP/1.1 with TCP and TLS 1.3", LINK, "#FFFBEB", [["TCP hello", 250, false], ["TLS hello", 250, false], ["GET, answer", 250, true]], "759 ms");
    lane(325, "HTTP/3 with QUIC", TCP, "#F5F3FF", [["both hellos", 250, false], ["GET, answer", 250, true]], "514 ms");
    svg += line([[640, 350], [640, 465]], { color: BAD, width: 4, dash: "10 8" }) + text(660, 385, "one round trip", { size: 32, bold: true, anchor: "start", color: BAD }) + text(660, 425, "less", { size: 32, bold: true, anchor: "start", color: BAD });
    return [svg, 520];
  },
  "open-and-locked": () => {
    let svg = text(20, 34, "What can a box on the road read?", { size: 42, bold: true, anchor: "start" });
    const column = (x, title, color, rows) => { svg += text(x + 235, 95, title, { size: 38, bold: true, color }); rows.forEach(([name, open], k) => { const y = 125 + k * 82; svg += box(x, y, 470, 72, name, { size: 33, bold: open, color: open ? INK : "#475569", fill: open ? "#FEF9C3" : "#E2E8F0", radius: 6 }); }); };
    column(20, "TCP with TLS", LINK, [["Addresses", true], ["Ports", true], ["Number of the byte", true], ["Answers (ACK)", true], ["Free space (window)", true], ["Hello and goodbye", true], ["HTTP", false]]);
    column(510, "QUIC", TCP, [["Addresses", true], ["Ports", true], ["Connection ID", true], ["Number of the packet", false], ["Answers and free space", false], ["Streams and goodbye", false], ["HTTP", false]]);
    svg += box(20, 715, 60, 44, "", { color: INK, fill: "#FEF9C3", radius: 6 }) + text(95, 737, "open", { size: 34, anchor: "start" }) + box(260, 715, 60, 44, "", { color: GREY, fill: "#E2E8F0", radius: 6 }) + text(335, 737, "encrypted", { size: 34, anchor: "start" });
    return [svg, 780];
  },
  "envelope-letter": () => {
    let svg = box(20, 20, 960, 270, "", { color: LINK, fill: "#FFFBEB" }) + text(45, 60, "The envelope: only the servers see it", { size: 38, bold: true, anchor: "start", color: LINK });
    svg += text(45, 130, "MAIL FROM:", { size: 34, anchor: "start" }) + text(290, 130, "x@mallory.example", { size: 38, bold: true, anchor: "start", color: BAD }) + text(45, 180, "failures go back to here", { size: 32, anchor: "start" });
    svg += text(45, 245, "RCPT TO:", { size: 34, anchor: "start" }) + text(290, 245, "nia@example.net", { size: 38, bold: true, anchor: "start" });
    svg += box(100, 330, 880, 400, "", { color: APP, fill: "#EFF6FF" }) + text(125, 370, "The letter: this is what Nia sees", { size: 38, bold: true, anchor: "start", color: APP });
    [["From:", "orders@example.com", BAD], ["To:", "nia@example.net", INK], ["Subject:", "Your birthday cake …", INK]].forEach(([name, value, color], k) => { svg += text(125, 440 + k * 56, name, { size: 34, anchor: "start" }) + text(290, 440 + k * 56, value, { size: 38, bold: true, anchor: "start", color }); });
    svg += line([[125, 590], [955, 590]], { color: GREY, width: 3 }) + text(125, 635, "…cannot be baked before you have", { size: 36, anchor: "start" }) + text(125, 685, "paid. Please click here.", { size: 36, anchor: "start" });
    return [svg, 750];
  },
  "eleven-knocks": () => {
    let svg = text(20, 34, "Eleven attempts, without and with the guard", { size: 40, bold: true, anchor: "start" });
    svg += text(715, 92, "without", { size: 32, bold: true, color: GREY }) + text(890, 92, "with", { size: 32, bold: true, color: IP });
    const rows = [["Internet", "web page", true], ["Internet", "mail server", true], ["Internet", "web server, repairs (22)", false], ["Internet", "oven", false], ["Web server", "its neighbour, repairs (22)", true], ["Web server", "oven", false], ["Inside", "web server, repairs (22)", true], ["Inside", "internet", true], ["Visitors", "web page", true], ["Visitors", "internet", true], ["Visitors", "oven", false]];
    rows.forEach(([from, to, open], k) => { const y = 120 + k * 56; svg += box(20, y, 960, 50, "", { color: "#E2E8F0", fill: k % 2 ? "#FFFFFF" : "#F8FAFC", radius: 4, stroke: 2 }); svg += text(35, y + 26, from, { size: 32, bold: true, anchor: "start" }) + text(215, y + 26, "→ " + to, { size: 32, anchor: "start" }); svg += text(715, y + 26, "open", { size: 32, color: INK }) + text(890, y + 26, open ? "open" : "silence", { size: 32, bold: true, color: open ? IP : BAD }); });
    return [svg, 750];
  },
  "slow-question": () => {
    let svg = text(20, 34, "One slow question, 100 quick ones, three servers", { size: 38, bold: true, anchor: "start" });
    const lane = (y, title, color, rows, note) => { svg += text(20, y, title, { size: 36, bold: true, anchor: "start", color }); rows.forEach(([name, count, slow], k) => { const x = 20 + k * 325; svg += box(x, y + 28, 305, 105, name + "\n" + count, { size: 32, bold: true, color: slow ? BAD : color, fill: slow ? "#FDF2F8" : "#FFFFFF" }); }); svg += text(20, y + 172, note, { size: 34, bold: true, anchor: "start" }); };
    lane(95, "In turn", LINK, [["busy for 3 seconds", "33 guests wait", true], ["Server 2", "34 guests", false], ["Server 3", "33 guests", false]], "One guest in three waits up to 3 seconds.");
    lane(345, "The shortest line", IP, [["busy for 3 seconds", "nobody else", true], ["Server 2", "53 guests", false], ["Server 3", "47 guests", false]], "All 100 have their answer after about 0.02 seconds.");
    return [svg, 545];
  },
  "basket-ring": () => {
    const cx = 330, cy = 390, r = 240;
    const at = (deg, radius = r) => [cx + radius * Math.cos((deg - 90) * Math.PI / 180), cy + radius * Math.sin((deg - 90) * Math.PI / 180)];
    let svg = text(20, 34, "Each basket goes on, clockwise, to the next server", { size: 38, bold: true, anchor: "start" });
    svg += `<circle cx="${cx}" cy="${cy}" r="${r}" fill="none" stroke="${GREY}" stroke-width="5"/>`;
    const arc = (from, to, color) => { const [x1, y1] = at(from), [x2, y2] = at(to); svg += `<path d="M ${x1} ${y1} A ${r} ${r} 0 0 1 ${x2} ${y2}" fill="none" stroke="${color}" stroke-width="16"/>`; };
    arc(95, 135, IP);
    [20, 60, 110, 125, 160, 215, 250, 330].forEach((deg) => { const [x, y] = at(deg); svg += `<circle cx="${x}" cy="${y}" r="13" fill="${deg === 110 || deg === 125 ? IP : INK}"/>`; });
    [["1", 0, APP], ["2", 95, APP], ["3", 185, APP], ["4", 280, APP], ["5", 135, IP]].forEach(([name, deg, color]) => { const [x, y] = at(deg); svg += box(x - 36, y - 36, 72, 72, name, { size: 44, bold: true, color, fill: color === IP ? "#F0FDFA" : "#EFF6FF" }); });
    svg += text(330, 370, "4 servers,", { size: 34, bold: true }) + text(330, 415, "then a 5th", { size: 34, bold: true, color: IP });
    svg += box(640, 130, 340, 220, "", { color: BAD, fill: "#FDF2F8" }) + text(810, 170, "Dividing", { size: 36, bold: true, color: BAD }) + text(810, 235, "80 of 100", { size: 48, bold: true }) + text(810, 300, "baskets move", { size: 34 });
    svg += box(640, 390, 340, 220, "", { color: IP, fill: "#F0FDFA" }) + text(810, 430, "Ring", { size: 36, bold: true, color: IP }) + text(810, 495, "20 of 100", { size: 48, bold: true }) + text(810, 560, "baskets move", { size: 34 });
    return [svg, 690];
  },
  "same-cable": () => {
    let svg = text(20, 34, "Two customers, the same addresses, one cable", { size: 40, bold: true, anchor: "start" });
    const packet = (y, owner, number, answer, color, fill) => { svg += text(20, y, owner, { size: 36, bold: true, anchor: "start", color }); svg += box(20, y + 30, 960, 270, "", { color: GREY, fill: "#F1F5F9" }) + text(45, y + 65, "Outside: computer 192.0.2.77 → computer 192.0.2.12", { size: 32, bold: true, anchor: "start" }); svg += box(45, y + 95, 330, 60, "network " + number, { size: 36, bold: true, color, fill }); svg += box(45, y + 170, 910, 112, "", { color, fill: "#FFFFFF" }) + text(70, y + 202, "10.0.2.20 → 10.0.1.10", { size: 36, bold: true, anchor: "start" }) + text(70, y + 250, answer, { size: 36, anchor: "start", color }); };
    packet(90, "Otto", "5001", "Otto: two slices", APP, "#DBEAFE");
    packet(430, "The stranger", "7300", "Stranger: 41 bicycles", BAD, "#FCE7F3");
    return [svg, 750];
  },
  "whole-visit": () => {
    let svg = text(20, 34, "One visit, 42 packets, 130 ms", { size: 42, bold: true, anchor: "start" });
    svg += text(170, 88, "to Nia", { size: 34, bold: true, anchor: "start", color: LINK }) + text(500, 88, "from Nia", { size: 34, bold: true, anchor: "start", color: APP });
    const rows = [["0 ms", 0, 1, "DNS: where?"], ["21 ms", 1, 1, "address, SYN"], ["42 ms", 1, 3, "open, hello"], ["66 ms", 4, 4, "proof, GET"], ["88 ms", 10, 3, "page begins"], ["108 ms", 7, 4, "page is there"], ["130 ms", 2, 1, "goodbye"]];
    rows.forEach(([when, into, out, what], index) => { const y = 145 + index * 88; svg += text(20, y, when, { size: 34, bold: true, anchor: "start" });
      for (let dot = 0; dot < into; dot++) svg += `<circle cx="${184 + (dot % 10) * 30}" cy="${y}" r="12" fill="${LINK}"/>`;
      for (let dot = 0; dot < out; dot++) svg += `<circle cx="${514 + dot * 30}" cy="${y}" r="12" fill="${APP}"/>`;
      svg += text(980, y, what, { size: 34, anchor: "end" }) + line([[20, y + 44], [980, y + 44]], { color: LIGHT }); });
    return [svg, 730];
  },
  "ten-suspects": () => {
    let svg = text(20, 34, "Ten suspects, four tests", { size: 42, bold: true, anchor: "start" });
    const rows = [["At the beginning", 1, 10, 0, ""], ["Test after 5: works", 6, 10, 5, "good"], ["Test after 8: fails", 6, 8, 8, "bad"], ["Test after 6: works", 7, 8, 6, "good"], ["Test after 7: fails", 7, 7, 7, "bad"]];
    rows.forEach(([label, from, to, cut, result], index) => { const y = 80 + index * 142; svg += text(20, y + 18, label, { size: 36, bold: true, anchor: "start", color: result === "bad" ? BAD : result === "good" ? IP : INK });
      svg += text(980, y + 18, (to - from + 1) + (to === from ? " left: found" : " left"), { size: 36, anchor: "end" });
      for (let part = 1; part <= 10; part++) { const alive = part >= from && part <= to; svg += box(20 + (part - 1) * 97, y + 46, 83, 64, String(part), { size: 36, bold: alive, color: alive ? BAD : GREY, fill: alive ? "#FCE7F3" : "#F1F5F9" }); }
      if (cut) svg += line([[20 + cut * 97 - 7, y + 38], [20 + cut * 97 - 7, y + 118]], { color: INK, width: 6 }); });
    return [svg, 780];
  },
  "good-report": () => {
    let svg = text(20, 34, "A message that Otto can work with", { size: 42, bold: true, anchor: "start" });
    const lines = [["Laptop. Since today, Thursday.", "who, since when", APP], ["https://cake.example.com", "what exactly", BAD], ["says: Connection refused", "the exact words", BAD], ["The phone, same Wi-Fi: works", "the comparison", IP], ["curl goes to 198.51.100.20", "what I measured", TCP], ["dig says 192.0.2.120", "and how", TCP], ["I have changed nothing yet.", "what was done", KERNEL]];
    svg += box(20, 70, 960, 640, "", { color: GREY, fill: "#FFFFFF" });
    lines.forEach(([words, note, color], index) => { const y = 120 + index * 88; svg += text(45, y, words, { size: 34, bold: true, anchor: "start" }) + text(955, y, note, { size: 34, anchor: "end", color }); if (index) svg += line([[45, y - 44], [955, y - 44]], { color: LIGHT }); });
    return [svg, 730];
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
