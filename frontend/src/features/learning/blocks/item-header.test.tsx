import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { ItemHeader } from "./item-header";

describe("item header", () => {
  it("puts the icon, the label and the marker in their own columns, in that order", () => {
    const { container } = render(
      <ItemHeader icon={<svg data-testid="i" />} marker={<svg data-testid="m" />}>
        A label that is long enough to wrap onto a second and a third line
      </ItemHeader>,
    );
    const slots = [...container.querySelectorAll("[data-slot]")].map((e) => e.getAttribute("data-slot"));
    expect(slots).toEqual(["icon", "label", "marker"]);
    // The label's own column holds the text and neither picture.
    const label = container.querySelector('[data-slot="label"]')!;
    expect(label).toHaveTextContent(/second and a third line/);
    expect(label.querySelector("svg")).toBeNull();
    // The picture columns are one line of the label tall and centre their picture on it.
    for (const slot of ["icon", "marker"]) {
      const cell = container.querySelector(`[data-slot="${slot}"]`)!;
      expect(cell).toHaveClass("h-[1lh]", "items-center", "shrink-0");
    }
  });

  it("draws only the columns it is given", () => {
    const { container } = render(<ItemHeader>Just a label</ItemHeader>);
    expect([...container.querySelectorAll("[data-slot]")].map((e) => e.getAttribute("data-slot"))).toEqual(["label"]);
  });
});
