import { screen, within } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import type { PackageReport } from "../types";
import { ReportView } from "./report-view";

vi.mock("next/navigation", () => ({ useRouter: () => ({ push: vi.fn() }), usePathname: () => "/admin/labs" }));

const lab = (over: Partial<PackageReport["documents"][number]> = {}): PackageReport => ({
  kind: "lab",
  generator: "Pest",
  valid: true,
  issues: [],
  warnings: [],
  documents: [
    {
      type: "lab",
      slug: "my-lab",
      title: "My lab",
      id: 7,
      is_new: false,
      chapter: null,
      lock_version: 1,
      fingerprint: null,
      changes: [],
      fields: [
        { field: "title", change: "changed" },
        { field: "scenario", change: "changed" },
      ],
      breaking: true,
      ...over,
    },
  ],
});

describe("the report of a lab package", () => {
  it("lists the fields by name, says publishing restarts attempts, and says the import is only a draft", () => {
    renderWithProviders(<ReportView report={lab()} linked />);

    const region = screen.getByRole("region", { name: "My lab" });
    expect(within(region).getByText("Lab draft", { exact: false })).toBeInTheDocument();
    expect(within(region).getByText("Title")).toBeInTheDocument();
    expect(within(region).getByText("Scenario")).toBeInTheDocument();
    expect(within(region).getByText(/attempts in progress start over/)).toBeInTheDocument();
    expect(within(region).getByText(/nothing goes live until you publish/)).toBeInTheDocument();
    expect(within(region).getByRole("link", { name: "My lab" })).toHaveAttribute("href", "/admin/labs/7");
  });

  it("calls a new lab a draft and shows no restart warning when nothing is breaking", () => {
    renderWithProviders(
      <ReportView
        report={lab({ is_new: true, id: null, breaking: false, fields: [{ field: "title", change: "added" }] })}
      />,
    );

    expect(screen.getByText(/New lab \(draft\)/)).toBeInTheDocument();
    expect(screen.queryByText(/attempts in progress start over/)).not.toBeInTheDocument();
  });

  it("shows the errors by place with the text to paste back to the chatbot", () => {
    renderWithProviders(
      <ReportView
        report={{
          ...lab(),
          valid: false,
          issues: [{ path: "document.title", code: "required", message: "This field is required." }],
        }}
      />,
    );

    expect(screen.getByText("document.title")).toBeInTheDocument();
    expect(screen.getByRole("button", { name: /Copy errors/ })).toBeInTheDocument();
  });
});
