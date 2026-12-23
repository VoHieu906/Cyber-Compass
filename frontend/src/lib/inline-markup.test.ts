import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { parseInline, type InlineNode } from "./inline-markup";

const cases: { name: string; text: string; rendered: string }[] = JSON.parse(
  readFileSync(resolve(__dirname, "../../../backend/contracts/documents/fixtures/inline-markup.cases.json"), "utf8"),
);

const rendered = (nodes: InlineNode[]): string =>
  nodes
    .map((node) => {
      if ("text" in node) return node.kind === "code" ? `<code>${node.text}</code>` : node.text;
      if (node.kind === "link")
        return node.url.startsWith("https://") ? `<a href="${node.url}">${node.label}</a>` : node.label;
      const tag = { bold: "b", italic: "i", underline: "u" }[node.kind];
      return `<${tag}>${rendered(node.children)}</${tag}>`;
    })
    .join("");

describe("parseInline (D114)", () => {
  it.each(cases)("$name", ({ text, rendered: expected }) => {
    expect(rendered(parseInline(text))).toBe(expected);
  });

  it("is quick on many unmatched markers", () => {
    parseInline("**a *b ".repeat(5000) + "c+ d* ++e ".repeat(5000));
  });
});
