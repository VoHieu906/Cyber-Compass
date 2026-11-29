import { renderHook } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import type { ReactNode } from "react";
import { describe, expect, it } from "vitest";
import en from "@/i18n/messages/en.json";
import vi from "@/i18n/messages/vi.json";
import { ApiError } from "./client";
import { useIssueText } from "./use-issue-text";

function wrapper(locale: "en" | "vi") {
  const messages = locale === "en" ? en : vi;
  return function Wrapper({ children }: { children: ReactNode }) {
    return (
      <NextIntlClientProvider locale={locale} messages={messages}>
        {children}
      </NextIntlClientProvider>
    );
  };
}

const error = new ApiError(422, {
  code: "validation_failed",
  title: "The request is not valid.",
  issues: [
    { path: "password", code: "min_length", params: { min: 8 }, message: "Use at least 8 characters." },
    { path: "kind", code: "enum", params: { values: ["a", "b"] }, message: "Choose one of: a, b." },
    { path: "email", code: "taken_by_a_future_phase", message: "This email is already registered." },
  ],
});

describe("useIssueText", () => {
  it("words known codes in English with their parameters", () => {
    const { result } = renderHook(() => useIssueText(), { wrapper: wrapper("en") });
    expect(result.current.fieldErrors(error)).toEqual({
      password: ["Use at least 8 characters."],
      kind: ["Choose one of: a, b."],
      email: ["This email is already registered."],
    });
  });

  it("words known codes in Vietnamese and falls back to the server's message for unknown codes", () => {
    const { result } = renderHook(() => useIssueText(), { wrapper: wrapper("vi") });
    const text = result.current.fieldErrors(error);
    expect(text.password).toEqual(["Hãy nhập ít nhất 8 ký tự."]);
    expect(text.email).toEqual(["This email is already registered."]);
  });

  it("words every issue code the backend emits in both languages", () => {
    const codes = Object.keys(en.errors.issues);
    expect(Object.keys(vi.errors.issues).sort()).toEqual([...codes].sort());
    for (const code of [
      "required",
      "type",
      "min_length",
      "max_length",
      "min_items",
      "max_items",
      "minimum",
      "maximum",
      "enum",
      "pattern",
      "format",
      "unknown_field",
      "unique_items",
      "invalid",
    ]) {
      expect(codes).toContain(code);
    }
  });
});
