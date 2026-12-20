import { act, fireEvent, render, screen } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import { describe, expect, it } from "vitest";

import en from "@/i18n/messages/en.json";
import vi from "@/i18n/messages/vi.json";
import { ShellCode } from "./shell-code";
import { ShellOptions } from "./shell-options";

const show = (code: string, language = "bash", locale: "en" | "vi" = "en") =>
  render(
    <NextIntlClientProvider locale={locale} messages={locale === "en" ? en : vi}>
      <ShellOptions code={code} language={language}>
        <pre>
          <ShellCode code={code} language={language} />
        </pre>
      </ShellOptions>
    </NextIntlClientProvider>,
  );

const option = (container: HTMLElement, text: string) =>
  [...container.querySelectorAll('[data-tok="option"]')].find((e) => e.textContent === text) as HTMLElement;

describe("ShellOptions", () => {
  it("shows a popover with each letter's sentence and the source link when an option is hovered", async () => {
    const { container } = show("ls -la /tmp");
    fireEvent.pointerOver(option(container, "-la"), { pointerType: "mouse" });
    const pop = await screen.findByTestId("option-popover");
    expect(pop.textContent).toContain("Use a long listing format.");
    expect(pop.textContent).toContain("Do not ignore entries starting with .");
    const link = pop.querySelector("a")!;
    expect(link.textContent).toBe("from man ls");
    expect(link.getAttribute("href")).toMatch(/^https:\/\//);
    expect(link.getAttribute("tabindex")).toBe("-1");
    expect(pop.getAttribute("aria-hidden")).toBe("true");
  });

  it("marks an unknown letter as not in our list and still explains the others", async () => {
    const { container } = show("grep -rXn x");
    fireEvent.pointerOver(option(container, "-rXn"), { pointerType: "mouse" });
    const pop = await screen.findByTestId("option-popover");
    expect(pop.textContent).toContain("Read all files under each directory");
    expect(pop.textContent).toContain("not in our list");
  });

  it("closes on Escape and when the pointer leaves", async () => {
    const { container } = show("ls -a");
    const target = option(container, "-a");
    fireEvent.pointerOver(target, { pointerType: "mouse" });
    await screen.findByTestId("option-popover");
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByTestId("option-popover")).toBeNull();
    fireEvent.pointerOver(target, { pointerType: "mouse" });
    await screen.findByTestId("option-popover");
    fireEvent.pointerLeave(container.firstElementChild!, { pointerType: "mouse" });
    expect(screen.queryByTestId("option-popover")).toBeNull();
  });

  it("a tap toggles it, and a tap elsewhere closes it", async () => {
    const { container } = show("ls -a");
    const target = option(container, "-a");
    fireEvent.pointerUp(target, { pointerType: "touch" });
    await screen.findByTestId("option-popover");
    fireEvent.pointerDown(document.body, { pointerType: "touch" });
    expect(screen.queryByTestId("option-popover")).toBeNull();
  });

  it("only one popover at a time", async () => {
    const { container } = show("ls -a | grep -n x");
    fireEvent.pointerOver(option(container, "-a"), { pointerType: "mouse" });
    await screen.findByTestId("option-popover");
    fireEvent.pointerOver(option(container, "-n"), { pointerType: "mouse" });
    await act(async () => {});
    expect(screen.getAllByTestId("option-popover")).toHaveLength(1);
    expect(screen.getByTestId("option-popover").textContent).toContain("line number");
  });

  it("shows the meaning itself, with no header line, and keeps the source link", async () => {
    const { container } = show("head -n 5 notes.txt");
    fireEvent.pointerOver(option(container, "-n"), { pointerType: "mouse" });
    const pop = await screen.findByTestId("option-popover");
    expect(pop.firstElementChild!.firstElementChild!.tagName).toBe("P");
    expect(pop.querySelector("code")).toBeNull();
    expect(pop.textContent).not.toMatch(/-n\s*option/);
    expect(pop.textContent).toContain("from man head");
  });

  it("has no option list under the block", () => {
    const { container } = show("ls -la | grep -c x");
    expect(container.querySelector("details")).toBeNull();
    expect(container.textContent).not.toContain("Options in this command");
  });

  it("makes every option a tab stop that opens on focus, closes on blur and Escape, and is described for screen readers", async () => {
    const { container } = show("ls -la | grep -c x");
    const la = option(container, "-la");
    const c = option(container, "-c");
    expect(la.tabIndex).toBe(0);
    expect(c.tabIndex).toBe(0);
    // Other tokens stay out of the tab order.
    expect(container.querySelectorAll("[data-tok][tabindex]")).toHaveLength(2);
    act(() => la.focus());
    const pop = await screen.findByTestId("option-popover");
    expect(pop.textContent).toContain("Use a long listing format.");
    const described = document.getElementById(la.getAttribute("aria-describedby")!)!;
    expect(described.textContent).toContain("Use a long listing format.");
    expect(described.textContent).toContain("from man ls");
    act(() => c.focus());
    expect(screen.getByTestId("option-popover").textContent).toContain("count of matching lines");
    fireEvent.keyDown(document, { key: "Escape" });
    expect(screen.queryByTestId("option-popover")).toBeNull();
    act(() => la.focus());
    await screen.findByTestId("option-popover");
    act(() => la.blur());
    expect(screen.queryByTestId("option-popover")).toBeNull();
  });

  it("a press on the popover's source link keeps it open for the click, and Enter toggles a focused option", async () => {
    const { container } = show("ls -a");
    const target = option(container, "-a");
    act(() => target.focus());
    const link = (await screen.findByTestId("option-popover")).querySelector("a")!;
    fireEvent.pointerDown(link, { pointerType: "touch" });
    act(() => link.focus());
    expect(screen.getByTestId("option-popover")).toBeTruthy();
    fireEvent.pointerUp(link, { pointerType: "touch" });
    expect(screen.getByTestId("option-popover")).toBeTruthy();
    act(() => target.focus());
    fireEvent.keyDown(target, { key: "Enter" });
    expect(screen.queryByTestId("option-popover")).toBeNull();
    fireEvent.keyDown(target, { key: " " });
    expect(screen.getByTestId("option-popover")).toBeTruthy();
  });

  it("a press released outside the block or cancelled by a scroll does not block the keyboard path", async () => {
    const { container } = show("ls -a");
    const target = option(container, "-a");
    fireEvent.pointerDown(target, { pointerType: "touch" });
    fireEvent.pointerCancel(document, { pointerType: "touch" });
    act(() => target.focus());
    await screen.findByTestId("option-popover");
  });

  it("a tap opens it once even though the tap also focuses the option", async () => {
    const { container } = show("ls -a");
    const target = option(container, "-a");
    fireEvent.pointerDown(target, { pointerType: "touch" });
    act(() => target.focus());
    fireEvent.pointerUp(target, { pointerType: "touch" });
    expect((await screen.findByTestId("option-popover")).textContent).toContain("Do not ignore entries");
  });

  it("adds nothing for another language, for a tool with no dictionary, or for a command with no options", () => {
    for (const [code, lang] of [
      ["ls -la", "python"],
      ["unknowntool -x", "bash"],
      ["ls /tmp", "bash"],
    ] as const) {
      const { container, unmount } = show(code, lang);
      expect(container.querySelector("[data-tok][tabindex]")).toBeNull();
      unmount();
    }
  });

  it("uses the Vietnamese labels for the interface and the English sentence when there is no vi", async () => {
    const { container } = show("ls -a", "bash", "vi");
    fireEvent.pointerOver(option(container, "-a"), { pointerType: "mouse" });
    const pop = await screen.findByTestId("option-popover");
    expect(pop.textContent).toContain("Do not ignore entries starting with .");
    expect(pop.querySelector("a")!.textContent).toBe("từ man ls");
  });
});
