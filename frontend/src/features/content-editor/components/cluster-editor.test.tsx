import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { useState } from "react";
import { beforeAll, describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { ClusterEditor } from "./visual-editors";

// The block loads on demand and the preview renders it: transform it once, up front.
beforeAll(() => import("../../learning/blocks/cluster"), 60_000);

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const [attack] = JSON.parse(readFileSync(`${FIXTURES}/cluster.valid.json`, "utf8")) as Record<string, unknown>[];

function Harness({ start }: { start: Record<string, unknown> }) {
  const [payload, setPayload] = useState(start);
  return (
    <>
      <ClusterEditor type="cluster" at="sections.0" payload={payload} errors={{}} replacePayload={setPayload} />
      <output data-testid="payload">{JSON.stringify(payload)}</output>
    </>
  );
}
const current = () => JSON.parse(screen.getByTestId("payload").textContent ?? "{}");

describe("ClusterEditor", () => {
  it("shows every group and item with a live preview", () => {
    renderWithProviders(<Harness start={attack} />);
    expect(screen.getAllByRole("group", { name: /^Group \d/ })).toHaveLength(3);
    expect(screen.getAllByRole("group", { name: /^Item \d/ })).toHaveLength(3);
    expect(screen.getByText("Live preview")).toBeInTheDocument();
  });

  it("an item can sit in two groups and the checkboxes stop a third", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={attack} />);
    const brute = screen.getByRole("group", { name: "Item 1" });
    await user.click(within(brute).getByLabelText("Collection"));
    expect(current().items[0].groups).toEqual(["credential-access", "collection"]);
    expect(within(brute).getByLabelText("Discovery")).toBeDisabled();
  });

  it("an emptied reference is left out, and removing a group takes it out of the items", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={attack} />);
    const brute = screen.getByRole("group", { name: "Item 1" });
    await user.clear(within(brute).getByLabelText(/^Reference/));
    expect("ref" in current().items[0]).toBe(false);
    await user.click(within(screen.getByRole("group", { name: "Group 3" })).getByRole("button", { name: /Remove/ }));
    expect(current().groups).toHaveLength(2);
    expect(current().items[2].groups).toEqual(["credential-access"]);
  });

  it("adds a group and an item with fresh ids", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={attack} />);
    await user.click(screen.getByRole("button", { name: "Add group" }));
    await user.click(screen.getByRole("button", { name: "Add item" }));
    const p = current();
    expect(p.groups.at(-1).id).toBe("group-4");
    expect(p.items.at(-1).id).toBe("item-4");
    expect(p.items.at(-1).groups).toEqual(["credential-access"]);
  });
});
