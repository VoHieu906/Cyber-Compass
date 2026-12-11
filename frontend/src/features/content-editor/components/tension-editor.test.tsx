import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { useState } from "react";
import { beforeAll, describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { TensionEditor } from "./visual-editors";

// The block loads on demand and the preview renders it: transform it once, up front.
beforeAll(() => import("../../learning/blocks/tension"), 60_000);

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const [slice, isolation] = JSON.parse(readFileSync(`${FIXTURES}/tension.valid.json`, "utf8")) as Record<
  string,
  unknown
>[];

function Harness({ start, errors = {} }: { start: Record<string, unknown>; errors?: Record<string, string[]> }) {
  const [payload, setPayload] = useState(start);
  return (
    <>
      <TensionEditor type="tension" at="sections.0" payload={payload} errors={errors} replacePayload={setPayload} />
      <output data-testid="payload">{JSON.stringify(payload)}</output>
    </>
  );
}
const current = () => JSON.parse(screen.getByTestId("payload").textContent ?? "{}");

describe("TensionEditor", () => {
  it("shows both sides, every setting and a live preview", () => {
    renderWithProviders(<Harness start={slice} />);
    expect(screen.getByLabelText("Left side")).toHaveValue("Response time");
    expect(screen.getByLabelText("Right side")).toHaveValue("Less switching waste");
    expect(screen.getAllByRole("group", { name: /^Setting \d/ })).toHaveLength(2);
    expect(screen.getByText("Live preview")).toBeInTheDocument();
  });

  it("edits a setting's label, position (as a number) and effects", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={slice} />);
    const first = screen.getByRole("group", { name: "Setting 1" });
    const label = within(first).getByLabelText("Label");
    await user.clear(label);
    await user.type(label, "5 ms");
    const position = within(first).getByLabelText(/^Position/);
    await user.clear(position);
    await user.type(position, "12.5");
    await user.type(within(first).getByLabelText(/^Left side gains or loses/), " Extra.");
    const s = current().settings[0];
    expect(s.label).toBe("5 ms");
    expect(s.position).toBe(12.5);
    expect(s.left_effect).toMatch(/Extra\.$/);
  });

  it("an emptied optional effect is left out of the payload", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={slice} />);
    await user.clear(
      within(screen.getByRole("group", { name: "Setting 1" })).getByLabelText(/^Right side gains or loses/),
    );
    expect("right_effect" in current().settings[0]).toBe(false);
  });

  it("adds a setting with a fresh id after the last one, up to 7, and removes down to 2", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={slice} />);
    await user.click(screen.getByRole("button", { name: "Add setting" }));
    const added = current().settings;
    expect(added).toHaveLength(3);
    expect(new Set(added.map((s: { id: string }) => s.id)).size).toBe(3);
    expect(added[2].position).toBeGreaterThan(added[1].position);
    for (let i = 0; i < 4; i++) await user.click(screen.getByRole("button", { name: "Add setting" }));
    expect(current().settings).toHaveLength(7);
    expect(screen.queryByRole("button", { name: "Add setting" })).toBeNull();
    for (const n of [7, 6, 5, 4, 3]) await user.click(screen.getByRole("button", { name: `Remove Setting ${n}` }));
    expect(current().settings).toHaveLength(2);
    expect(screen.queryByRole("button", { name: /^Remove Setting/ })).toBeNull();
  });

  it("removing the setting that `initial` or `recommended` names clears the reference", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={isolation} />);
    expect(current().initial).toBe("c");
    expect(current().recommended.setting).toBe("b");
    await user.click(screen.getByRole("button", { name: "Remove Setting 3" })); // c
    await user.click(screen.getByRole("button", { name: "Remove Setting 2" })); // b
    expect(current().initial).toBeUndefined();
    expect(current().recommended).toBeUndefined();
  });

  it("picks the starting and the recommended setting from the settings, and a note", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={slice} />);
    await user.selectOptions(screen.getByLabelText("Recommended setting"), "100-ms");
    expect(current().recommended).toEqual({ setting: "100-ms" });
    await user.type(screen.getByLabelText(/^Why it is recommended/), "The sweet spot.");
    expect(current().recommended).toEqual({ setting: "100-ms", note: "The sweet spot." });
    await user.selectOptions(screen.getByLabelText("Recommended setting"), "");
    expect(current().recommended).toBeUndefined();
    await user.selectOptions(screen.getByLabelText("Starts at"), "100-ms");
    expect(current().initial).toBe("100-ms");
  });

  it("shows the server's error under the field", () => {
    renderWithProviders(
      <Harness start={slice} errors={{ "sections.0.payload.settings.1.position": ["Positions rise."] }} />,
    );
    expect(screen.getByText("Positions rise.")).toBeInTheDocument();
  });
});
