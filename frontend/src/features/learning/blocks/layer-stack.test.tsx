import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import valid from "../../../../../backend/contracts/blocks/fixtures/layer-stack.valid.json";
import memory from "../../../../../backend/internal/content/blocks/testdata/upgrade/memory-hierarchy.layer-stack.json";
import { Section } from "../components/sections";
import type { LessonSection } from "../types";
import { BlockBoundary } from "./broken-block";
import { VisualBlock } from "./visual-block";

const rina = valid.find((p) => "scopes" in p)!;
const band = (key: string) => document.querySelector<HTMLElement>(`[data-layer="${key}"]`)!;
const opacity = (key: string) => band(key).style.opacity;
// With motion on, a closing panel stays until its width has shrunk (or 400 ms).
const panelGone = () => waitFor(() => expect(screen.queryByTestId("layer-panel")).toBeNull());

async function drawRina() {
  const user = userEvent.setup({ delay: null });
  renderWithProviders(<VisualBlock type="layer-stack" payload={rina} />);
  await screen.findByRole("group", { name: /6 layers in 3 depths/ });
  return user;
}

describe("recursive layer-stack (D105)", () => {
  it("draws the bands deepest first with their depth, and the items at their scope", async () => {
    await drawRina();
    const order = [...document.querySelectorAll("[data-layer]")].map((el) => el.getAttribute("data-layer"));
    expect(order).toEqual(["f", "d", "c", "e", "a", "b"]);
    expect(within(band("f")).getByText("depth 3")).toBeInTheDocument();
    expect(within(band("d")).getByRole("button", { name: /D1/ })).toBeInTheDocument();
    // F1 is an IPC process, a kind that appears in two depths below.
    expect(within(band("f")).getAllByText("repeats in 2 depths below")).toHaveLength(2);
    expect(within(band("f")).getAllByText("↻2")).toHaveLength(2);
  });

  it("picks out a layer with everything it uses on hover, dimming the rest", async () => {
    const user = await drawRina();
    await user.hover(within(band("d")).getByRole("button", { name: /Layer D/ }));
    expect(opacity("d")).toBe("1");
    expect(opacity("a")).toBe("1");
    expect(opacity("b")).toBe("1");
    expect(opacity("f")).toBe("0.15");
    expect(opacity("c")).toBe("0.15");
  });

  it("pins one legend row at a time; a second click or Escape clears it", async () => {
    const user = await drawRina();
    const link = screen.getByRole("button", { name: /^Link layer/ });
    await user.click(link);
    await user.unhover(link);
    expect(link).toHaveAttribute("aria-pressed", "true");
    expect(opacity("a")).toBe("1");
    expect(opacity("d")).toBe("0.15");
    const built = screen.getByRole("button", { name: /^Built layer/ });
    await user.click(built);
    await user.unhover(built);
    expect(link).toHaveAttribute("aria-pressed", "false");
    expect(opacity("d")).toBe("1");
    await user.click(built);
    expect(built).toHaveAttribute("aria-pressed", "false");
    await user.click(link);
    await user.unhover(link);
    await user.keyboard("{Escape}");
    expect(link).toHaveAttribute("aria-pressed", "false");
  });

  it("moves with the arrow keys, selects with Enter and clears with Escape", async () => {
    const user = await drawRina();
    const f = within(band("f")).getByRole("button", { name: /Layer F/ });
    expect(f).toHaveAttribute("tabindex", "0");
    f.focus();
    await user.keyboard("{ArrowDown}");
    expect(within(band("d")).getByRole("button", { name: /Layer D/ })).toHaveFocus();
    await user.keyboard("{ArrowRight}{ArrowRight}");
    const d1 = within(band("d")).getByRole("button", { name: /D1/ });
    expect(d1).toHaveFocus();
    await user.keyboard("{Enter}");
    expect(d1).toHaveAttribute("aria-pressed", "true");
    const panel = screen.getByTestId("layer-panel");
    expect(panel).toHaveTextContent("Sits on");
    expect(panel).toHaveTextContent("A2, B1");
    await user.keyboard("{Escape}");
    await panelGone();
    expect(d1).toHaveFocus();
  });

  it("has no panel until something is selected; selecting it again closes the panel", async () => {
    const user = await drawRina();
    expect(screen.queryByTestId("layer-panel")).toBeNull();
    const d = within(band("d")).getByRole("button", { name: /Layer D/ });
    await user.click(d);
    expect(screen.getByTestId("layer-panel")).toHaveTextContent("Layer D");
    await user.click(d);
    await panelGone();
    expect(d).toHaveAttribute("aria-pressed", "false");
  });

  it("selects a shared point from its button and names the layer that joins the two", async () => {
    const user = await drawRina();
    await user.click(screen.getByRole("button", { name: "Relay point" }));
    const panel = screen.getByTestId("layer-panel");
    expect(panel).toHaveTextContent("Layer A, Layer B");
    expect(panel).toHaveTextContent("Joined by");
    expect(panel).toHaveTextContent("Layer D");
    expect(screen.getByRole("button", { name: "Layer C and Layer D at Edge router" })).toBeInTheDocument();
  });

  it("peels one depth at a time from the top", async () => {
    const user = await drawRina();
    await user.click(screen.getByRole("button", { name: "Peel the layers" }));
    expect(screen.getByText("Step 1 of 3: Layer F")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Peel off one layer" }));
    expect(screen.getByText("Step 2 of 3: Layer D")).toBeInTheDocument();
    expect(opacity("f")).toBe("0.15");
    expect(opacity("d")).toBe("1");
    // Peeling is not a selection: no panel opens.
    expect(screen.queryByTestId("layer-panel")).toBeNull();
    await user.click(within(band("d")).getByRole("button", { name: /Layer D/ }));
    expect(screen.getByTestId("layer-panel")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Back to the top layer" }));
    expect(screen.getByText("Step 1 of 3: Layer F")).toBeInTheDocument();
    await panelGone();
  });

  it("lists kinds, then layers by depth, in the text version", async () => {
    await drawRina();
    const text = screen.getByTestId("layer-stack-text");
    expect(text).toHaveTextContent("Layer kinds");
    expect(text).toHaveTextContent("(in Layer F, Layer D, Layer C, Layer E, Layer A, Layer B)");
    expect(text.textContent!.indexOf("Layer F (depth 3")).toBeLessThan(text.textContent!.indexOf("Layer A (depth 1"));
  });

  it("draws a converted zoom block as a stack with ↻ repeats in the panel", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<VisualBlock type="layer-stack" payload={memory} />);
    await screen.findByRole("group", { name: /4 layers in 4 depths/ });
    // The item each layer opens into says so.
    expect(
      within(band("level-1")).getByRole("button", { name: /One core.*opens into One core's L1 data cache/ }),
    ).toBeInTheDocument();
    await user.click(within(band("level-2")).getByRole("button", { name: /L1 data cache/ }));
    expect(screen.getByTestId("layer-panel")).toHaveTextContent("↻ Repeats");
    expect(screen.getByTestId("layer-panel")).toHaveTextContent("Built on");
  });

  it("keeps a pre-F20 layer-stack as the plain tabbed stack", () => {
    renderWithProviders(<VisualBlock type="layer-stack" payload={valid[1]} />);
    expect(screen.getAllByRole("tab").length).toBe(2);
    expect(screen.queryByRole("group", { name: /layers in/ })).toBeNull();
  });
});

describe("broken blocks (D105)", () => {
  const section = (over: Partial<LessonSection>) =>
    ({ id: "s1", heading: "A heading", type: "layer-stack", payload: {}, ...over }) as LessonSection;

  it("shows the placeholder for a section the server marks broken, keeping its heading", () => {
    renderWithProviders(<Section section={section({ broken: true })} />);
    expect(screen.getByRole("heading", { name: "A heading" })).toBeInTheDocument();
    expect(screen.getByTestId("broken-block")).toHaveTextContent("can't be shown right now");
  });

  it("catches a block that throws while rendering and keeps the rest of the page", () => {
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});
    const Boom = () => {
      throw new Error("boom");
    };
    renderWithProviders(
      <div>
        <BlockBoundary resetKey={1}>
          <Boom />
        </BlockBoundary>
        <p>Still here</p>
      </div>,
    );
    expect(screen.getByTestId("broken-block")).toBeInTheDocument();
    expect(screen.getByText("Still here")).toBeInTheDocument();
    spy.mockRestore();
  });
});
