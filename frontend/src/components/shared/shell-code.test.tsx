import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";

import { ShellCode } from "./shell-code";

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

  it("colours python by lexical role and keeps the text exactly", () => {
    const code = "if n > 1:  # big\n    s = 'a # b'";
    const { container } = render(<ShellCode code={code} language="python" />);
    expect(container.textContent).toBe(code);
    const tok = (role: string) => [...container.querySelectorAll(`[data-tok="${role}"]`)].map((e) => e.textContent);
    expect(tok("reserved")).toEqual(["if"]);
    expect(tok("number")).toEqual(["1"]);
    expect(tok("comment")).toEqual(["# big"]);
    expect(tok("string")).toEqual(["'a # b'"]);
  });

  it("colours assembly: mnemonics, numbers and both comment styles", () => {
    const code = "mov eax, 0x1 ; a\n  int 0x80 # b";
    const { container } = render(<ShellCode code={code} language="asm" />);
    expect(container.textContent).toBe(code);
    const tok = (role: string) => [...container.querySelectorAll(`[data-tok="${role}"]`)].map((e) => e.textContent);
    expect(tok("reserved")).toEqual(["mov", "int"]);
    expect(tok("number")).toEqual(["0x1", "0x80"]);
    expect(tok("comment")).toEqual(["; a", "# b"]);
  });

  it("outside ShellOptions no token is a tab stop", () => {
    const { container } = render(<ShellCode code={"x = 1  # c"} language="python" />);
    for (const el of container.querySelectorAll("[data-tok]")) expect(el.hasAttribute("tabindex")).toBe(false);
  });

  it("renders text, markdown and unknown languages as plain text, with no spans", () => {
    for (const language of ["text", "markdown", "http", "nonsense"]) {
      const { container } = render(<ShellCode code={"print('a')  # x"} language={language} />);
      expect(container.querySelector("[data-tok]")).toBeNull();
      expect(container.textContent).toBe("print('a')  # x");
    }
  });

  it("renders plain text when no language is given", () => {
    const { container } = render(<ShellCode code="ls -la" />);
    expect(container.querySelector("[data-tok]")).toBeNull();
  });
});
