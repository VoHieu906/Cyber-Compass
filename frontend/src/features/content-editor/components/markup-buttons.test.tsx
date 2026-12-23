import { screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { describe, expect, it } from "vitest";
import { renderWithProviders } from "@/test/render";
import { TextArea } from "./fields";

function Field({ initial }: { initial: string }) {
  const [value, setValue] = useState(initial);
  return <TextArea label="Text" value={value} rows={3} markup onChange={setValue} />;
}

const select = (from: number, to: number) => {
  const field = screen.getByRole<HTMLTextAreaElement>("textbox", { name: "Text" });
  field.setSelectionRange(from, to);
  return field;
};

describe("bold, italic and underline buttons (D114)", () => {
  it.each([
    ["Bold", "a **term** b"],
    ["Italic", "a *term* b"],
    ["Underline", "a ++term++ b"],
  ])("%s wraps the selection and keeps it selected", async (name, expected) => {
    renderWithProviders(<Field initial="a term b" />);
    const field = select(2, 6);

    await userEvent.click(screen.getByRole("button", { name }));

    expect(field).toHaveValue(expected);
    expect(field).toHaveFocus();
    expect(field.value.slice(field.selectionStart, field.selectionEnd)).toBe("term");
  });

  it("leaves the spaces around a selected word outside the markers", async () => {
    renderWithProviders(<Field initial="a term b" />);
    const field = select(1, 7);

    await userEvent.click(screen.getByRole("button", { name: "Bold" }));

    expect(field).toHaveValue("a **term** b");
  });

  it("without a selection puts the cursor between the markers", async () => {
    renderWithProviders(<Field initial="ab" />);
    const field = select(1, 1);

    await userEvent.click(screen.getByRole("button", { name: "Bold" }));

    expect(field).toHaveValue("a****b");
    expect(field.selectionStart).toBe(3);
  });

  it.each([
    ["Bold", "a **term** b", 4, "a term b"],
    ["Italic", "a *term* b", 3, "a term b"],
    ["Underline", "a ++term++ b", 4, "a term b"],
    ["Italic", "a **term** b", 4, "a ***term*** b"],
    ["Italic", "a ***term*** b", 5, "a **term** b"],
    ["Bold", "a ***term*** b", 5, "a *term* b"],
  ])("%s on %s toggles only its own style", async (name, initial, from, expected) => {
    renderWithProviders(<Field initial={initial} />);
    const field = select(from, from + 4);

    await userEvent.click(screen.getByRole("button", { name }));

    expect(field).toHaveValue(expected);
    expect(field.value.slice(field.selectionStart, field.selectionEnd)).toBe("term");
  });

  it("marks every line on its own, after the list markers", async () => {
    const list = "- one\n- two\n\n1. three\nfour";
    renderWithProviders(<Field initial={list} />);
    const field = select(0, list.length);

    await userEvent.click(screen.getByRole("button", { name: "Bold" }));

    expect(field).toHaveValue("- **one**\n- **two**\n\n1. **three**\n**four**");
  });
});
