import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { beforeAll, describe, expect, it } from "vitest";
import { layerStackSchema } from "@/features/learning/blocks/schemas";
import { renderWithProviders } from "@/test/render";
import valid from "../../../../../backend/contracts/blocks/fixtures/layer-stack.valid.json";
import { LayerStackEditor } from "./layer-stack-editor";

// The RINA form is large: in jsdom a change re-renders it in seconds under a loaded full run, hence 60 s timeouts.
// The stage loads on demand and the preview renders it: transform it once, up front.
beforeAll(() => import("../../learning/blocks/layer-stack-recursive"), 60_000);

const rina = valid.find((p) => "scopes" in p) as Record<string, unknown>;

function Harness({ start }: { start: Record<string, unknown> }) {
  const [payload, setPayload] = useState(start);
  return (
    <>
      <LayerStackEditor
        type="layer-stack"
        at="sections.0"
        payload={payload}
        errors={{}}
        replacePayload={setPayload}
        blockType={undefined}
        onJsonValidity={() => {}}
      />
      <output data-testid="payload">{JSON.stringify(payload)}</output>
    </>
  );
}
const current = () => JSON.parse(screen.getByTestId("payload").textContent ?? "{}");

describe("LayerStackEditor (D105)", () => {
  it("edits a plain stack; shared points only appear once there are scopes", () => {
    renderWithProviders(<Harness start={valid[0] as Record<string, unknown>} />);
    expect(screen.getAllByRole("group", { name: /^(Top|Bottom)$/ })).toHaveLength(2);
    expect(screen.queryByText("Shared points")).toBeNull();
    expect(screen.getByText("Live preview")).toBeInTheDocument();
  });

  it("builds a recursive stack from nothing: a layer on another gets ids without typing any, and stays valid", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={{ layers: [{ name: "Bottom" }, { name: "Top" }] }} />);
    const top = screen.getByRole("group", { name: "Top" });
    await user.click(within(within(top).getByRole("group", { name: "Built on" })).getByLabelText("Bottom"));
    const p = current();
    expect(p.layers[0].id).toBe("layer-1");
    expect(p.layers[1].uses).toEqual(["layer-1"]);
    expect(layerStackSchema.safeParse(p).success).toBe(true);
  });

  it("asks for an open side's label only once the side is open, and drops it with the side (review 6)", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={{ layers: [{ name: "Bottom" }, { name: "Top" }] }} />);
    const top = () => screen.getByRole("group", { name: "Top" });
    expect(within(top()).queryByLabelText(/Label at the open side/)).toBeNull();
    await user.selectOptions(within(top()).getByLabelText("Continues beyond the picture"), "end");
    await user.type(within(top()).getByLabelText(/Label at the open side/), "to the next network");
    expect(current().layers[1]).toMatchObject({ open: "end", open_label: "to the next network" });
    expect(layerStackSchema.safeParse(current()).success).toBe(true);
    await user.selectOptions(within(top()).getByLabelText("Continues beyond the picture"), "");
    expect(current().layers[1].open).toBeUndefined();
    expect(current().layers[1].open_label).toBeUndefined();
  });

  it("removing a scope takes it out of every span, item and shared point", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={rina} />);
    await user.click(within(screen.getByRole("group", { name: "Scope 2" })).getByRole("button", { name: /Remove/ }));
    const p = current();
    expect(p.scopes.map((s: { id: string }) => s.id)).toEqual(["edge-1", "edge-2"]);
    expect(p.layers.find((l: { id: string }) => l.id === "a").span).toEqual(["edge-1"]);
    expect(
      p.layers.find((l: { id: string }) => l.id === "d").items.find((i: { id: string }) => i.id === "d1").at,
    ).toBeUndefined();
    expect(p.overlaps).toBeUndefined();
  });

  it("removing a layer takes it out of what uses it", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={rina} />);
    await user.click(
      within(screen.getByRole("group", { name: "Layer C" })).getAllByRole("button", { name: /Remove/ })[0],
    );
    expect(current().layers.find((l: { id: string }) => l.id === "f").uses).toEqual(["d", "e"]);
  });

  it("adds a connection between two items; a kind brings its line style (D107)", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={rina} />);
    await user.click(screen.getByRole("button", { name: "Add connection" }));
    const row = screen.getByRole("group", { name: "Connection 7" });
    await user.selectOptions(within(row).getByLabelText("From"), "e1");
    await user.selectOptions(within(row).getByLabelText("To"), "b2");
    await user.selectOptions(within(row).getByLabelText("Kind"), "relay");
    const p = current();
    expect(p.links[6]).toEqual({ from: "e1", to: "b2", style: "bold", arrow: "end", kind: "relay" });
    expect(layerStackSchema.safeParse(p).success).toBe(true);
  }, 60_000);

  it("a connection kind's new line style restyles its connections", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={rina} />);
    const kind = screen
      .getAllByDisplayValue("Relay")
      .map((el) => el.closest("fieldset")!)
      .find((f) => f.getAttribute("aria-label")?.startsWith("Connection kind"))!;
    await user.selectOptions(within(kind).getByLabelText("Line"), "dotted");
    const p = current();
    expect(p.links.filter((k: { kind?: string }) => k.kind === "relay").map((k: { style: string }) => k.style)).toEqual([
      "dotted",
      "dotted",
    ]);
  }, 60_000);

  it("removing an item takes away its connections", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={rina} />);
    // Role queries over the whole RINA form are slow in jsdom: find the item's row by its label's value.
    const d1 = screen.getByDisplayValue("D1").closest("fieldset")!;
    await user.click(within(d1).getAllByRole("button", { name: /Remove/ })[0]);
    const p = current();
    expect(p.links.some((k: { from: string }) => k.from === "d1")).toBe(false);
    expect(p.links).toHaveLength(4);
  }, 60_000);

  it("switches to JSON and back on the same payload", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={rina} />);
    await user.click(screen.getByRole("button", { name: "Edit as JSON" }));
    expect(screen.getByRole("button", { name: "Edit as a form" })).toHaveAttribute("aria-pressed", "true");
    await user.click(screen.getByRole("button", { name: "Edit as a form" }));
    expect(screen.getByRole("group", { name: "Layer F" })).toBeInTheDocument();
  }, 60_000);
});

