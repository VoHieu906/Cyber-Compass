import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { afterEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import { FlowLoop as Flow } from "./flow-loop";
import { derivedLoopKind, type Flow as FlowData } from "./schemas";

const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const fixtures = JSON.parse(readFileSync(`${FIXTURES}/flow.valid.json`, "utf8")) as FlowData[];
const balancing = fixtures.find((f) => f.loop_kind === "balancing")!;
const plain = fixtures.find((f) => f.layout === "loop" && !f.loop_kind)!;

function widthOf(px: number) {
  vi.spyOn(HTMLElement.prototype, "getBoundingClientRect").mockReturnValue({
    width: px,
    height: 0,
    top: 0,
    left: 0,
    right: px,
    bottom: 0,
    x: 0,
    y: 0,
    toJSON: () => ({}),
  });
}
afterEach(() => vi.restoreAllMocks());

describe("flow loop layout", () => {
  it("draws the ring, the legend and the authored kind", () => {
    widthOf(900);
    renderWithProviders(<Flow data={balancing} />);
    expect(screen.getByTestId("loop-svg")).toBeInTheDocument();
    expect(screen.getByTestId("loop-kind")).toHaveTextContent("Balancing");
    const legend = within(screen.getByTestId("loop-legend"));
    expect(legend.getByText(/same way/)).toBeInTheDocument();
    expect(legend.getByText(/opposite way/)).toBeInTheDocument();
    expect(legend.getByText(/delay/)).toBeInTheDocument();
  });

  it("shows no kind unless the author wrote one, and no legend without marks", () => {
    widthOf(900);
    renderWithProviders(<Flow data={plain} />);
    expect(screen.queryByTestId("loop-kind")).toBeNull();
    expect(screen.queryByTestId("loop-legend")).toBeNull();
  });

  it("becomes a list that returns to the first step when the ring does not fit", () => {
    widthOf(200);
    renderWithProviders(<Flow data={balancing} />);
    const list = within(screen.getByTestId("loop-stacked"));
    expect(list.getAllByRole("button").length).toBe(balancing.loop!.length);
    expect(list.getByText(/back to Load/)).toBeInTheDocument();
  });

  it("walks the ring one step at a time and says what each step does", async () => {
    widthOf(900);
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Flow data={balancing} />);
    await user.click(screen.getByRole("button", { name: "Walk the loop" }));
    await user.click(screen.getByRole("button", { name: "Next step" }));
    expect(screen.getByTestId("loop-walk")).toHaveTextContent(
      "Queue → Wait (moves the next step the same way, with a delay)",
    );
  });

  it("derives the kind from the effects: an odd number of opposite edges balances", () => {
    expect(derivedLoopKind(balancing, balancing.loop!)).toBe("balancing");
    expect(derivedLoopKind(plain, plain.loop!)).toBeNull();
  });
});
