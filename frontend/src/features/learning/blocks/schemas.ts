import { z } from "zod";
import "@/lib/zod-config";
import { sceneSchema, scriptSchema } from "@/sandbox/scene3d/schema";
import { ICON_IDS } from "@/lib/icons/ids.generated";
import { diagramDataSchemas, type DiagramKey } from "../diagrams/data";

/*
 * zod mirrors of the backend block contracts (backend/contracts/blocks/schemas/*.json
 * plus the cross-reference checks in backend/internal/content/blocks). contract.test.ts holds both sides to the
 * same fixtures. Renderers parse with these before drawing, so a malformed payload shows a
 * notice instead of breaking the lesson, and the editor uses them for its live preview.
 */

const text = (max: number) => z.string().min(1).max(max);
const id = z.string().regex(/^[a-z0-9][a-z0-9-]{0,39}$/);
const tone = z.enum(["accent", "attn", "muted", "plain"]);
const KNOWN_ICONS: ReadonlySet<string> = new Set(ICON_IDS);
/** An id of the icon registry (backend/contracts/icons, D96); the server answers `unknown_icon` for anything else. */
export const icon = z
  .string()
  .regex(/^[a-z][a-z0-9]*(-[a-z0-9]+)*$/)
  .max(32)
  .refine((v) => KNOWN_ICONS.has(v), { message: "Unknown icon." });

type Ctx = z.RefinementCtx;
type Path = (string | number)[];

/** Records ids, reporting duplicates. Returns the set of ids seen. */
function collectIds(items: { id: string }[], path: Path, ctx: Ctx): Set<string> {
  const ids = new Set<string>();
  items.forEach((item, i) => {
    if (ids.has(item.id))
      ctx.addIssue({ code: "custom", path: [...path, i, "id"], message: `Duplicate id "${item.id}".` });
    ids.add(item.id);
  });
  return ids;
}

function mustExist(ref: string, ids: Set<string>, path: Path, ctx: Ctx): boolean {
  if (ids.has(ref)) return true;
  ctx.addIssue({ code: "custom", path, message: `Unknown id "${ref}".` });
  return false;
}

/** [text](url) inside prose. Only https links render as links; anything else is refused on save. */
export const PROSE_LINK = /\[([^\]\n]+)\]\(([^)\s]*)\)/g;

export function isHttpsUrl(url: string): boolean {
  if (!url.startsWith("https://")) return false;
  try {
    return new URL(url).hostname !== "";
  } catch {
    return false;
  }
}

export const proseSchema = z.strictObject({ text: text(20000) }).superRefine((p, ctx) => {
  for (const [, , url] of p.text.matchAll(PROSE_LINK)) {
    if (!isHttpsUrl(url))
      ctx.addIssue({ code: "custom", path: ["text"], message: `Links must start with https:// (found "${url}").` });
  }
});

