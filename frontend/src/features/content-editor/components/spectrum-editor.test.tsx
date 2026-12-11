import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { useState } from "react";
import { beforeAll, describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { SpectrumEditor } from "./visual-editors";

// The block loads on demand and the preview renders it: transform it once, up front.
beforeAll(() => import("../../learning/blocks/spectrum"), 60_000);

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const [memory, , rings] = JSON.parse(readFileSync(`${FIXTURES}/spectrum.valid.json`, "utf8")) as Record<
  string,
  unknown
>[];

function Harness({ start, errors = {} }: { start: Record<string, unknown>; errors?: Record<string, string[]> }) {
  const [payload, setPayload] = useState(start);
  return (
    <>
      <SpectrumEditor type="spectrum" at="sections.0" payload={payload} errors={errors} replacePayload={setPayload} />
      <output data-testid="payload">{JSON.stringify(payload)}</output>
    </>
  );
}
const current = () => JSON.parse(screen.getByTestId("payload").textContent ?? "{}");

describe("SpectrumEditor", () => {
  it("shows the scale, unit, ends, bands and markers, with a live preview", () => {
    renderWithProviders(<Harness start={memory} />);
    expect(screen.getByLabelText("Scale")).toHaveValue("log");
    expect(screen.getByLabelText(/^Unit/)).toHaveValue("ns");
    expect(screen.getByLabelText("Low end")).toHaveValue("Faster");
    expect(screen.getAllByRole("group", { name: /^Marker \d/ })).toHaveLength(4);
    expect(screen.getAllByRole("group", { name: /^Band \d/ })).toHaveLength(1);
    expect(screen.getByText("Live preview")).toBeInTheDocument();
  });

  it("edits a label and a value, and reads a number such as 1e6", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={memory} />);
    const first = screen.getByRole("group", { name: "Marker 1" });
    const label = within(first).getByLabelText("Label");
    await user.clear(label);
    await user.type(label, "L1 cache");
    const value = within(first).getByLabelText("Value");
    await user.clear(value);
    await user.type(value, "1e6");
    expect(current().markers[0].label).toBe("L1 cache");
    expect(current().markers[0].value).toBe(1000000);
    await user.clear(value);
    expect(current().markers[0].value).toBeUndefined();
  });

  it("an ordinal scale has no unit, values or bands; switching to it drops them", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={memory} />);
    await user.selectOptions(screen.getByLabelText("Scale"), "ordinal");
    const p = current();
    expect(p.scale).toBe("ordinal");
    expect(p.unit).toBeUndefined();
    expect(p.bands).toBeUndefined();
    expect(p.markers.every((m: { value?: number }) => m.value === undefined)).toBe(true);
    expect(screen.queryByLabelText(/^Unit/)).toBeNull();
    expect(screen.queryByLabelText("Value")).toBeNull();
    expect(screen.queryByRole("button", { name: "Add band" })).toBeNull();
  });

  it("an ordinal spectrum shows no value fields", () => {
    renderWithProviders(<Harness start={rings} />);
    expect(screen.queryByLabelText("Value")).toBeNull();
    expect(screen.getAllByRole("group", { name: /^Marker \d/ })).toHaveLength(4);
  });

  it("adds a marker with a fresh id and a band, up to the limits; the last two markers cannot be removed", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Harness start={memory} />);
    await user.click(screen.getByRole("button", { name: "Add marker" }));
    const ids = current().markers.map((m: { id: string }) => m.id);
    expect(ids).toHaveLength(5);
    expect(new Set(ids).size).toBe(5);
    await user.click(screen.getByRole("button", { name: "Add band" }));
    expect(current().bands).toHaveLength(2);

    await user.click(screen.getByRole("button", { name: "Remove Marker 5" }));
    await user.click(screen.getByRole("button", { name: "Remove Marker 4" }));
    await user.click(screen.getByRole("button", { name: "Remove Marker 3" }));
    expect(current().markers).toHaveLength(2);
    expect(screen.queryByRole("button", { name: /^Remove Marker/ })).toBeNull();
  });

  it("shows the server's error under the field", () => {
    renderWithProviders(
      <Harness start={memory} errors={{ "sections.0.payload.markers.1.value": ["Give this marker a value."] }} />,
    );
    expect(screen.getByText("Give this marker a value.")).toBeInTheDocument();
  });
});
