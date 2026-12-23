/**
 * The inline markup of content (ARCHITECTURE §6.11, D114). Go parses the same way in
 * backend/internal/content/inline; inline-markup.cases.json holds the two equal.
 */
export type InlineNode =
  | { kind: "text" | "code"; text: string }
  | { kind: "link"; label: string; url: string }
  | { kind: "bold" | "italic" | "underline"; children: InlineNode[] };

type Marker = "*" | "+";
type Delimiter = { kind: "delimiter"; marker: Marker; length: number; opens: boolean; closes: boolean };
type Item = InlineNode | Delimiter;

const CODE = /`([^`]+)`/y;
const LINK = /\[([^\]\n]+)\]\(([^)\s]*)\)/y;
const PLAIN = /[^`[*+]+/y;
const QUOTE = /["'“”‘’]/;
const WORD = /[\p{L}\p{N}\p{M}]/u;
const LONGEST_RUN = { "*": 3, "+": 2 } as const;

export function parseInline(text: string): InlineNode[] {
  const items: Item[] = [];
  let index = 0;
  while (index < text.length) {
    const [item, end] = readItem(text, index);
    index = end;
    if (item.kind === "delimiter") closeOrOpen(items, item);
    else items.push(item);
  }
  return toNodes(items);
}

function readItem(text: string, index: number): [Item, number] {
  const match = (pattern: RegExp) => {
    pattern.lastIndex = index;
    return pattern.exec(text);
  };
  const code = match(CODE);
  if (code) return [{ kind: "code", text: code[1] }, CODE.lastIndex];
  const link = match(LINK);
  if (link) return [{ kind: "link", label: link[1], url: link[2] }, LINK.lastIndex];
  const plain = match(PLAIN);
  if (plain) return [{ kind: "text", text: plain[0] }, PLAIN.lastIndex];

  const marker = text[index];
  if (marker !== "*" && marker !== "+") return [{ kind: "text", text: marker }, index + 1];
  let end = index;
  while (text[end] === marker) end += 1;
  return [readDelimiter(marker, end - index, charBefore(text, index), charAt(text, end)), end];
}

const charAt = (text: string, index: number) => String.fromCodePoint(text.codePointAt(index) ?? 0x20);
const charBefore = (text: string, index: number) => [...text.slice(Math.max(0, index - 2), index)].at(-1) ?? " ";

function readDelimiter(marker: Marker, length: number, before: string, after: string): Item {
  const isMarkup = marker === "*" ? length <= LONGEST_RUN["*"] : length === LONGEST_RUN["+"];
  const isQuoted = length === 1 && QUOTE.test(before) && QUOTE.test(after);
  if (!isMarkup || isQuoted) return { kind: "text", text: marker.repeat(length) };
  // `**` may touch a word (`**thread**s`). `*` and `++` also appear in code and maths, so they may not.
  const strict = marker === "+" || length === 1;
  const opens =
    !/\s/.test(after) && !(strict && (WORD.test(before) || /[/.]/.test(before) || /[,.;:)\]}/=]/.test(after)));
  const closes = !/\s/.test(before) && !(strict && (WORD.test(after) || after === "/" || /[([{/]/.test(before)));
  return { kind: "delimiter", marker, length, opens, closes };
}

function closeOrOpen(items: Item[], closer: Delimiter) {
  let left = closer.length;
  while (closer.closes && left > 0) {
    const from = items.findLastIndex(
      (item) => item.kind === "delimiter" && item.marker === closer.marker && pairLength(item.length, left) > 0,
    );
    if (from < 0) break;
    const opener = items[from] as Delimiter;
    const paired = pairLength(opener.length, left);
    const node = wrap(closer.marker, paired, toNodes(items.slice(from + 1)));
    items.length = from;
    if (opener.length > paired) items.push({ ...opener, length: opener.length - paired });
    items.push(node);
    left -= paired;
  }
  if (left === 0) return;
  if (closer.opens) items.push({ ...closer, length: left });
  else items.push({ kind: "text", text: closer.marker.repeat(left) });
}

/** How many markers two runs share: equal runs pair whole, and a run of three also pairs with one or two. */
function pairLength(opener: number, closer: number): number {
  if (opener === closer) return opener;
  if (closer === 3) return opener;
  return opener === 3 ? closer : 0;
}

function wrap(marker: Marker, length: number, children: InlineNode[]): InlineNode {
  if (marker === "+") return { kind: "underline", children };
  if (length === 1) return { kind: "italic", children };
  if (length === 2) return { kind: "bold", children };
  return { kind: "bold", children: [{ kind: "italic", children }] };
}

/** An unmatched marker is text, and neighbouring texts are one node. */
function toNodes(items: Item[]): InlineNode[] {
  const nodes: InlineNode[] = [];
  for (const item of items) {
    const node: InlineNode = item.kind === "delimiter" ? { kind: "text", text: item.marker.repeat(item.length) } : item;
    const previous = nodes.at(-1);
    if (node.kind === "text" && previous?.kind === "text") {
      nodes[nodes.length - 1] = { kind: "text", text: previous.text + node.text };
    } else nodes.push(node);
  }
  return nodes;
}
