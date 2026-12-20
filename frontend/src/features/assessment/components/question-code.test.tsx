import { render } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import { describe, expect, it } from "vitest";

import en from "@/i18n/messages/en.json";
import { QuestionCode } from "./parts";

const show = (language?: string) =>
  render(
    <NextIntlClientProvider locale="en" messages={en}>
      <QuestionCode code="find / -perm -4000 -type f 2>/dev/null" language={language} />
    </NextIntlClientProvider>,
  );

describe("QuestionCode", () => {
  it("colours a shell snippet and keeps its text", () => {
    const { container } = show("bash");
    expect(container.querySelector("pre")?.textContent).toBe("find / -perm -4000 -type f 2>/dev/null");
    expect(container.querySelector('[data-tok="command"]')?.textContent).toBe("find");
    expect(container.querySelector('[data-tok="option"]')?.textContent).toBe("-perm");
  });

  it("shows a snippet with no language, or a plain one (text), without colour", () => {
    for (const language of [undefined, "text"]) {
      const { container } = show(language);
      expect(container.querySelector("[data-tok]")).toBeNull();
      expect(container.querySelector("pre")?.textContent).toBe("find / -perm -4000 -type f 2>/dev/null");
    }
  });
});

describe("QuestionCode explanations", () => {
  const render2 = (explain?: boolean) =>
    render(
      <NextIntlClientProvider locale="en" messages={en}>
        <QuestionCode code="find / -perm -4000" language="bash" explain={explain} />
      </NextIntlClientProvider>,
    );

  it("explains nothing during an attempt: options are coloured but not tab stops", () => {
    const { container } = render2();
    expect(container.querySelector('[data-tok="option"]')).not.toBeNull();
    expect(container.querySelector("[data-tok][tabindex]")).toBeNull();
  });

  it("makes each option a tab stop on the result page", () => {
    const { container } = render2(true);
    expect(container.querySelector('[data-tok="option"]')?.getAttribute("tabindex")).toBe("0");
  });
});
