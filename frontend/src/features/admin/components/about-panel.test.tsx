import { screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";

const getHealth = vi.fn();
vi.mock("@/features/system/api", () => ({ getHealth: () => getHealth() }));
vi.mock("@/lib/app-version", async (importOriginal) => ({
  ...(await importOriginal<typeof import("@/lib/app-version")>()),
  APP_BUILD: { version: "1.1.0", sha: "abc1234", builtAt: "2026-12-20T09:30:00Z" },
}));

import { AboutPanel } from "./about-panel";

const health = { status: "ok", database: "ok", version: "1.1.0", sha: "abc1234", built_at: "2026-12-20T09:20:00Z" };

describe("AboutPanel", () => {
  beforeEach(() => getHealth.mockReset());

  it("lists the frontend and API builds, with no warning when they match", async () => {
    getHealth.mockResolvedValue(health);
    renderWithProviders(<AboutPanel />);
    expect(await screen.findByText("2026-12-20T09:20:00Z")).toBeInTheDocument();
    expect(screen.getByRole("row", { name: /Frontend/ })).toHaveTextContent("1.1.0abc12342026-12-20T09:30:00Z");
    expect(screen.queryByText(/different builds/)).toBeNull();
  });

  it("warns when the API runs another version or commit", async () => {
    getHealth.mockResolvedValue({ ...health, version: "1.0.0", sha: "baa7421" });
    renderWithProviders(<AboutPanel />);
    expect(await screen.findByRole("status")).toHaveTextContent("The frontend and the API are different builds");
  });
});
