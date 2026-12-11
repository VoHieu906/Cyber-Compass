import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { StepFrame } from "./stepper";

function Demo({ total = 3 }: { total?: number }) {
  const [current, setCurrent] = useState(0);
  return (
    <>
      <button>outside</button>
      <StepFrame current={current} total={total} onChange={setCurrent}>
        <input aria-label="note" />
        <button>inside</button>
        <p>Showing {current + 1}</p>
      </StepFrame>
    </>
  );
}

const prev = () => screen.getByRole("button", { name: "Previous step" });
const next = () => screen.getByRole("button", { name: "Next step" });
const startOver = () => screen.getByRole("button", { name: "Start over" });

describe("StepFrame", () => {
  it("starts on step 1 with Previous and Start over disabled", () => {
    renderWithProviders(<Demo />);
    expect(screen.getByText("Step 1 of 3")).toBeInTheDocument();
    expect(prev()).toBeDisabled();
    expect(startOver()).toBeDisabled();
    expect(next()).toBeEnabled();
  });

  it("steps with the arrows; Next is disabled on the last step and Start over returns to step 1", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Demo />);
    await user.click(next());
    await user.click(next());
    expect(screen.getByText("Step 3 of 3")).toBeInTheDocument();
    expect(next()).toBeDisabled();
    expect(prev()).toBeEnabled();
    await user.click(prev());
    expect(screen.getByText("Showing 2")).toBeInTheDocument();
    await user.click(startOver());
    expect(screen.getByText("Showing 1")).toBeInTheDocument();
    expect(startOver()).toBeDisabled();
  });

  it("steps with ArrowRight and ArrowLeft only while focus is inside the block", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Demo />);
    screen.getByRole("button", { name: "outside" }).focus();
    await user.keyboard("{ArrowRight}");
    expect(screen.getByText("Showing 1")).toBeInTheDocument();

    screen.getByRole("button", { name: "inside" }).focus();
    await user.keyboard("{ArrowRight}{ArrowRight}");
    expect(screen.getByText("Showing 3")).toBeInTheDocument();
    await user.keyboard("{ArrowRight}");
    expect(screen.getByText("Showing 3")).toBeInTheDocument();
    await user.keyboard("{ArrowLeft}");
    expect(screen.getByText("Showing 2")).toBeInTheDocument();
  });

  it("leaves the arrow keys to a text field and to modified keys", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Demo />);
    await user.click(screen.getByRole("textbox", { name: "note" }));
    await user.keyboard("{ArrowRight}");
    expect(screen.getByText("Showing 1")).toBeInTheDocument();

    screen.getByRole("button", { name: "inside" }).focus();
    await user.keyboard("{Shift>}{ArrowRight}{/Shift}");
    expect(screen.getByText("Showing 1")).toBeInTheDocument();
  });
});
