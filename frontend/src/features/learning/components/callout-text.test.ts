import { describe, expect, it } from "vitest";
import { stripOwnLabel } from "./callout-text";

describe("stripOwnLabel", () => {
  it.each([
    ["recap", "In other words: it is a stack.", "It is a stack."],
    ["recap", "  in other words, it is a stack.", "It is a stack."],
    ["recap", "In other words — it is a stack.", "It is a stack."],
    ["recap", "In other words : it is a stack.", "It is a stack."],
    ["recap", "In other words", ""],
    ["recap", "Nói cách khác: đây là một ngăn xếp.", "Đây là một ngăn xếp."],
    ["recap", "NÓI CÁCH KHÁC, đây là", "Đây là"],
    ["fun-fact", "Fun fact: the first email was in 1971.", "The first email was in 1971."],
    ["fun-fact", "Chuyện thú vị: thư đầu tiên", "Thư đầu tiên"],
  ])("%s: %s", (tone, text, want) => {
    expect(stripOwnLabel(tone, text)).toBe(want);
  });

  it.each([
    ["recap", "Think of it, in other words, as a stack."],
    ["recap", "In other words more cores help."],
    ["recap", "In other words it is a stack."],
    ["recap", "Nói cách khác là một ngăn xếp."],
    ["fun-fact", "Fun fact about stacks."],
    ["recap", "In other wordsmith: nope"],
    ["fun-fact", "Fun facts: plural"],
    ["tip", "In other words: a tip keeps it"],
    ["recap", "Fun fact: wrong tone's label"],
  ])("leaves %s text untouched: %s", (tone, text) => {
    expect(stripOwnLabel(tone, text)).toBe(text);
  });
});
