import { screen, waitFor, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { useState } from "react";
import { beforeAll, describe, expect, it } from "vitest";
import { ICONS } from "@/lib/icons/registry.generated";
import { renderWithProviders } from "@/test/render";
import { IconGallery } from "./icon-gallery";
import { IconPicker } from "./icon-picker";
import { StepsEditor } from "./steps-editor";
import { ComparisonEditor } from "./visual-editors";

type Step = string | { text: string; icon?: string };

function Steps({ start }: { start: Step[] }) {
  const [items, setItems] = useState(start);
  return (
    <>
      <StepsEditor items={items} onChange={setItems} errors={{}} errorPrefix="s.payload.items" maxItems={20} />
      <output data-testid="items">{JSON.stringify(items)}</output>
    </>
  );
}
const saved = () => JSON.parse(screen.getByTestId("items").textContent ?? "null");

describe("IconGallery", () => {
  it("lists every icon of the registry by group, with its id and label", () => {
    renderWithProviders(<IconGallery showSource />);
    expect(screen.getAllByRole("listitem").length).toBe(ICONS.length);
    expect(screen.getByText("kernel")).toBeInTheDocument();
    expect(screen.getByText("circuit-board")).toBeInTheDocument();
    expect(screen.getAllByRole("heading", { level: 3 }).length).toBeGreaterThanOrEqual(10);
  });

  it("searches ids, labels, keywords and Lucide names, ignoring case and accents", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<IconGallery />);
    const box = screen.getByRole("searchbox", { name: "Search icons" });
    await user.type(box, "hard-drive"); // a keyword of `disk`
    expect(screen.getByText("disk")).toBeInTheDocument();
    expect(screen.getAllByRole("listitem")).toHaveLength(1);
    await user.clear(box);
    await user.type(box, "ĐĨA"); // Vietnamese for disk, in capitals and with accents
    expect(screen.getByText("disk")).toBeInTheDocument();
    await user.clear(box);
    await user.type(box, "zzzz");
    expect(screen.getByRole("status")).toHaveTextContent("No icon matches “zzzz”.");
  });
});

beforeAll(() => {
  // jsdom has no <dialog> behaviour; open and close it the way the browser would.
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.setAttribute("open", "");
  };
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.removeAttribute("open");
    this.dispatchEvent(new Event("close"));
  };
});

describe("IconPicker", () => {
  function Picker() {
    const [icon, setIcon] = useState<string | undefined>();
    return (
      <>
        <IconPicker what="Step 1" value={icon} onChange={setIcon} />
        <output data-testid="icon">{icon ?? "none"}</output>
      </>
    );
  }

  it("opens the gallery, picks an icon and closes, and can remove it", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Picker />);
    await user.click(screen.getByRole("button", { name: "Step 1: icon, now none. Choose an icon" }));
    const dialog = await screen.findByRole("dialog");
    await user.click(within(dialog).getByRole("button", { name: "Kernel (kernel)" }));
    await waitFor(() => expect(screen.getByTestId("icon")).toHaveTextContent("kernel"));
    expect(screen.getByRole("button", { name: /^Step 1: icon, now Kernel/ })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Step 1: remove the icon" }));
    expect(screen.getByTestId("icon")).toHaveTextContent("none");
  });
});

describe("StepsEditor", () => {
  it("keeps an icon while the text is edited, and saves plain strings when there are none", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Steps start={["Plain.", { text: "Open it.", icon: "terminal" }]} />);
    await user.type(screen.getByRole("textbox", { name: "Steps 2" }), " Now.");
    expect(saved()).toEqual(["Plain.", { text: "Open it. Now.", icon: "terminal" }]);
    await user.click(screen.getByRole("button", { name: "Steps 2: remove the icon" }));
    expect(saved()).toEqual(["Plain.", "Open it. Now."]);
  });

  it("keeps the icon when a step moves", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Steps start={["A", { text: "B", icon: "lock" }]} />);
    await user.click(screen.getByRole("button", { name: /Move up.*Steps 2|Steps 2.*up/i }));
    expect(saved()).toEqual([{ text: "B", icon: "lock" }, "A"]);
  });
});

describe("ComparisonEditor columns", () => {
  it("shows an object column's label, keeps its icon when edited, and a string column stays a string", async () => {
    const user = userEvent.setup({ delay: null });
    function Harness() {
      const [payload, setPayload] = useState<Record<string, unknown>>({
        columns: [{ label: "TCP", icon: "link" }, "UDP"],
        rows: [{ label: "Setup", values: ["Handshake", "None"] }],
      });
      return (
        <>
          <ComparisonEditor type="comparison" at="s.0" payload={payload} errors={{}} replacePayload={setPayload} />
          <output data-testid="payload">{JSON.stringify(payload)}</output>
        </>
      );
    }
    renderWithProviders(<Harness />);
    const first = screen.getByRole("textbox", { name: "Column 1" });
    expect(first).toHaveValue("TCP");
    await user.type(first, "!");
    await user.type(screen.getByRole("textbox", { name: "Column 2" }), "?");
    const payload = JSON.parse(screen.getByTestId("payload").textContent ?? "{}");
    expect(payload.columns).toEqual([{ label: "TCP!", icon: "link" }, "UDP?"]);
  });
});
