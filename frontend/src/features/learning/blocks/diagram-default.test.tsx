import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { act } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { Cluster } from "./cluster";
import { FlowLoop } from "./flow-loop";
import { Flow, Tree } from "./graph-blocks";
import { clusterSchema, flowSchema, topologySchema, treeSchema } from "./schemas";
import { Topology } from "./topology";

/*
 * Every flow, tree, topology and cluster in the course and post files, drawn as stored (F25, D112). Colours are
 * optional: a block without them must keep exactly the DOM it had before colours existed. The snapshot was written on
 * the code before F25 and is the "unchanged default" check; regenerate it (`-u`) only for an intended change of the
 * default look.
 */
type Row = { uuid: string; type: string; payload: unknown };
const golden = JSON.parse(
  readFileSync(resolve(__dirname, "../../../../../backend/test/golden/testdata/content.golden.json"), "utf8"),
) as { lesson_sections: Row[]; post_sections: Row[] };
const rows = [...golden.lesson_sections, ...golden.post_sections]
  .filter((r) => ["flow", "tree", "topology", "cluster"].includes(r.type))
  .sort((a, b) => a.uuid.localeCompare(b.uuid));

function draw(r: Row) {
  switch (r.type) {
    case "flow": {
      const data = flowSchema.parse(r.payload);
      return data.layout === "loop" ? <FlowLoop data={data} /> : <Flow data={data} />;
    }
    case "tree":
      return <Tree data={treeSchema.parse(r.payload)} />;
    case "topology":
      return <Topology data={topologySchema.parse(r.payload)} />;
    default:
      return <Cluster data={clusterSchema.parse(r.payload)} />;
  }
}

describe("diagrams without colours", () => {
  it("finds the stored diagrams", () => expect(rows.length).toBeGreaterThanOrEqual(40));

  for (const r of rows) {
    it(`draws ${r.type} ${r.uuid} as before`, async () => {
      const { container } = renderWithProviders(draw(r));
      // Block icons load on first use (D96); wait for them so the drawing is the same whatever ran before.
      await act(async () => {
        await import("@/lib/icons/lucide.generated");
        await new Promise((done) => setTimeout(done, 0));
      });
      // React's generated ids depend on how many components rendered before; they carry no look.
      const html = container.innerHTML.replace(/_r_[0-9a-z]+_/g, "_r_");
      await expect(html).toMatchFileSnapshot(`./__snapshots__/diagram-default/${r.uuid}.html`);
    });
  }
});
