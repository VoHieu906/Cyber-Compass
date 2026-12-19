import type { LayerStack } from "./schemas";

/**
 * The pure layout of a layer-stack block (F20, D105): depths, rows, connectors, overlaps and repeats. No React, no
 * measuring: the component places these in a CSS grid and draws the lines from the measured boxes.
 */
type Layer = LayerStack["layers"][number];
type Item = NonNullable<Layer["items"]>[number];
export type Slot = "k1" | "k2" | "k3" | "k4" | "k5" | "k6";

export interface LaidLayer {
  /** The layer's id, or `#<index>` for a layer without one (nothing can refer to it). */
  key: string;
  index: number;
  layer: Layer;
  depth: number;
  /** First and last scope column the band covers (0-based, inclusive). */
  cols: [number, number];
  /** The colour slot and border style of the layer's kind, if it has one. */
  color?: Slot;
  style?: "base" | "built" | "side";
}

export interface Overlap {
  layers: [string, string];
  at: string;
  /** The layer that uses both here; absent for an overlap the author added without one. */
  via?: string;
  label?: string;
  detail?: string;
}

export type LineStyle = "solid" | "dashed" | "dotted" | "bold";
export type Arrow = "end" | "start" | "both" | "none";

export interface Connector {
  from: { layer: string; item?: string };
  to: { layer: string; item?: string };
  /** A link's kind colour, else the lower end's colour: its item kind's, else its layer kind's. */
  color?: Slot;
  style: LineStyle;
  /** Where the heads go, relative to from and to. A derived line points at what it is built on. */
  arrow: Arrow;
  /** True when the two ends are joined by `uses` (derived, or a link that replaced the derived line). */
  uses: boolean;
  /** The index in `links` when the author wrote it (D107). */
  link?: number;
  label?: string;
  kind?: string;
}

export interface Repeat {
  /** How many depths below hold an item of the same kind. */
  count: number;
  same: { layer: string; item: string }[];
}

export interface Layout {
  scopes: NonNullable<LayerStack["scopes"]>;
  columns: number;
  depthMax: number;
  layers: LaidLayer[];
  /** Rows top to bottom; the layers in one row never share a scope column. */
  rows: LaidLayer[][];
  overlaps: Overlap[];
  connectors: Connector[];
  /** Keyed `layer/item`. */
  repeats: Map<string, Repeat>;
  byKey: Map<string, LaidLayer>;
  /** The layer and every layer it uses, transitively. */
  reach: (key: string) => Set<string>;
  itemColor: (layer: LaidLayer, item: Item) => Slot | undefined;
}

/** A layer-stack as it was before F20: drawn by the plain tabbed stack, unchanged. */
export function isPlainStack(d: LayerStack): boolean {
  if (d.scopes || d.layer_kinds || d.item_kinds || d.overlaps || d.pattern || d.links || d.link_kinds) return false;
  return d.layers.every((l) => !l.items && !l.uses?.length && !l.via && !l.kind && !l.span && !l.repeats && !l.open);
}

const DERIVED = { style: "solid", arrow: "end", uses: true } as const;

