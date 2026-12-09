import { fireEvent, render } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import { describe, expect, it } from "vitest";

import en from "@/i18n/messages/en.json";
import { ShellCode, ShellFrame } from "./shell-code";

const messages = en;

describe("ShellCode", () => {
  it("marks each role with a span and keeps the text exactly", () => {
    const code = 'sudo iptables -A INPUT -p tcp --dport 22 -j ACCEPT # open ssh\n$HOME "x"';
    const { container } = render(<ShellCode code={code} language="bash" />);
    expect(container.textContent).toBe(code);
    const roles = [...container.querySelectorAll("[data-tok]")].map((e) => e.getAttribute("data-tok"));
    expect(roles).toContain("command");
    expect(roles).toContain("option");
    expect(roles).toContain("comment");
    expect(container.querySelector('[data-tok="command"]')?.textContent).toBe("sudo");
  });

  it("renders any other language as plain text, with no spans", () => {
    const { container } = render(<ShellCode code={"print('a')  # x"} language="python" />);
    expect(container.querySelector("[data-tok]")).toBeNull();
    expect(container.textContent).toBe("print('a')  # x");
  });

  it("renders plain text when no language is given", () => {
    const { container } = render(<ShellCode code="ls -la" />);
    expect(container.querySelector("[data-tok]")).toBeNull();
  });
});

describe("ShellFrame", () => {
  const wrap = (code: string, language: string) =>
    render(
      <NextIntlClientProvider locale="en" messages={messages}>
        <ShellFrame code={code} language={language}>
          <pre>
            <ShellCode code={code} language={language} />
          </pre>
        </ShellFrame>
      </NextIntlClientProvider>,
    );

  it("lists only the roles present, in a fixed order, hidden from assistive technology", () => {
    const { container } = wrap("ls -la /tmp # x", "bash");
    const legend = container.querySelector("[aria-hidden]")!;
    expect([...legend.querySelectorAll("[data-legend]")].map((e) => e.getAttribute("data-legend"))).toEqual([
      "command",
      "option",
      "path",
      "comment",
    ]);
    expect(container.querySelector("[data-legend='variable']")).toBeNull();
  });

  it("highlights the legend entry while a token is pointed at, and clears it on leave", () => {
    const { container } = wrap("ls -la /tmp", "bash");
    const frame = container.firstElementChild as HTMLElement;
    const option = container.querySelector("pre [data-tok='option']")!;
    fireEvent.pointerOver(option, { pointerType: "mouse" });
    expect(frame.getAttribute("data-active")).toBe("option");
    fireEvent.pointerLeave(option.closest("pre")!.parentElement!, { pointerType: "mouse" });
    expect(frame.hasAttribute("data-active")).toBe(false);
  });

  it("has no legend for one role or another language", () => {
    expect(wrap("ls", "bash").container.querySelector("[data-legend]")).toBeNull();
    expect(wrap("print(1)", "python").container.querySelector("[data-legend]")).toBeNull();
  });
});
