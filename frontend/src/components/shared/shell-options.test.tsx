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

  it("has a collapsed list of the options for keyboard and screen-reader users", async () => {
    const { container } = show("ls -la | grep -c x");
    const details = container.querySelector("details")!;
    expect(details.open).toBe(false);
    expect(details.querySelector("summary")!.textContent).toBe("Options in this command");
    details.open = true;
    fireEvent(details, new Event("toggle"));
    const items = await screen.findAllByRole("listitem");
    expect(items.map((i) => i.textContent).join(" ")).toContain("Use a long listing format.");
    expect(items.map((i) => i.textContent).join(" ")).toContain("count of matching lines");
    // No token is a tab stop.
    expect(container.querySelector("[data-tok][tabindex]")).toBeNull();
  });

  it("adds nothing for another language, for a tool with no dictionary, or for a command with no options", () => {
    for (const [code, lang] of [
      ["ls -la", "python"],
      ["unknowntool -x", "bash"],
      ["ls /tmp", "bash"],
    ] as const) {
      const { container, unmount } = show(code, lang);
      expect(container.querySelector("details")).toBeNull();
      unmount();
    }
  });

  it("uses the Vietnamese labels for the interface and the English sentence when there is no vi", async () => {
    const { container } = show("ls -a", "bash", "vi");
    expect(container.querySelector("summary")!.textContent).toBe("Các tùy chọn trong lệnh này");
    fireEvent.pointerOver(option(container, "-a"), { pointerType: "mouse" });
    const pop = await screen.findByTestId("option-popover");
    expect(pop.textContent).toContain("Do not ignore entries starting with .");
    expect(pop.querySelector("a")!.textContent).toBe("từ man ls");
  });
});
