/**
 * The outline of a block document (D113): which sections are headings, at what level, and which
 * headings each section sits under. A heading owns its own body and every following section up to
 * the next heading of the same or a higher level (a lower number); untitled sections and callouts
 * belong to the heading above them. Folding a heading hides exactly what it owns.
 */
export type OutlineSection = { id: string; type: string; heading: string | null; heading_level?: number | null };

export type OutlineHeading = {
  id: string;
  heading: string;
  level: 1 | 2 | 3;
  /** Headings below this one in the outline (direct children only). */
  children: OutlineHeading[];
};

export type Outline = {
  /** Top-level headings, each with its children: the "On this page" tree. */
  tree: OutlineHeading[];
  /** Every heading in document order. */
  headings: OutlineHeading[];
  /** For every section, the headings it sits under, outermost first (a heading is not under itself). */
  above: Record<string, string[]>;
  /** For every heading, the ids of the sections it owns after itself, in order. */
  owns: Record<string, string[]>;
};

/** Trims as Go's documents.Trim does (ARCHITECTURE §6.11): a no-break space is content, not padding. */
export const trimContent = (s: string) => s.replace(/^[ \t\n\r\0\v]+|[ \t\n\r\0\v]+$/g, "");

/** A section that starts a heading: a non-blank heading on anything but a callout (a callout's title is not a heading). */
export const isHeading = (s: OutlineSection) => s.type !== "callout" && !!s.heading && trimContent(s.heading) !== "";

export function levelOf(s: OutlineSection): 1 | 2 | 3 {
  const n = s.heading_level;
  return n === 2 || n === 3 ? n : 1;
}

export function buildOutline(sections: OutlineSection[]): Outline {
  const tree: OutlineHeading[] = [];
  const headings: OutlineHeading[] = [];
  const above: Record<string, string[]> = {};
  const owns: Record<string, string[]> = {};
  const open: OutlineHeading[] = []; // the headings the next section sits under, outermost first
  for (const s of sections) {
    if (isHeading(s)) {
      const level = levelOf(s);
      while (open.length && open[open.length - 1].level >= level) open.pop();
      const h: OutlineHeading = { id: s.id, heading: trimContent(s.heading!), level, children: [] };
      (open.length ? open[open.length - 1].children : tree).push(h);
      headings.push(h);
      above[s.id] = open.map((o) => o.id);
      owns[s.id] = [];
      open.forEach((o) => owns[o.id].push(s.id));
      open.push(h);
    } else {
      above[s.id] = open.map((o) => o.id);
      open.forEach((o) => owns[o.id].push(s.id));
    }
  }
  return { tree, headings, above, owns };
}

export type ThreadRail = {
  id: string;
  level: 1 | 2 | 3;
  depth: number;
  /** Grid lines: the heading's own row, and the line after the last section it owns. */
  from: number;
  to: number;
  /** How many open headings inside this one end at the same place: its foot sits that many steps lower. */
  rank: number;
};

/** The rail of every open heading (D113): a folded heading, or one inside a folded part, has none. */
export function threadRails(
  sections: OutlineSection[],
  outline: Outline,
  fold: { isFolded: (id: string) => boolean; isHidden: (id: string) => boolean },
): ThreadRail[] {
  const row = new Map(sections.map((s, i) => [s.id, i + 1]));
  const rails = outline.headings
    .filter((h) => !fold.isFolded(h.id) && !fold.isHidden(h.id))
    .map((h) => ({
      id: h.id,
      level: h.level,
      depth: outline.above[h.id].length + 1,
      from: row.get(h.id)!,
      to: row.get(outline.owns[h.id].at(-1) ?? h.id)! + 1,
    }));
  return rails.map((r) => ({ ...r, rank: rails.filter((o) => o.to === r.to && o.depth > r.depth).length }));
}

export type LevelIssue = {
  path: string;
  code: "enum" | "heading_level_skip" | "heading_level_without_heading";
  params?: { max: number };
};

/**
 * The heading level rules (D113), the mirror of Go's blocks.checkHeadingLevels: a level is 1 to 3 (or
 * absent); a level above 1 needs a heading that is not a callout's title; a heading goes at most one
 * level deeper than the heading before it. Paths are `<index>.heading_level`;
 * documents/fixtures/heading-levels.cases.json holds the two equal.
 */
export function headingLevelIssues(
  sections: { type: string; heading: string | null; heading_level?: unknown }[],
): LevelIssue[] {
  const out: LevelIssue[] = [];
  let previous = 0;
  sections.forEach((s, i) => {
    const path = `${i}.heading_level`;
    const raw = s.heading_level;
    let level = 1;
    if (raw !== undefined && raw !== null) {
      if (raw === 1 || raw === 2 || raw === 3) level = raw;
      else out.push({ path, code: "enum" });
    }
    if (!isHeading({ id: "", type: s.type, heading: s.heading })) {
      if (level > 1) out.push({ path, code: "heading_level_without_heading" });
      return;
    }
    if (level > previous + 1) out.push({ path, code: "heading_level_skip", params: { max: previous + 1 } });
    previous = level;
  });
  return out;
}
