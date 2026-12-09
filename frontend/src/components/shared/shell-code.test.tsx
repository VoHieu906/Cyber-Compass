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