export const calloutTones = ["info", "tip", "warning", "recap", "fun-fact"] as const;
export const calloutSchema = z.strictObject({ text: text(2000), tone: z.enum(calloutTones), icon: icon.optional() });
/** A step is its text, or its text with an icon. */
export const stepsSchema = z.strictObject({
  items: z
    .array(z.union([text(600), z.strictObject({ text: text(600), icon: icon.optional() })]))
    .min(1)
    .max(30),
});
export const codeSchema = z.strictObject({ code: text(10000), language: z.string().regex(/^[a-z0-9+#-]{1,20}$/) });
export const mediaSchema = z.strictObject({
  media: z.string().regex(/^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/),
  caption: z.string().max(300).nullish(),
});
export const diagramSchema = z
  .strictObject({
    key: z.string().regex(/^[a-z0-9-]{1,40}$/),
    caption: z.string().max(300).nullish(),
    data: z.record(z.string(), z.unknown()),
  })
  .superRefine((p, ctx) => {
    const data = diagramDataSchemas[p.key as DiagramKey];
    if (!data) {
      ctx.addIssue({
        code: "custom",
        path: ["key"],
        message: `Unknown diagram. Allowed: ${Object.keys(diagramDataSchemas).join(", ")}`,
      });
      return;
    }
    for (const issue of data.safeParse(p.data).error?.issues ?? []) {
      ctx.addIssue({ code: "custom", path: ["data", ...issue.path.map(String)], message: issue.message });
    }
  });

const slot = z.enum(["k1", "k2", "k3", "k4", "k5", "k6"]);
/** An issue with the server's code (`params.code`), so contract.test.ts can hold both sides to the same cases. */
function coded(ctx: Ctx, path: Path, code: string, message: string) {
  ctx.addIssue({ code: "custom", path, message, params: { code } });
}

const linkStyle = z.enum(["solid", "dashed", "dotted", "bold"]);

/** The palette slots a node or connector of a graph-style block may take (D112); absent is the default look. */
export const DIAGRAM_SLOTS = slot.options;
export type DiagramSlot = z.infer<typeof slot>;
const legend = z
  .array(z.strictObject({ color: slot, label: text(40) }))
  .min(1)
  .max(6);

/**
 * The colour rules of flow, tree, topology and cluster (D112), mirroring blocks/legend.go: a legend names each slot
 * once; with a legend, every colour used in the lists named by `keys` is in it, and every entry is used.
 */
function checkLegend(p: Record<string, unknown>, keys: string[], ctx: Ctx) {
  const entries = (p.legend ?? []) as { color: string }[];
  if (!entries.length) return;
  const named = new Set<string>();
  entries.forEach((e, i) => {
    if (named.has(e.color))
      coded(
        ctx,
        ["legend", i, "color"],
        "duplicate_color",
        "Another legend entry already has this colour: give each colour one meaning.",
      );
    named.add(e.color);
  });
  const used = new Set<string>();
  // A key may name another field than `color`: "nodes:edge_color" is a tree child's line.
  for (const spec of keys) {
    const [key, field = "color"] = spec.split(":");
    ((p[key] ?? []) as Record<string, unknown>[]).forEach((item, i) => {
      const colour = item[field];
      if (typeof colour !== "string") return;
      used.add(colour);
      if (!named.has(colour))
        coded(
          ctx,
          [key, i, field],
          "color_not_in_legend",
          `The legend does not say what "${colour}" means: add it to the legend or remove the colour.`,
        );
    });
  }
  entries.forEach((e, i) => {
    if (!used.has(e.color))
      coded(
        ctx,
        ["legend", i],
        "unused_legend_color",
        `Nothing in the drawing uses "${e.color}": remove the entry or colour what it means.`,
      );
  });
}

export const layerStackSchema = z
  .strictObject({
    scopes: z
      .array(z.strictObject({ id, label: text(40), icon: icon.optional() }))
      .min(1)
      .max(6)
      .optional(),
    pattern: text(200).optional(),
    tags_label: text(40).optional(),
    layer_kinds: z
      .array(z.strictObject({ id, label: text(40), color: slot, style: z.enum(["base", "built", "side"]) }))
      .min(1)
      .max(4)
      .optional(),
    item_kinds: z
      .array(
        z.strictObject({
          id,
          label: text(40),
          shape: z.enum(["circle", "diamond", "square", "hexagon", "triangle"]),
          color: slot.optional(),
          description: text(200).optional(),
        }),
      )
      .min(1)
      .max(6)
      .optional(),
    link_kinds: z
      .array(z.strictObject({ id, label: text(40), style: linkStyle, color: slot.optional() }))
      .min(1)
      .max(6)
      .optional(),
    layers: z
      .array(
        z.strictObject({
          id: id.optional(),
          tag: text(8).optional(),
          icon: icon.optional(),
          name: text(80),
          meta: text(40).optional(),
          tone: tone.optional(),
          description: text(600).optional(),
          facts: z
            .array(z.strictObject({ label: text(40), value: text(160) }))
            .max(6)
            .optional(),
          tags: z.array(text(40)).max(12).optional(),
          note: z
            .strictObject({ tone: z.enum(["info", "tip", "warning"]), label: text(60).optional(), text: text(400) })
            .optional(),
          kind: id.optional(),
          span: z.array(id).min(1).max(6).optional(),
          uses: z.array(id).max(12).optional(),
          via: id.optional(),
          repeats: text(200).optional(),
          open: z.enum(["start", "end", "both"]).optional(),
          open_label: text(32).optional(),
          items: z
            .array(
              z.strictObject({
                id,
                label: text(40),
                at: id.optional(),
                kind: id.optional(),
                note: text(80).optional(),
                detail: text(400).optional(),
                tone: tone.optional(),
                icon: icon.optional(),
              }),
            )
            .min(1)
            .max(8)
            .optional(),
        }),
      )
      .min(2)
      .max(12),
    overlaps: z
      .array(
        z.strictObject({
          layers: z.tuple([id, id]),
          at: id,
          label: text(40),
          detail: text(400).optional(),
        }),
      )
      .min(1)
      .max(8)
      .optional(),
    links: z
      .array(
        z.strictObject({
          id: id.optional(),
          from: id,
          to: id,
          style: linkStyle,
          arrow: z.enum(["end", "start", "both", "none"]),
          label: text(40).optional(),
          kind: id.optional(),
        }),
      )
      .min(1)
      .max(24)
      .optional(),
  })
  .superRefine((p, ctx) => {
    // The same rules as the server's checkLayerStack (D105, links D107); layer-stack.cases.json holds both to the same codes.
    const ids = (list: { id: string }[] | undefined, path: Path) => {
      const seen = new Set<string>();
      (list ?? []).forEach((x, i) => {
        if (seen.has(x.id)) coded(ctx, [...path, i, "id"], "duplicate_id", `Duplicate id "${x.id}".`);
        seen.add(x.id);
      });
      return seen;
    };
    const exists = (ref: string, known: Set<string>, path: Path) => {
      if (known.has(ref)) return true;
      coded(ctx, path, "unknown_id", `Unknown id "${ref}".`);
      return false;
    };
    const scopes = ids(p.scopes, ["scopes"]);
    const layerKinds = ids(p.layer_kinds, ["layer_kinds"]);
    const itemKinds = ids(p.item_kinds, ["item_kinds"]);
    const colours = new Set<string>();
    p.layer_kinds?.forEach((k, i) => {
      if (colours.has(k.color))
        coded(ctx, ["layer_kinds", i, "color"], "duplicate_color", "Another layer kind has this colour.");
      colours.add(k.color);
    });
    const markers = new Set<string>();
    p.item_kinds?.forEach((k, i) => {
      const m = `${k.shape}/${k.color ?? ""}`;
      if (markers.has(m))
        coded(ctx, ["item_kinds", i], "duplicate_marker", "Another item kind has the same shape and colour.");
      markers.add(m);
    });
    const layerIds = new Map<string, number>();
    p.layers.forEach((l, i) => {
      if (l.id === undefined) return;
      if (layerIds.has(l.id)) coded(ctx, ["layers", i, "id"], "duplicate_id", `Duplicate id "${l.id}".`);
      else layerIds.set(l.id, i);
    });
    const known = new Set(layerIds.keys());
    const spans = p.layers.map((l, i) => {
      if (l.kind !== undefined) exists(l.kind, layerKinds, ["layers", i, "kind"]);
      if (l.span === undefined) return null;
      return new Set(l.span.filter((s, j) => exists(s, scopes, ["layers", i, "span", j])));
    });
    p.layers.forEach((l, i) => {
      const uses = l.uses ?? [];
      uses.forEach((u, j) => exists(u, known, ["layers", i, "uses", j]));
      if (l.open_label !== undefined && l.open === undefined)
        coded(ctx, ["layers", i, "open_label"], "open_label_without_open", "open_label needs an open side.");
      const items = ids(l.items, ["layers", i, "items"]);
      if (l.via !== undefined) {
        if (uses.length === 0)
          coded(
            ctx,
            ["layers", i, "via"],
            "via_without_uses",
            "via names an item built from used layers, but the layer uses none.",
          );
        else exists(l.via, items, ["layers", i, "via"]);
      }
      l.items?.forEach((it, j) => {
        if (it.kind !== undefined) exists(it.kind, itemKinds, ["layers", i, "items", j, "kind"]);
        const span = spans[i];
        if (it.at !== undefined && exists(it.at, scopes, ["layers", i, "items", j, "at"]) && span && !span.has(it.at))
          coded(
            ctx,
            ["layers", i, "items", j, "at"],
            "at_outside_span",
            "This item sits at a scope its layer does not span.",
          );
      });
    });
    p.layers.forEach((_, start) => {
      const seen = new Set<number>();
      const stack = [start];
      while (stack.length > 0) {
        const n = stack.pop()!;
        for (const u of p.layers[n].uses ?? []) {
          const next = layerIds.get(u);
          if (next === undefined || seen.has(next)) continue;
          if (next === start) {
            coded(ctx, ["layers", start, "uses"], "uses_cycle", "This layer is built, through uses, on itself.");
            return;
          }
          seen.add(next);
          stack.push(next);
        }
      }
    });
    p.overlaps?.forEach((o, i) => {
      const ok = o.layers.map((ref, j) => exists(ref, known, ["overlaps", i, "layers", j])).every(Boolean);
      const atKnown = exists(o.at, scopes, ["overlaps", i, "at"]);
      if (!ok) return;
      if (o.layers[0] === o.layers[1]) {
        coded(ctx, ["overlaps", i, "layers"], "overlap_not_shared", "An overlap names two different layers.");
        return;
      }
      if (atKnown && o.layers.some((ref) => spans[layerIds.get(ref)!]?.has(o.at) === false))
        coded(ctx, ["overlaps", i, "at"], "overlap_not_shared", "Both layers must span this scope to overlap here.");
    });
    const linkKinds = ids(p.link_kinds, ["link_kinds"]);
    const looks = new Set<string>();
    p.link_kinds?.forEach((k, i) => {
      const m = `${k.style}/${k.color ?? ""}`;
      if (looks.has(m))
        coded(ctx, ["link_kinds", i], "duplicate_marker", "Another link kind has the same style and colour.");
      looks.add(m);
    });
    const owners = new Map<string, number>();
    for (const l of p.layers) for (const it of l.items ?? []) owners.set(it.id, (owners.get(it.id) ?? 0) + 1);
    const end = (ref: string, path: Path) => {
      const n = owners.get(ref) ?? 0;
      if (n === 1) return true;
      if (n === 0) coded(ctx, path, "unknown_id", `Unknown item id "${ref}".`);
      else coded(ctx, path, "ambiguous_id", `More than one layer has an item "${ref}".`);
      return false;
    };
    const pairs = new Set<string>();
    p.links?.forEach((l, i) => {
      if (l.kind !== undefined) exists(l.kind, linkKinds, ["links", i, "kind"]);
      const ok = [end(l.from, ["links", i, "from"]), end(l.to, ["links", i, "to"])].every(Boolean);
      if (!ok) return;
      if (l.from === l.to) return coded(ctx, ["links", i, "to"], "link_to_itself", "A link joins two different items.");
      if (pairs.has(`${l.from}>${l.to}`))
        coded(ctx, ["links", i], "duplicate_link", "These two items are already linked this way.");
      pairs.add(`${l.from}>${l.to}`);
    });
  });

export const sequenceSchema = z
  .strictObject({
    actors: z
      .array(z.strictObject({ id, name: text(40) }))
      .min(2)
      .max(5),
    messages: z
      .array(
        z.strictObject({
          from: id,
          to: id,
          label: text(40),
          detail: text(80).optional(),
          explanation: text(600),
          states: z
            .record(id, text(40))
            .refine((s) => Object.keys(s).length <= 5, "Use at most 5 items.")
            .optional(),
        }),
      )
      .min(1)
      .max(20),
  })
  .superRefine((p, ctx) => {
    const actors = collectIds(p.actors, ["actors"], ctx);
    p.messages.forEach((m, i) => {
      const from = mustExist(m.from, actors, ["messages", i, "from"], ctx);
      mustExist(m.to, actors, ["messages", i, "to"], ctx);
      if (from && m.from === m.to) {
        ctx.addIssue({ code: "custom", path: ["messages", i, "to"], message: "A message needs two different actors." });
      }
      for (const actor of Object.keys(m.states ?? {})) mustExist(actor, actors, ["messages", i, "states", actor], ctx);
    });
  });

export const flowSchema = z
  .strictObject({
    direction: z.enum(["down", "right"]).optional(),
    layout: z.enum(["graph", "loop"]).optional(),
    loop: z.array(id).min(3).max(10).optional(),
    loop_kind: z.enum(["reinforcing", "balancing"]).optional(),
    loop_label: text(40).optional(),
    legend: legend.optional(),
    nodes: z
      .array(
        z.strictObject({
          id,
          label: text(60),
          kind: z.enum(["start", "step", "decision", "end", "lever"]).optional(),
          detail: text(400).optional(),
          icon: icon.optional(),
          color: slot.optional(),
        }),
      )
      .min(2)
      .max(30),
    edges: z
      .array(
        z.strictObject({
          from: id,
          to: id,
          label: text(30).optional(),
          effect: z.enum(["same", "opposite"]).optional(),
          delay: z.boolean().optional(),
          color: slot.optional(),
        }),
      )
      .min(1)
      .max(60),
  })
  .superRefine((p, ctx) => {
    const nodes = collectIds(p.nodes, ["nodes"], ctx);
    const seen = new Set<string>();
    p.edges.forEach((e, i) => {
      const from = mustExist(e.from, nodes, ["edges", i, "from"], ctx);
      const to = mustExist(e.to, nodes, ["edges", i, "to"], ctx);
      if (!from || !to) return;
      const key = `${e.from}>${e.to}`;
      if (e.from === e.to) {
        ctx.addIssue({ code: "custom", path: ["edges", i, "to"], message: "An edge needs two different nodes." });
      } else if (seen.has(key)) {
        ctx.addIssue({ code: "custom", path: ["edges", i], message: "This edge is listed twice." });
      }
      seen.add(key);
    });
    checkFlowLoop(p, nodes, ctx);
    checkLegend(p, ["nodes", "edges"], ctx);
  });

type FlowPayload = {
  layout?: "graph" | "loop";
  loop?: string[];
  loop_kind?: "reinforcing" | "balancing";
  nodes: { id: string }[];
  edges: { from: string; to: string; effect?: "same" | "opposite" }[];
};

/** The kind the effects give: an odd number of "opposite" edges balances. Needs an effect on every ring edge. */
export function derivedLoopKind(p: FlowPayload, ring: string[]): "reinforcing" | "balancing" | null {
  if (ring.length < 2) return null;
  let opposite = 0;
  for (let i = 0; i < ring.length; i++) {
    const to = ring[(i + 1) % ring.length];
    const effect = p.edges.find((e) => e.from === ring[i] && e.to === to)?.effect;
    if (!effect) return null;
    if (effect === "opposite") opposite++;
  }
  return opposite % 2 === 1 ? "balancing" : "reinforcing";
}

/** The rules of the feedback-loop layout, mirroring blocks/flow_loop.go. */
function checkFlowLoop(p: FlowPayload, nodes: Set<string>, ctx: Ctx) {
  const issue = (path: Path, message: string) => ctx.addIssue({ code: "custom", path, message });
  const extra = p as FlowPayload & { loop_label?: string };
  if (p.layout !== "loop") {
    for (const k of ["loop", "loop_kind", "loop_label"] as const) {
      if (extra[k] !== undefined) issue([k], 'This field only applies with layout "loop".');
    }
    return;
  }
  if (!p.loop) return issue(["loop"], 'layout "loop" needs "loop": the node ids of the ring, in order.');
  const ring: string[] = [];
  const seen = new Set<string>();
  let clean = true;
  p.loop.forEach((id, i) => {
    if (!mustExist(id, nodes, ["loop", i], ctx)) clean = false;
    else if (seen.has(id)) {
      issue(["loop", i], `Duplicate id "${id}".`);
      clean = false;
    } else {
      seen.add(id);
      ring.push(id);
    }
  });
  if (!clean) return;
  const pos = new Map(ring.map((id, i) => [id, i]));
  const has = new Set(p.edges.map((e) => `${e.from}>${e.to}`));
  const linked = new Set<string>();
  p.edges.forEach((e, i) => {
    const a = pos.get(e.from);
    const b = pos.get(e.to);
    if (a !== undefined && b !== undefined) {
      if ((a + 1) % ring.length !== b)
        issue(
          ["edges", i],
          "This edge joins two nodes of the loop without being a step of it. Draw it as an outside node or a second flow.",
        );
    } else if (a !== undefined) linked.add(e.to);
    else if (b !== undefined) linked.add(e.from);
  });
  ring.forEach((id, i) => {
    const next = ring[(i + 1) % ring.length];
    if (!has.has(`${id}>${next}`)) issue(["loop", i], `The loop needs an edge from "${id}" to "${next}".`);
  });
  p.nodes.forEach((n, i) => {
    if (!pos.has(n.id) && !linked.has(n.id))
      issue(["nodes", i], `Node "${n.id}" is not in the loop and no edge joins it to the loop.`);
  });
  const kind = derivedLoopKind(p, ring);
  if (kind && p.loop_kind && p.loop_kind !== kind)
    issue(["loop_kind"], `The effects on the loop's edges make it ${kind}.`);
}

export const treeSchema = z
  .strictObject({
    legend: legend.optional(),
    nodes: z
      .array(
        z.strictObject({
          id,
          label: text(60),
          parent: id.optional(),
          note: text(40).optional(),
          detail: text(400).optional(),
          icon: icon.optional(),
          color: slot.optional(),
          edge_color: slot.optional(),
        }),
      )
      .min(2)
      .max(40),
  })
  .superRefine((p, ctx) => {
    const ids = collectIds(p.nodes, ["nodes"], ctx);
    const parents = new Map(p.nodes.map((n) => [n.id, n.parent ?? null]));
    const roots = p.nodes.filter((n) => n.parent === undefined).length;
    if (roots !== 1) {
      ctx.addIssue({
        code: "custom",
        path: ["nodes"],
        message: `A tree needs exactly one node without a parent (it has ${roots}).`,
      });
    }
    p.nodes.forEach((n, i) => {
      if (n.parent === undefined || !mustExist(n.parent, ids, ["nodes", i, "parent"], ctx)) return;
      const seen = new Set([n.id]);
      for (let at: string | null = n.parent; at !== null; at = parents.get(at) ?? null) {
        if (seen.has(at)) {
          ctx.addIssue({ code: "custom", path: ["nodes", i, "parent"], message: "Parents form a loop." });
          break;
        }
        seen.add(at);
      }
    });
    p.nodes.forEach((n, i) => {
      if (n.parent === undefined && n.edge_color)
        coded(
          ctx,
          ["nodes", i, "edge_color"],
          "edge_color_on_root",
          "The root has no line from a parent to colour: remove edge_color.",
        );
    });
    checkLegend(p, ["nodes", "nodes:edge_color"], ctx);
  });

export const DEVICE_KINDS = [
  "router",
  "switch",
  "firewall",
  "server",
  "database",
  "workstation",
  "laptop",
  "phone",
  "access-point",
  "cloud",
  "internet",
  "attacker",
] as const;
const pct = z.number().min(0).max(100);

export const topologySchema = z
  .strictObject({
    aspect: z.enum(["16:9", "4:3", "2:1"]).optional(),
    legend: legend.optional(),
    zones: z
      .array(
        z.strictObject({
          id,
          label: text(40),
          tone: z.enum(["trusted", "untrusted", "dmz", "neutral"]).optional(),
          x: pct,
          y: pct,
          w: z.number().min(5).max(100),
          h: z.number().min(5).max(100),
        }),
      )
      .max(6)
      .optional(),
    devices: z
      .array(
        z.strictObject({
          id,
          label: text(40),
          kind: z.enum(DEVICE_KINDS),
          x: pct,
          y: pct,
          address: text(40).optional(),
          detail: text(400).optional(),
          icon: icon.optional(),
          color: slot.optional(),
        }),
      )
      .min(2)
      .max(30),
    links: z
      .array(
        z.strictObject({
          from: id,
          to: id,
          label: text(30).optional(),
          style: z.enum(["wired", "wireless", "vpn"]).optional(),
          color: slot.optional(),
        }),
      )
      .max(60),
  })
  .superRefine((p, ctx) => {
    collectIds(p.zones ?? [], ["zones"], ctx);
    const devices = collectIds(p.devices, ["devices"], ctx);
    (p.zones ?? []).forEach((zone, i) => {
      if (devices.has(zone.id))
        ctx.addIssue({ code: "custom", path: ["zones", i, "id"], message: `Duplicate id "${zone.id}".` });
      if (zone.x + zone.w > 100 || zone.y + zone.h > 100) {
        ctx.addIssue({ code: "custom", path: ["zones", i], message: "The zone goes past the edge of the canvas." });
      }
    });
    p.links.forEach((l, i) => {
      const from = mustExist(l.from, devices, ["links", i, "from"], ctx);
      const to = mustExist(l.to, devices, ["links", i, "to"], ctx);
      if (from && to && l.from === l.to) {
        ctx.addIssue({ code: "custom", path: ["links", i, "to"], message: "A link needs two different devices." });
      }
    });
    checkLegend(p, ["devices", "links"], ctx);
  });

export const comparisonSchema = z
  .strictObject({
    columns: z
      .array(z.union([text(40), z.strictObject({ label: text(40), icon: icon.optional() })]))
      .min(2)
      .max(4),
    rows: z
      .array(z.strictObject({ label: text(60), values: z.array(text(200)).min(2).max(4) }))
      .min(1)
      .max(15),
  })
  .superRefine((p, ctx) => {
    p.rows.forEach((row, i) => {
      if (row.values.length !== p.columns.length) {
        ctx.addIssue({
          code: "custom",
          path: ["rows", i, "values"],
          message: `Give one value per column (${p.columns.length}).`,
        });
      }
    });
  });

export const timelineSchema = z.strictObject({
  events: z
    .array(z.strictObject({ when: text(40), title: text(80), detail: text(400).optional(), icon: icon.optional() }))
    .min(2)
    .max(20),
});

const spectrumNumber = z.number().min(-1e12).max(1e12);

export const spectrumSchema = z
  .strictObject({
    scale: z.enum(["linear", "log", "ordinal"]),
    unit: text(12).optional(),
    ends: z.strictObject({ low: text(30), high: text(30) }),
    bands: z
      .array(z.strictObject({ from: spectrumNumber, to: spectrumNumber, label: text(40), tone: tone.optional() }))
      .max(4)
      .optional(),
    markers: z
      .array(
        z.strictObject({
          id,
          label: text(40),
          value: spectrumNumber.optional(),
          note: text(80).optional(),
          detail: text(400).optional(),
          tone: tone.optional(),
          icon: icon.optional(),
        }),
      )
      .min(2)
      .max(12),
  })
  .superRefine((p, ctx) => {
    // The same rules as the server's checkSpectrum.
    collectIds(p.markers, ["markers"], ctx);
    if (p.unit !== undefined && p.scale === "ordinal") {
      ctx.addIssue({ code: "custom", path: ["unit"], message: "An ordinal scale has no numbers, so no unit." });
    }
    let low = Infinity;
    let high = -Infinity;
    p.markers.forEach((m, i) => {
      const path = ["markers", i, "value"];
      if (p.scale === "ordinal") {
        if (m.value !== undefined) ctx.addIssue({ code: "custom", path, message: "An ordinal scale has no values." });
      } else if (m.value === undefined) {
        ctx.addIssue({ code: "custom", path, message: "Give this marker a value." });
      } else if (p.scale === "log" && m.value <= 0) {
        ctx.addIssue({ code: "custom", path, message: "A log scale needs values greater than 0." });
      } else {
        low = Math.min(low, m.value);
        high = Math.max(high, m.value);
      }
    });
    const bands = p.bands ?? [];
    if (p.scale === "ordinal") {
      if (bands.length > 0) ctx.addIssue({ code: "custom", path: ["bands"], message: "Bands need numbers." });
      return;
    }
    const spans: { from: number; to: number; index: number }[] = [];
    bands.forEach((b, i) => {
      const path = ["bands", i];
      if (p.scale === "log" && b.from <= 0) {
        ctx.addIssue({ code: "custom", path: [...path, "from"], message: "A log scale needs values greater than 0." });
      } else if (b.from >= b.to) {
        ctx.addIssue({ code: "custom", path, message: "A band runs from a lower to a higher value." });
      } else if (low <= high && (b.from < low || b.to > high)) {
        ctx.addIssue({ code: "custom", path, message: `A band lies inside the markers' range (${low} to ${high}).` });
      } else {
        spans.push({ ...b, index: i });
      }
    });
    spans.sort((a, b) => a.from - b.from);
    for (let k = 1; k < spans.length; k++) {
      if (spans[k].from < spans[k - 1].to) {
        ctx.addIssue({ code: "custom", path: ["bands", spans[k].index], message: "Bands never overlap." });
      }
    }
  });

const tensionSide = z.strictObject({ label: text(40), description: text(200).optional() });

export const tensionSchema = z
  .strictObject({
    left: tensionSide,
    right: tensionSide,
    settings: z
      .array(
        z.strictObject({
          id,
          label: text(40),
          position: z.number().min(0).max(100),
          text: text(400),
          left_effect: text(160).optional(),
          right_effect: text(160).optional(),
        }),
      )
      .min(2)
      .max(7),
    initial: id.optional(),
    recommended: z.strictObject({ setting: id, note: text(200).optional() }).optional(),
  })
  .superRefine((p, ctx) => {
    // The same rules as the server's checkTension.
    const ids = collectIds(p.settings, ["settings"], ctx);
    p.settings.forEach((s, i) => {
      if (i > 0 && s.position <= p.settings[i - 1].position) {
        ctx.addIssue({
          code: "custom",
          path: ["settings", i, "position"],
          message: "Positions rise from one setting to the next.",
        });
      }
    });
    if (p.initial !== undefined && !ids.has(p.initial)) {
      ctx.addIssue({ code: "custom", path: ["initial"], message: `Unknown id "${p.initial}".` });
    }
    if (p.recommended && !ids.has(p.recommended.setting)) {
      ctx.addIssue({
        code: "custom",
        path: ["recommended", "setting"],
        message: `Unknown id "${p.recommended.setting}".`,
      });
    }
  });

export const MAX_VENN_REGION = 6;
export const CLUSTER_TONES = ["trusted", "untrusted", "dmz", "neutral", "accent", "muted"] as const;
/** The security identifiers an item's ref may hold; the same pattern as the schema. */
export const REF_PATTERN = /^(?:T[0-9]{4}(?:\.[0-9]{3})?|CWE-[0-9]{1,5}|CVE-[0-9]{4}-[0-9]{4,7}|CAPEC-[0-9]{1,4})$/;

export const clusterSchema = z
  .strictObject({
    legend: legend.optional(),
    groups: z
      .array(
        z.strictObject({
          id,
          label: text(40),
          tone: z.enum(CLUSTER_TONES).optional(),
          common: text(200),
        }),
      )
      .min(2)
      .max(6),
    items: z
      .array(
        z.strictObject({
          id,
          label: text(40),
          groups: z.array(id).min(1).max(2),
          kind: z.enum(["concept", ...DEVICE_KINDS]).optional(),
          ref: z.string().regex(REF_PATTERN).optional(),
          detail: text(400).optional(),
          icon: icon.optional(),
          color: slot.optional(),
        }),
      )
      .min(2)
      .max(24),
  })
  .superRefine((p, ctx) => {
    // The same rules as the server's checkCluster.
    const groups = collectIds(p.groups, ["groups"], ctx);
    collectIds(p.items, ["items"], ctx);
    const used = new Set<string>();
    const regions = new Map<string, number>();
    p.items.forEach((item, i) => {
      const seen = new Set<string>();
      item.groups.forEach((g, j) => {
        if (!mustExist(g, groups, ["items", i, "groups", j], ctx)) return;
        if (seen.has(g))
          return ctx.addIssue({ code: "custom", path: ["items", i, "groups", j], message: `Duplicate id "${g}".` });
        seen.add(g);
        used.add(g);
      });
      const key = [...seen].sort().join("+");
      const n = (regions.get(key) ?? 0) + 1;
      regions.set(key, n);
      if (n === MAX_VENN_REGION + 1 && groups.size <= 3) {
        ctx.addIssue({
          code: "custom",
          path: ["items", i],
          message: `A drawing of two or three groups holds up to ${MAX_VENN_REGION} items in one region.`,
        });
      }
    });
    p.groups.forEach((g, i) => {
      if (!used.has(g.id))
        ctx.addIssue({ code: "custom", path: ["groups", i], message: `No item belongs to group "${g.id}".` });
    });
    checkLegend(p, ["items"], ctx);
  });

export const MAX_ROW_BITS = 64;
export const bitfieldSchema = z
  .strictObject({
    show_decimal: z.boolean().optional(),
    rows: z
      .array(
        z.strictObject({
          label: text(40),
          fields: z
            .array(z.strictObject({ label: text(30), bits: z.string().regex(/^[01]{1,32}$/), tone: tone.optional() }))
            .min(1)
            .max(8),
        }),
      )
      .min(1)
      .max(4),
  })
  .superRefine((p, ctx) => {
    p.rows.forEach((row, i) => {
      const bits = row.fields.reduce((sum, f) => sum + f.bits.length, 0);
      if (bits > MAX_ROW_BITS) {
        ctx.addIssue({
          code: "custom",
          path: ["rows", i, "fields"],
          message: `A row holds at most ${MAX_ROW_BITS} bits (this one has ${bits}).`,
        });
      }
    });
  });

export const CALCULATOR_TOOLS = ["cidr", "chmod", "password-entropy"] as const;
export const CHMOD_PATTERN = /^([0-7]{3,4}|[r-][w-][xsS-][r-][w-][xsS-][r-][w-][xtT-])$/;
export const CIDR_PATTERN = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})\/(\d{1,2})$/;

export function isCidr(value: string): boolean {
  const m = CIDR_PATTERN.exec(value);
  return m !== null && m.slice(1, 5).every((o) => Number(o) <= 255) && Number(m[5]) <= 32;
}

export const calculatorSchema = z
  .strictObject({ tool: z.enum(CALCULATOR_TOOLS), initial: text(64).optional() })
  .superRefine((p, ctx) => {
    if (p.initial === undefined) return;
    const value = p.initial.trim();
    if (p.tool === "cidr" && !isCidr(value)) {
      ctx.addIssue({
        code: "custom",
        path: ["initial"],
        message: "Use an address with a prefix, like 192.168.1.10/24.",
      });
    }
    if (p.tool === "chmod" && !CHMOD_PATTERN.test(value)) {
      ctx.addIssue({
        code: "custom",
        path: ["initial"],
        message: "Use octal digits like 754, or letters like rwxr-xr--.",
      });
    }
  });

export const stepThroughSchema = z.strictObject({
  steps: z
    .array(
      z.strictObject({
        title: text(80),
        text: text(800),
        parts: z
          .array(z.strictObject({ label: text(40), tone: tone.optional() }))
          .max(8)
          .optional(),
        state: z
          .array(z.strictObject({ label: text(40), value: text(80) }))
          .max(8)
          .optional(),
      }),
    )
    .min(2)
    .max(20),
});

export const knowledgeCheckSchema = z.strictObject({
  questions: z
    .array(
      z
        .strictObject({
          prompt: text(300),
          options: z
            .array(z.strictObject({ text: text(200), correct: z.boolean() }))
            .min(2)
            .max(6),
          explanation: text(600),
        })
        .refine((q) => q.options.some((o) => o.correct), {
          path: ["options"],
          message: "Mark at least one option as correct.",
        }),
    )
    .min(1)
    .max(3),
});

/** Every block type's payload contract, by section type. */
/** A section's sources (D68): one rule for every block type, mirrored from Documents/schemas/sources.json. */
export const sourceKinds = ["paper", "rfc", "docs", "article", "book", "community", "other"] as const;
export const sectionSourcesSchema = z
  .array(
    z.strictObject({
      label: text(200),
      url: z
        .string()
        .max(500)
        .regex(/^https?:\/\/[^\s]+$/),
      kind: z.enum(sourceKinds),
      note: text(200).optional(),
    }),
  )
  .max(8);

export const blockSchemas = {
  prose: proseSchema,
  callout: calloutSchema,
  steps: stepsSchema,
  code: codeSchema,
  media: mediaSchema,
  diagram: diagramSchema,
  "layer-stack": layerStackSchema,
  sequence: sequenceSchema,
  flow: flowSchema,
  tree: treeSchema,
  topology: topologySchema,
  comparison: comparisonSchema,
  timeline: timelineSchema,
  bitfield: bitfieldSchema,
  calculator: calculatorSchema,
  "step-through": stepThroughSchema,
  spectrum: spectrumSchema,
  tension: tensionSchema,
  cluster: clusterSchema,
  "knowledge-check": knowledgeCheckSchema,
  "scene-3d": sceneSchema,
  "script-3d": scriptSchema,
} as const;

export type LayerStack = z.infer<typeof layerStackSchema>;
export type Sequence = z.infer<typeof sequenceSchema>;
export type Flow = z.infer<typeof flowSchema>;
export type Tree = z.infer<typeof treeSchema>;
export type Topology = z.infer<typeof topologySchema>;
export type Comparison = z.infer<typeof comparisonSchema>;
export type Timeline = z.infer<typeof timelineSchema>;
export type Bitfield = z.infer<typeof bitfieldSchema>;
export type Calculator = z.infer<typeof calculatorSchema>;
export type StepThrough = z.infer<typeof stepThroughSchema>;
export type Spectrum = z.infer<typeof spectrumSchema>;
export type Tension = z.infer<typeof tensionSchema>;
export type Cluster = z.infer<typeof clusterSchema>;
export type KnowledgeCheck = z.infer<typeof knowledgeCheckSchema>;
export type Tone = z.infer<typeof tone>;
