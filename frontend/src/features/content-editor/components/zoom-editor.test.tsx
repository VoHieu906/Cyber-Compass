import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { useState } from "react";
import { beforeAll, describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { ZoomEditor } from "./visual-editors";

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const valid = (JSON.parse(readFileSync(`${FIXTURES}/zoom.valid.json`, "utf8")) as Record<string, unknown>[])[0];

function Harness({ start, errors = {} }: { start: Record<string, unknown>; errors?: Record<string, string[]> }) {
  const [payload, setPayload] = useState(start);
  return (
    <>
      <ZoomEditor type="zoom" at="sections.0" payload={payload} errors={errors} replacePayload={setPayload} />
      <output data-testid="payload">{JSON.stringify(payload)}</output>
    </>
  );
}
const current = () => JSON.parse(screen.getByTestId("payload").textContent ?? "{}");

// The block loads on demand and pulls in Motion: transform it once, up front, so a busy machine cannot time a test out.
beforeAll(() => import("../../learning/blocks/zoom"), 60_000);

describe("ZoomEditor", () => {
  it("shows the levels and a live preview of the learner's block", async () => {
    renderWithProviders(<Harness start={valid} />);
    expect(screen.getAllByRole("group", { name: /^Level \d/ })).toHaveLength(3);
    expect(screen.getByText("Live preview")).toBeInTheDocument();
    // The preview is the learner's renderer, loaded on demand: its level title appears beside the form's own field.
    expect(
      (await screen.findAllByRole("heading", { name: "From the CPU core to the disk" }, { timeout: 5000 })).length,
    ).toBeGreaterThan(0);
  });

  it("edits a title and picks the zoom target from the level's own items", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={valid} />);
    const level2 = screen.getByRole("group", { name: "Level 2" });
    const title = within(level2).getByLabelText("Level title");
    await user.clear(title);
    await user.type(title, "Three caches");
    await user.selectOptions(within(level2).getByLabelText("Zoom into"), "l2");
    expect(current().levels[1].title).toBe("Three caches");
    expect(current().levels[1].focus).toBe("l2");
  });

  it("the last level has no zoom target, and only the first has no 'same as above'", () => {
    renderWithProviders(<Harness start={valid} />);
    expect(within(screen.getByRole("group", { name: "Level 3" })).queryByLabelText("Zoom into")).toBeNull();
    expect(within(screen.getByRole("group", { name: "Level 1" })).queryByLabelText("Same as above")).toBeNull();
    expect(within(screen.getByRole("group", { name: "Level 2" })).getByLabelText("Same as above")).toBeInTheDocument();
  });

  it("adding a level appends one with two items and gives the former last level a target", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={valid} />);
    await user.click(screen.getByRole("button", { name: "Add level" }));
    const levels = current().levels;
    expect(levels).toHaveLength(4);
    expect(levels[3].items).toHaveLength(2);
    expect(levels[3].focus).toBeUndefined();
    expect(levels[2].focus).toBe(levels[2].items[0].id);
  });

  it("removing the item a level zooms into clears that target; removing the last level drops the target above", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={valid} />);
    await user.click(
      within(screen.getByRole("group", { name: "Level 2" })).getByRole("button", { name: "Remove Item 3" }),
    );
    expect(current().levels[1].items.map((i: { id: string }) => i.id)).toEqual(["l1", "l2", "ram"]);
    expect(current().levels[1].focus).toBe("l1");
    await user.click(screen.getByRole("button", { name: "Remove Level 3" }));
    expect(current().levels).toHaveLength(2);
    expect(current().levels[1].focus).toBeUndefined();
  });

  it("adds an item with a fresh id and shows the server's error under the field", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(
      <Harness start={valid} errors={{ "sections.0.payload.levels.0.items.1.label": ["Too long."] }} />,
    );
    await user.click(within(screen.getByRole("group", { name: "Level 1" })).getByRole("button", { name: "Add item" }));
    const ids = current().levels[0].items.map((i: { id: string }) => i.id);
    expect(new Set(ids).size).toBe(ids.length);
    expect(screen.getByText("Too long.")).toBeInTheDocument();
  });
});
