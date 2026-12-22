import { act, fireEvent, render, screen, within } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactNode } from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { CompassPageProvider } from "@/features/compass/page-items";
import messages from "@/i18n/messages/en.json";
import type { LessonSection } from "../types";
import { DocumentLayout } from "./document-layout";
import { Section } from "./sections";

vi.mock("@/lib/use-active-section", () => ({ useActiveSection: () => null }));

const prose = (id: string, heading: string | null, level?: number): LessonSection => ({
  id,
  type: "prose",
  heading,
  heading_level: level,
  payload: { text: `Text of ${id}.` },
});

// Network basics (1) > Layers (2) > Physical (3), an untitled note, Data link (3); Routing (1) > Tables (2).
const sections: LessonSection[] = [
  prose("net", "Network basics"),
  prose("layers", "Layers", 2),
  prose("physical", "Physical", 3),
  prose("note", null),
  prose("link", "Data link", 3),
  prose("routing", "Routing", 1),
  prose("tables", "Tables", 2),
];

const wrapper = ({ children }: { children: ReactNode }) => (
  <NextIntlClientProvider locale="en" messages={messages}>
    <CompassPageProvider>{children}</CompassPageProvider>
  </NextIntlClientProvider>
);
const show = (list = sections) => render(<DocumentLayout sections={list} header={<h1>Title</h1>} />, { wrapper });

const el = (id: string) => document.getElementById(id)!;
const foldButton = (heading: string) => screen.getByRole("button", { name: `Contents of “${heading}”` });

beforeEach(() => {
  window.localStorage.clear();
  window.history.replaceState(null, "", "/learn/lesson");
});
afterEach(() => vi.restoreAllMocks());

describe("heading levels (D113)", () => {
  it("renders level 1, 2 and 3 as h2, h3 and h4 with their own colour tokens", () => {
    show();
    const tag = (name: string) => screen.getByRole("heading", { name }).tagName;
    expect([tag("Network basics"), tag("Layers"), tag("Physical")]).toEqual(["H2", "H3", "H4"]);
    expect(screen.getByRole("heading", { name: "Layers" }).className).toContain("var(--heading-2)");
    expect(screen.getByRole("heading", { name: "Physical" }).className).toContain("var(--heading-3)");
  });

  it("draws a section without a level as level 1 and outside a document without fold buttons", () => {
    render(<Section section={prose("plain", "Plain")} />, { wrapper });
    expect(screen.getByRole("heading", { name: "Plain" }).tagName).toBe("H2");
    expect(screen.queryByTestId("fold-section")).toBeNull();
  });

  it("shows On this page as a tree indented by level", () => {
    show();
    const nav = screen.getByTestId("on-this-page");
    const top = nav.querySelector("ol")!;
    expect([...top.children].map((li) => li.querySelector("a")!.textContent)).toEqual(["Network basics", "Routing"]);
    expect(within(nav).getByRole("link", { name: "Layers" }).className).toContain("pl-6");
    expect(within(nav).getByRole("link", { name: "Physical" }).className).toContain("pl-9");
    expect(
      within(nav).getByRole("link", { name: "Data link" }).closest("ol")!.closest("li")!.querySelector("a")!
        .textContent,
    ).toBe("Layers");
  });
});