export function layoutLayerStack(d: LayerStack): Layout {
  const scopes = d.scopes ?? [];
  const columns = Math.max(1, scopes.length);
  const col = new Map(scopes.map((s, i) => [s.id, i]));
  const layerKinds = new Map((d.layer_kinds ?? []).map((k) => [k.id, k]));
  const itemKinds = new Map((d.item_kinds ?? []).map((k) => [k.id, k]));
  const keyOf = (l: Layer, i: number) => l.id ?? `#${i}`;
  const source = new Map(d.layers.map((l, i) => [keyOf(l, i), l]));

  // The schema refuses cycles (uses_cycle); the guard only keeps a bad payload from hanging the page.
  const depthCache = new Map<string, number>();
  const depthOf = (key: string, seen = new Set<string>()): number => {
    if (depthCache.has(key)) return depthCache.get(key)!;
    const uses = source.get(key)?.uses ?? [];
    if (seen.has(key)) return 1;
    seen.add(key);
    const depth = uses.length ? 1 + Math.max(...uses.map((u) => depthOf(u, seen))) : 1;
    depthCache.set(key, depth);
    return depth;
  };

  const layers: LaidLayer[] = d.layers.map((layer, index) => {
    const key = keyOf(layer, index);
    const spanCols = (layer.span ?? []).map((s) => col.get(s) ?? 0);
    return {
      key,
      index,
      layer,
      depth: depthOf(key),
      cols: spanCols.length ? [Math.min(...spanCols), Math.max(...spanCols)] : [0, columns - 1],
      color: layer.kind ? (layerKinds.get(layer.kind)?.color as Slot | undefined) : undefined,
      style: layer.kind ? layerKinds.get(layer.kind)?.style : undefined,
    };
  });
  const byKey = new Map(layers.map((l) => [l.key, l]));
  const depthMax = Math.max(...layers.map((l) => l.depth));

  // Deepest first; inside one depth, array order, each layer in the first lane where its columns are free.
  const rows: LaidLayer[][] = [];
  for (let depth = depthMax; depth >= 1; depth--) {
    const lanes: LaidLayer[][] = [];
    for (const l of layers.filter((x) => x.depth === depth)) {
      const free = lanes.find((lane) => lane.every((o) => o.cols[1] < l.cols[0] || o.cols[0] > l.cols[1]));
      if (free) free.push(l);
      else lanes.push([l]);
    }
    for (const lane of lanes) rows.push(lane.sort((a, b) => a.cols[0] - b.cols[0]));
  }

  const spans = (l: LaidLayer, scope: string) => {
    const c = col.get(scope);
    return c !== undefined && c >= l.cols[0] && c <= l.cols[1];
  };
  const itemColor = (l: LaidLayer, item: Item): Slot | undefined =>
    ((item.kind && itemKinds.get(item.kind)?.color) as Slot | undefined) ?? l.color;

  const connectors: Connector[] = [];
  for (const l of layers) {
    const used = (l.layer.uses ?? []).map((u) => byKey.get(u)).filter((u): u is LaidLayer => !!u);
    if (!used.length) continue;
    if (scopes.length) {
      for (const item of l.layer.items ?? []) {
        if (!item.at) continue;
        for (const u of used) {
          if (!spans(u, item.at)) continue;
          const below = (u.layer.items ?? []).filter((x) => x.at === item.at);
          if (below.length)
            for (const b of below)
              connectors.push({
                from: { layer: l.key, item: item.id },
                to: { layer: u.key, item: b.id },
                color: itemColor(u, b),
                ...DERIVED,
              });
          else
            connectors.push({
              from: { layer: l.key, item: item.id },
              to: { layer: u.key },
              color: u.color,
              ...DERIVED,
            });
        }
      }
    } else {
      // Without scopes the `via` item (zoom's focus) is built from the whole band below.
      // The line takes the colour of the item it leaves, so the part each layer opens is linked to the one below.
      const via = l.layer.items?.find((i) => i.id === l.layer.via);
      for (const u of used)
        connectors.push({
          from: { layer: l.key, item: l.layer.via },
          to: { layer: u.key },
          color: (via && itemColor(l, via)) || u.color,
          ...DERIVED,
        });
    }
  }

  // Links (D107): an item id names the one layer that has it. A link between two items a derived line already joins
  // replaces that line (either direction), so one relation is always one connector.
  const owner = new Map<string, LaidLayer>();
  for (const l of layers) for (const i of l.layer.items ?? []) owner.set(i.id, l);
  const linkColors = new Map((d.link_kinds ?? []).map((k) => [k.id, k.color as Slot | undefined]));
  (d.links ?? []).forEach((link, index) => {
    const a = owner.get(link.from);
    const b = owner.get(link.to);
    if (!a || !b) return;
    // Only a derived line is replaced: two authored links between the same items (opposite directions) both stay.
    const same = (c: Connector) =>
      c.link === undefined &&
      ((c.from.item === link.from && c.from.layer === a.key && c.to.item === link.to && c.to.layer === b.key) ||
        (c.from.item === link.to && c.from.layer === b.key && c.to.item === link.from && c.to.layer === a.key));
    const at = connectors.findIndex(same);
    const lower = a.depth < b.depth ? { l: a, id: link.from } : { l: b, id: link.to };
    const lowerItem = lower.l.layer.items?.find((i) => i.id === lower.id);
    const next: Connector = {
      from: { layer: a.key, item: link.from },
      to: { layer: b.key, item: link.to },
      color: (link.kind && linkColors.get(link.kind)) || (lowerItem && itemColor(lower.l, lowerItem)) || undefined,
      style: link.style,
      arrow: link.arrow,
      uses: at >= 0,
      link: index,
      label: link.label,
      kind: link.kind,
    };
    if (at >= 0) connectors[at] = next;
    else connectors.push(next);
  });

  // Two layers overlap at a scope only where a layer above uses both of them there (owner, 2026-12-18); an author's
  // own overlap keeps its words and may name any two layers that share the scope.
  const overlaps = new Map<string, Overlap>();
  const pairKey = (a: string, b: string, at: string) => `${[a, b].sort().join("+")}@${at}`;
  if (scopes.length)
    for (const l of layers) {
      const used = (l.layer.uses ?? []).map((u) => byKey.get(u)).filter((u): u is LaidLayer => !!u);
      for (const s of scopes) {
        if (!spans(l, s.id)) continue;
        const here = used.filter((u) => spans(u, s.id));
        for (let i = 0; i < here.length; i++)
          for (let j = i + 1; j < here.length; j++) {
            const k = pairKey(here[i].key, here[j].key, s.id);
            if (!overlaps.has(k))
              overlaps.set(k, { layers: [here[i].key, here[j].key].sort() as [string, string], at: s.id, via: l.key });
          }
      }
    }
  for (const o of d.overlaps ?? []) {
    const k = pairKey(o.layers[0], o.layers[1], o.at);
    const auto = overlaps.get(k);
    overlaps.set(k, {
      layers: [...o.layers].sort() as [string, string],
      at: o.at,
      via: auto?.via,
      label: o.label,
      detail: o.detail,
    });
  }

  const repeats = new Map<string, Repeat>();
  for (const l of layers)
    for (const item of l.layer.items ?? []) {
      if (!item.kind) continue;
      const same: Repeat["same"] = [];
      const depths = new Set<number>();
      for (const lower of layers) {
        if (lower.depth >= l.depth) continue;
        for (const x of lower.layer.items ?? [])
          if (x.kind === item.kind) {
            same.push({ layer: lower.key, item: x.id });
            depths.add(lower.depth);
          }
      }
      if (same.length) repeats.set(`${l.key}/${item.id}`, { count: depths.size, same });
    }

  const reach = (key: string) => {
    const out = new Set<string>();
    const walk = (k: string) => {
      if (out.has(k)) return;
      out.add(k);
      for (const u of byKey.get(k)?.layer.uses ?? []) walk(u);
    };
    walk(key);
    return out;
  };

  return {
    scopes,
    columns,
    depthMax,
    layers,
    rows,
    overlaps: [...overlaps.values()],
    connectors,
    repeats,
    byKey,
    reach,
    itemColor,
  };
}