describe("a broken section in the editor (D105)", () => {
  it("says learners see a placeholder and lists the issues, worded", async () => {
    const { SectionCard } = await import("./section-card");
    renderWithProviders(
      <SectionCard
        section={{
          id: "11111111-1111-4111-8111-111111111111",
          type: "zoom",
          heading: "Old zoom",
          payload: {},
          issues: [{ path: "type", code: "conversion_failed", message: "x", params: { to: "layer-stack" } }],
        }}
        index={0}
        count={1}
        blockType={undefined}
        errors={{}}
        onChange={() => {}}
        onMove={() => {}}
        onRemove={() => {}}
        onJsonValidity={() => {}}
      />,
    );
    const note = screen.getByRole("note");
    expect(note).toHaveTextContent("Learners see a placeholder here");
    expect(note).toHaveTextContent("could not be converted to the new format");
    expect(screen.getByRole("listitem", { name: /Block 1/ })).toHaveAttribute("data-broken", "true");
  });

  it("opens a broken layer stack of any shape as JSON instead of crashing the form", async () => {
    const { SectionCard } = await import("./section-card");
    renderWithProviders(
      <SectionCard
        section={{
          id: "22222222-2222-4222-8222-222222222222",
          type: "layer-stack",
          heading: "Mangled",
          payload: { layers: [null], scopes: { a: 1 } } as never,
          issues: [{ path: "payload.layers.0", code: "type", message: "x" }],
        }}
        index={0}
        count={1}
        blockType={undefined}
        errors={{}}
        onChange={() => {}}
        onMove={() => {}}
        onRemove={() => {}}
        onJsonValidity={() => {}}
      />,
    );
    expect(screen.getByRole("note")).toHaveTextContent("Learners see a placeholder here");
    expect(screen.queryByRole("button", { name: "Edit as JSON" })).toBeNull();
    const values = screen.getAllByRole("textbox").map((el) => (el as HTMLTextAreaElement).value);
    expect(values.some((v) => v.includes('"layers"') && v.includes("null"))).toBe(true);
  }, 15_000);

  it("says the stored problems are history once the broken block is edited", async () => {
    const { SectionCard } = await import("./section-card");
    const issues = [{ path: "payload.layers.0", code: "type", message: "x" }];
    function Harness() {
      const [text, setText] = useState("Before");
      return (
        <>
          <button type="button" onClick={() => setText(text === "Before" ? "After" : "Before")}>
            toggle
          </button>
          <SectionCard
            section={
              {
                id: "33333333-3333-4333-8333-333333333333",
                type: "callout",
                heading: "Edited",
                issues,
                payload: { tone: "note", text },
              } as never
            }
            index={0}
            count={1}
            blockType={undefined}
            errors={{}}
            onChange={() => {}}
            onMove={() => {}}
            onRemove={() => {}}
            onJsonValidity={() => {}}
          />
        </>
      );
    }
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness />);
    expect(screen.getByRole("note")).not.toHaveTextContent("You changed this block");
    await user.click(screen.getByRole("button", { name: "toggle" }));
    expect(screen.getByRole("note")).toHaveTextContent("You changed this block since it was loaded");
    await user.click(screen.getByRole("button", { name: "toggle" }));
    expect(screen.getByRole("note")).not.toHaveTextContent("You changed this block");
  }, 15_000);
});
