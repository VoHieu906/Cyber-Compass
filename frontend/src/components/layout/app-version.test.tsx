import { fireEvent, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";

vi.mock("@/lib/app-version", () => ({
  APP_BUILD: { version: "1.1.0", sha: "abc1234", builtAt: "2026-12-20T09:30:00Z" },
}));

import { AppVersion } from "./app-version";

describe("AppVersion", () => {
  it("shows the version and describes it with the commit and build date", () => {
    renderWithProviders(<AppVersion />);
    const version = screen.getByText("v1.1.0");
    expect(version).toHaveAccessibleDescription("Build abc1234, 2026-12-20");
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("opens the details on keyboard focus and closes them on Escape", async () => {
    renderWithProviders(<AppVersion />);
    await userEvent.tab();
    expect(screen.getByText("v1.1.0")).toHaveFocus();
    expect(screen.getByRole("tooltip")).toHaveTextContent("Build abc1234, 2026-12-20");
    await userEvent.keyboard("{Escape}");
    expect(screen.queryByRole("tooltip")).toBeNull();
  });

  it("opens the details on hover", () => {
    renderWithProviders(<AppVersion />);
    fireEvent.mouseEnter(screen.getByText("v1.1.0").parentElement!);
    expect(screen.getByRole("tooltip")).toBeVisible();
  });
});
