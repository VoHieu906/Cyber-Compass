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

  it("shows a snippet with no language, or another one, as plain text", () => {
    for (const language of [undefined, "python"]) {
      const { container } = show(language);
      expect(container.querySelector("[data-tok]")).toBeNull();
      expect(container.querySelector("pre")?.textContent).toBe("find / -perm -4000 -type f 2>/dev/null");
    }
  });
});