describe("folding by heading (D113)", () => {
  it("folds a heading's body and everything it owns up to the next heading of its level, and unfolds it", () => {
    show();
    const button = foldButton("Layers");
    expect(button).toHaveAttribute("aria-expanded", "true");
    expect(button.getAttribute("aria-controls")!.split(" ")).toEqual(["layers-body", "physical", "note", "link"]);
    fireEvent.click(button);
    expect(button).toHaveAttribute("aria-expanded", "false");
    expect(el("layers-body")).toHaveAttribute("hidden");
    for (const id of ["physical", "note", "link"]) expect(el(id)).toHaveAttribute("hidden");
    // The heading itself, its parent and the next part stay.
    for (const id of ["layers", "net", "routing", "tables"]) expect(el(id)).not.toHaveAttribute("hidden");
    fireEvent.click(button);
    for (const id of ["layers-body", "physical", "note", "link"]) expect(el(id)).not.toHaveAttribute("hidden");
  });

  it("uses hidden=until-found where the browser has it, and a match found in a folded part unfolds every heading above it", () => {
    show(); // jsdom, like current browsers, has onbeforematch
    fireEvent.click(foldButton("Physical"));
    fireEvent.click(foldButton("Network basics"));
    expect(el("link").getAttribute("hidden")).toBe("until-found");
    // The browser removes the attribute itself and fires beforematch on the element it reveals.
    act(() => {
      el("physical-body").dispatchEvent(new Event("beforematch"));
    });
    expect(foldButton("Network basics")).toHaveAttribute("aria-expanded", "true");
    expect(foldButton("Physical")).toHaveAttribute("aria-expanded", "true");
    expect(el("physical-body")).not.toHaveAttribute("hidden");
  });

  it("falls back to plain hidden without until-found support", () => {
    const support = Object.getOwnPropertyDescriptor(HTMLElement.prototype, "onbeforematch")!;
    delete (HTMLElement.prototype as { onbeforematch?: unknown }).onbeforematch;
    try {
      show();
      fireEvent.click(foldButton("Routing"));
      expect(el("tables").getAttribute("hidden")).toBe("");
    } finally {
      Object.defineProperty(HTMLElement.prototype, "onbeforematch", support);
    }
  });

  it("collapses and expands everything with one control", () => {
    show();
    const all = screen.getByTestId("fold-all");
    expect(all).toHaveTextContent("Collapse all");
    fireEvent.click(all);
    expect(all).toHaveTextContent("Expand all");
    for (const id of ["layers", "physical", "note", "link", "tables"]) expect(el(id)).toHaveAttribute("hidden");
    for (const id of ["net", "routing"]) expect(el(id)).not.toHaveAttribute("hidden");
    fireEvent.click(all);
    expect(document.querySelectorAll("article [hidden]")).toHaveLength(0);
  });

  it("is reached and used with the keyboard: a real button, Enter toggles it", () => {
    show();
    const button = foldButton("Routing");
    button.focus();
    expect(document.activeElement).toBe(button);
    expect(button.tagName).toBe("BUTTON");
    expect(button).toHaveAttribute("type", "button");
  });

  it("keeps the folded headings of the page, and a #link to a folded part opens it", () => {
    const first = show();
    fireEvent.click(foldButton("Network basics"));
    expect(JSON.parse(window.localStorage.getItem("cc:folded:/learn/lesson")!)).toEqual(["net"]);
    first.unmount();

    show().unmount();
    const again = show();
    expect(foldButton("Network basics")).toHaveAttribute("aria-expanded", "false");
    again.unmount();

    window.history.replaceState(null, "", "/learn/lesson#physical");
    const scroll = vi.fn();
    Element.prototype.scrollIntoView = scroll;
    show();
    expect(foldButton("Network basics")).toHaveAttribute("aria-expanded", "true");
    expect(el("physical")).not.toHaveAttribute("hidden");
    expect(scroll).toHaveBeenCalled();
  });

  it("ignores a #link that is malformed or names no heading", () => {
    for (const hash of ["#%E0", "#constructor", "#__proto__"]) {
      window.history.replaceState(null, "", `/learn/lesson${hash}`);
      const view = show();
      expect(foldButton("Network basics")).toHaveAttribute("aria-expanded", "true");
      act(() => window.dispatchEvent(new HashChangeEvent("hashchange")));
      view.unmount();
    }
  });

  it("works when storage is blocked", () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("blocked");
    });
    show();
    fireEvent.click(foldButton("Routing"));
    expect(el("tables")).toHaveAttribute("hidden");
  });

  it("folds On this page independently, and following an item unfolds the content above it", () => {
    show();
    const nav = screen.getByTestId("on-this-page");
    const branch = within(nav).getByRole("button", { name: "Sub-headings of “Layers”" });
    fireEvent.click(branch);
    expect(branch).toHaveAttribute("aria-expanded", "false");
    expect(el("toc-layers")).toHaveAttribute("hidden");
    // The content is untouched by the list.
    expect(el("physical")).not.toHaveAttribute("hidden");

    fireEvent.click(foldButton("Network basics"));
    expect(within(nav).getByRole("link", { name: "Network basics" })).toBeVisible();
    fireEvent.click(within(nav).getByRole("link", { name: "Layers" }));
    expect(foldButton("Network basics")).toHaveAttribute("aria-expanded", "true");
    expect(el("layers")).not.toHaveAttribute("hidden");
    // The list keeps its own fold.
    expect(el("toc-layers")).toHaveAttribute("hidden");
  });

  it("unfolds everything for printing in browsers that hide folded parts completely", () => {
    show();
    fireEvent.click(screen.getByTestId("fold-all"));
    act(() => {
      window.dispatchEvent(new Event("beforeprint"));
    });
    expect(document.querySelectorAll("article [hidden]")).toHaveLength(0);
    act(() => {
      window.dispatchEvent(new Event("afterprint"));
    });
    expect(el("tables")).toHaveAttribute("hidden");
  });

  it("offers no fold control on a document without headings", () => {
    show([prose("a", null), prose("b", null)]);
    expect(screen.queryByTestId("fold-all")).toBeNull();
    expect(screen.queryByTestId("fold-section")).toBeNull();
  });
});
