import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import type { LevelIssue } from "@/features/learning/outline";
import type { EditorSection } from "../types";
import { SectionCard } from "./section-card";

const card = (section: EditorSection, onChange = vi.fn(), levelIssue?: LevelIssue) =>
  renderWithProviders(
    <ol>
      <SectionCard
        section={section}
        index={1}
        count={2}
        blockType={undefined}
        errors={{}}
        onChange={onChange}
        onMove={() => {}}
        onRemove={() => {}}
        onJsonValidity={() => {}}
        levelIssue={levelIssue}
      />
    </ol>,
  );

const prose = (heading: string | null, heading_level?: number): EditorSection => ({
  type: "prose",
  heading,
  heading_level,
  payload: { text: "Some text." },
});

describe("heading level in the editor (D113)", () => {
  it("picks a level for a heading, level 1 by default", async () => {
    const onChange = vi.fn();
    card(prose("Layers"), onChange);
    const group = screen.getByRole("radiogroup", { name: "Heading level" });
    expect(screen.getByRole("radio", { name: "Level 1" })).toHaveAttribute("aria-checked", "true");
    await userEvent.click(screen.getByRole("radio", { name: "Level 2" }));
    expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({ heading: "Layers", heading_level: 2 }));
    expect(group).toBeInTheDocument();
  });

  it("has no level to pick without a heading, and none for a callout", () => {
    const { unmount } = card(prose(null));
    for (const r of screen.getAllByRole("radio")) expect(r).toBeDisabled();
    unmount();
    card({ type: "callout", heading: "Note", payload: { text: "x", tone: "tip" } });
    expect(screen.queryByRole("radiogroup", { name: "Heading level" })).toBeNull();
  });

  it("drops the level when the heading is cleared, so the disabled picker cannot keep it", async () => {
    const onChange = vi.fn();
    card(prose("L", 2), onChange);
    await userEvent.clear(screen.getByRole("textbox", { name: /heading/i }));
    const last = onChange.mock.calls.at(-1)![0] as EditorSection;
    expect(last.heading).toBeNull();
    expect(last.heading_level).toBeUndefined();
  });

  it("warns, worded, when the level breaks the outline rule", () => {
    card(prose("Physical", 3), vi.fn(), { path: "1.heading_level", code: "heading_level_skip", params: { max: 2 } });
    expect(screen.getByRole("alert")).toHaveTextContent(
      "A heading goes at most one level deeper than the heading before it: use level 2 or less.",
    );
  });
});
