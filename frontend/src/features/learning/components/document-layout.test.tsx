import { render, screen } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactNode } from "react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { CompassPageProvider } from "@/features/compass/page-items";
import messages from "@/i18n/messages/en.json";
import type { LessonSection } from "../types";
import { DocumentLayout } from "./document-layout";

const active = vi.hoisted(() => ({ id: null as string | null }));
vi.mock("@/features/shortcuts/prefs", () => ({ useNavPrefs: () => ({ syncOutlineFolding: true }) }));
vi.mock("@/lib/use-active-section", () => ({ useActiveSection: () => active.id }));

const sections: LessonSection[] = Array.from({ length: 40 }, (_, i) => ({
  id: `s-${i}`,
  type: "prose",
  heading: `Part ${i}`,
  payload: { text: `Paragraph ${i}.` },
}));

/** jsdom has no layout: each item is 28 px high, the list shows 10 of them. */
function layout() {
  vi.spyOn(HTMLElement.prototype, "offsetTop", "get").mockImplementation(function (this: HTMLElement) {
    const li = this.closest("li");
    return li ? [...li.parentElement!.children].indexOf(li) * 28 : 0;
  });
  vi.spyOn(HTMLElement.prototype, "offsetHeight", "get").mockReturnValue(28);
  vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(280);
}
afterEach(() => vi.restoreAllMocks());

const wrapper = ({ children }: { children: ReactNode }) => (
  <NextIntlClientProvider locale="en" messages={messages}>
    <CompassPageProvider>{children}</CompassPageProvider>
  </NextIntlClientProvider>
);
const page = (enhanced = false) => <DocumentLayout sections={sections} header={<h1>Title</h1>} enhanced={enhanced} />;
const show = (enhanced = false) => render(page(enhanced), { wrapper });

describe("On this page", () => {
  it("is a bordered panel that fits the screen and scrolls its own list, for lessons and posts alike", () => {
    for (const enhanced of [false, true]) {
      const { unmount } = show(enhanced);
      const nav = screen.getByTestId("on-this-page");
      expect(nav.className).toMatch(/\bborder\b/);
      expect(nav.className).toContain("bg-paper-2");
      expect(nav.className).toContain("sticky");
      expect(nav.className).toContain("max-h-[calc(100dvh-var(--header-height)-3rem)]");
      expect(nav.querySelector("ol")!.className).toContain("overflow-y-auto");
      unmount();
    }
  });

  it("marks the section being read and keeps it scrolled into view inside the list", () => {
    layout();
    active.id = "s-0";
    const { rerender } = show();
    const list = screen.getByTestId("on-this-page").querySelector("ol")!;
    expect(list.scrollTop).toBe(0);
    active.id = "s-30";
    rerender(page());
    expect(screen.getByRole("link", { name: "Part 30" })).toHaveAttribute("aria-current", "location");
    // Item 30 runs from 840 to 868 px; the list centres it.
    expect(list.scrollTop).toBe(854 - 140);
    // An item already in view does not move the list.
    active.id = "s-27";
    rerender(page());
    expect(list.scrollTop).toBe(714);
  });
});
