import { describe, expect, it } from "vitest";
import { iconedIcon, iconedText, withIcon, withText } from "./icon-items";

describe("items that may carry an icon", () => {
  it("reads the text and the icon of either form", () => {
    expect(iconedText("Plain", "text")).toBe("Plain");
    expect(iconedIcon("Plain")).toBeUndefined();
    expect(iconedText({ text: "With", icon: "lock" }, "text")).toBe("With");
    expect(iconedIcon({ text: "With", icon: "lock" })).toBe("lock");
    expect(iconedText({ label: "TCP", icon: "link" }, "label")).toBe("TCP");
  });

  it("keeps the icon when the text changes and the text when the icon changes", () => {
    expect(withText({ text: "A", icon: "lock" }, "text", "B")).toEqual({ text: "B", icon: "lock" });
    expect(withText("A", "text", "B")).toBe("B");
    expect(withIcon("A", "text", "lock")).toEqual({ text: "A", icon: "lock" });
    expect(withIcon({ label: "TCP", icon: "link" }, "label", "cable")).toEqual({ label: "TCP", icon: "cable" });
  });

  it("gives back a plain string when the icon is removed, so content with no icons stays as it was", () => {
    expect(withIcon({ text: "A", icon: "lock" }, "text", undefined)).toBe("A");
    expect(withText({ text: "", icon: "lock" }, "text", "x")).toEqual({ text: "x", icon: "lock" });
  });
});
