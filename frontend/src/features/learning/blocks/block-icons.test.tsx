import { screen, waitFor } from "@testing-library/react";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import { BlockIcon } from "@/lib/icons/block-icon";
import { Section } from "../components/sections";
import type { LessonSection } from "../types";
import { VisualBlock } from "./visual-block";

/*
 * D96: an `icon` adds exactly one decorative picture (aria-hidden) and changes no text. The fixtures
 * are the shared ones; the last valid fixture of each block is the first one with an icon added.
 */
const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const fixtures = (type: string): unknown[] => JSON.parse(readFileSync(`${FIXTURES}/${type}.valid.json`, "utf8"));
/** jsdom has no layout; blocks that draw at their real width (cluster) need one. */
vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({
  width: 900,
  height: 0,
  top: 0,
  left: 0,
  right: 900,
  bottom: 0,
  x: 0,
  y: 0,
  toJSON: () => ({}),
});
afterEach(() => vi.clearAllMocks());

const pictures = (el: HTMLElement) => el.querySelectorAll("[data-icon]");

describe.each(["timeline", "comparison", "layer-stack", "tree", "flow", "cluster", "topology", "zoom"])(
  "%s with an icon",
  (type) => {
    it("adds decorative pictures and no text", async () => {
      const [first, ...rest] = fixtures(type);
      let plain = first;
      let withIcon = rest[rest.length - 1];
      if (type === "cluster") {
        // The first fixture has three groups: drawn as circles with no icon on its chips (by design).
        // The second has four, drawn as cards.
        plain = rest[0];
        const copy = structuredClone(plain) as { items: { icon?: string }[] };
        copy.items[0].icon = "lock";
        withIcon = copy;
      }
      const before = renderWithProviders(<VisualBlock type={type} payload={plain} />);
      await waitFor(() => expect(before.container.textContent).not.toBe(""), { timeout: 5000 });
      const text = before.container.textContent;
      before.unmount();
      const after = renderWithProviders(<VisualBlock type={type} payload={withIcon} />);
      // The same icon may appear in more than one place (a table and its cards, a tab and its panel).
      await waitFor(() => expect(pictures(after.container).length).toBeGreaterThan(0), { timeout: 5000 });
      pictures(after.container).forEach((el) => expect(el.getAttribute("aria-hidden")).toBe("true"));
      expect(after.container.textContent).toBe(text);
    });
  },
);

describe("callout and steps", () => {
  it("draws the callout's own icon in place of its tone's", async () => {
    const section = {
      id: "c",
      type: "callout",
      heading: null,
      payload: { text: "Mind this.", tone: "warning", icon: "lock" },
    } as const;
    const { container } = renderWithProviders(<Section section={section} />);
    await waitFor(() => expect(container.querySelector('[data-icon="lock"]')).not.toBeNull());
    expect(container.querySelectorAll("svg")).toHaveLength(1);
  });

  it("accepts a step as text or as text with an icon", async () => {
    const section: LessonSection = {
      id: "s",
      type: "steps",
      heading: null,
      payload: { items: ["Plain step.", { text: "Open a terminal.", icon: "terminal" }] },
    };
    const { container } = renderWithProviders(<Section section={section} />);
    await waitFor(() => expect(container.querySelector('[data-icon="terminal"]')).not.toBeNull());
    expect(screen.getByText("Plain step.")).toBeInTheDocument();
    expect(container.textContent).toContain("Open a terminal.");
    expect(pictures(container)).toHaveLength(1);
  });
});

describe("BlockIcon", () => {
  it("draws on every instance even when another one started the load first", async () => {
    const { container } = renderWithProviders(
      <>
        <BlockIcon id="lock" />
        <BlockIcon id="terminal" />
      </>,
    );
    await waitFor(() => expect(container.querySelectorAll("svg[data-icon]")).toHaveLength(2));
  });

  it("draws nothing visible for an id that is not in the registry, and never throws", async () => {
    const { container } = renderWithProviders(<BlockIcon id="nope" className="size-4" />);
    await new Promise((r) => setTimeout(r, 100));
    expect(container.querySelector("svg")).toBeNull();
  });
});
