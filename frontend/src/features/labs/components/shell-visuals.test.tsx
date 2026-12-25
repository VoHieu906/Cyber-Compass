import { screen, within } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeAll, describe, expect, it, vi } from "vitest";
import { renderWithProviders } from "@/test/render";
import type { LabActionResult, ShellScenario, ShellState } from "../types";
import { Terminal } from "./terminal";

// jsdom has no modal dialogs.
beforeAll(() => {
  HTMLDialogElement.prototype.showModal ??= function (this: HTMLDialogElement) {
    this.open = true;
  };
  HTMLDialogElement.prototype.close ??= function (this: HTMLDialogElement) {
    this.open = false;
  };
});

const scenario: ShellScenario = {
  hostname: "pc",
  user: "ana",
  commands: ["ip", "nano"],
  changes: true,
  sudo: true,
  toolbox: [
    {
      tool: "ip",
      usage: ["ip route add default via <gateway>"],
      goal: "Set where traffic to other networks goes",
      about: "Adds a route.",
      parts: [{ text: "via <gateway>", means: "the router that carries the traffic on" }],
      flags: [],
      root: true,
    },
    { tool: "ip", usage: ["ip address"], goal: "See my IP address", about: "Lists addresses.", parts: [], flags: [], root: false },
  ],
};
const state: ShellState = {
  cwd: "/",
  prompt: "ana@pc:/$",
  known: ["The laptop has an address."],
  picture: {
    title: "Laptop to internet",
    nodes: [
      { id: "n1", label: "Laptop", icon: "laptop", status: "ok", text: "192.0.2.10" },
      { id: "n2", label: null, icon: null, status: "unknown", text: null },
    ],
    links: [{ from: "n1", to: "n2", status: "unknown", text: null }],
  },
  history: [
    {
      command: "ip link",
      output: "NAME  STATE\neth0  UP\nwlan0  DOWN",
      error: false,
      table: { as: "table", unit: "", columns: ["NAME", "STATE"], rows: [["eth0", "UP"], ["wlan0", "DOWN"]] },
    },
    {
      command: "cat a | grep b",
      output: "b",
      error: false,
      stages: [
        { command: "cat a", received: null, passed: 12, preview: "x" },
        { command: "grep b", received: 12, passed: 1, preview: "b" },
      ],
    },
    { command: "sudo ip link set eth0 down", output: "", error: false, consequence: "The cable is off.", harm: true },
  ],
};
const answer = (output: LabActionResult["output"]) =>
  vi.fn().mockResolvedValue({ output, newly_passed: [], checkpoints: [], attempt: { state } });

describe("the visual shell", () => {
  it("draws only what is known, and says it in words too", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Terminal scenario={scenario} state={state} busy={false} onAction={answer({})} />);
    const picture = await screen.findByRole("group", { name: "Laptop to internet" });
    expect(within(picture).getByText("192.0.2.10")).toBeInTheDocument();
    expect(within(picture).getByText("Not found yet")).toBeInTheDocument();
    expect(within(picture).getByText("Laptop to Not found yet: not checked")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "System picture" }));
    expect(screen.queryByRole("group", { name: "Laptop to internet" })).not.toBeInTheDocument();
  });

  it("switches an output between its table and the raw text", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Terminal scenario={scenario} state={state} busy={false} onAction={answer({})} />);
    expect(screen.getByRole("columnheader", { name: "STATE" })).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Show as text" }));
    expect(screen.queryByRole("table")).not.toBeInTheDocument();
    expect(screen.getByText(/wlan0\s+DOWN/)).toBeInTheDocument();
    expect(screen.getByText("Received 12 lines, passed on 1")).toBeInTheDocument();
    expect(screen.getByText("The cable is off.")).toBeInTheDocument();
    // Everything drawn can be hidden; the consequence is not a drawing.
    await user.click(screen.getByRole("button", { name: "Tables and charts" }));
    expect(screen.queryByText(/passed on 1/)).not.toBeInTheDocument();
    expect(screen.getByText("The cable is off.")).toBeInTheDocument();
  });

  it("goes from an intention to a command, ready to fill in", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Terminal scenario={scenario} state={state} busy={false} onAction={answer({})} />);
    await user.click(screen.getByRole("button", { name: "What do you want to do?" }));
    await user.type(screen.getByRole("searchbox"), "other networks");
    await user.click(screen.getByRole("button", { name: /Set where traffic/ }));
    expect(screen.getByText("the router that carries the traffic on")).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: /Put it in the terminal/ }));
    expect(screen.getByRole("textbox", { name: /Command/ })).toHaveValue("ip route add default via <gateway>");
  });

  it("completes with Tab and lets a second Tab leave the field", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Terminal scenario={scenario} state={state} busy={false} onAction={answer({})} />);
    const command = screen.getByRole("textbox", { name: /Command/ });
    await user.type(command, "ip ro{Tab}");
    expect(command).toHaveValue("ip route ");
    expect(command).toHaveFocus();
    await user.clear(command);
    await user.type(command, "ip {Tab}");
    expect(screen.getByText(/Could be: route\s+address/)).toBeInTheDocument();
    await user.tab();
    expect(command).not.toHaveFocus();
  });

  it("opens the editor a command asked for and saves the file as an action", async () => {
    const user = userEvent.setup({ delay: null });
    const onAction = answer({ text: "", edit: { path: "/etc/hosts", text: "old", sudo: true, read_only: false } });
    renderWithProviders(<Terminal scenario={scenario} state={state} busy={false} onAction={onAction} />);
    await user.type(screen.getByRole("textbox", { name: /Command/ }), "sudo nano /etc/hosts{Enter}");
    const file = await screen.findByRole("textbox", { name: "Editing /etc/hosts" });
    await user.clear(file);
    await user.type(file, "new");
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(onAction).toHaveBeenLastCalledWith({ type: "write", path: "/etc/hosts", text: "new", sudo: true });
    expect(await screen.findByRole("textbox", { name: /Command/ })).toBeInTheDocument();
  });

  it("keeps what was written when a save fails, and asks before it is thrown away", async () => {
    const user = userEvent.setup({ delay: null });
    const opened = { text: "", edit: { path: "/etc/hosts", text: "old", sudo: false, read_only: false } };
    const onAction = answer(opened);
    renderWithProviders(<Terminal scenario={scenario} state={state} busy={false} onAction={onAction} />);
    await user.type(screen.getByRole("textbox", { name: /Command/ }), "nano /etc/hosts{Enter}");
    const file = await screen.findByRole("textbox", { name: "Editing /etc/hosts" });
    await user.clear(file);
    await user.type(file, "my work");
    onAction.mockResolvedValue({ output: { text: "nano: Permission denied", error: true }, newly_passed: [], checkpoints: [], attempt: { state } });
    await user.click(screen.getByRole("button", { name: "Save" }));
    expect(await screen.findByRole("alert")).toHaveTextContent("Permission denied");
    expect(file).toHaveValue("my work");
    // The helper would replace the editor, so it waits.
    expect(screen.getByRole("button", { name: "What do you want to do?" })).toBeDisabled();
    await user.type(file, "{Escape}");
    expect(file).toBeInTheDocument();
    await user.click(screen.getByRole("button", { name: "Throw my changes away" }));
    expect(await screen.findByRole("textbox", { name: /Command/ })).toHaveFocus();
  });

  it("counts an accented letter as the server does", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(
      <Terminal
        scenario={scenario}
        state={state}
        busy={false}
        onAction={answer({ text: "", edit: { path: "/etc/hosts", text: "ế".repeat(2001), sudo: true, read_only: false } })}
      />,
    );
    await user.type(screen.getByRole("textbox", { name: /Command/ }), "sudo nano /etc/hosts{Enter}");
    expect(await screen.findByText(/too long/)).toBeInTheDocument();
    expect(screen.getByRole("button", { name: "Save" })).toBeDisabled();
  });

  it("lists what was found out without the picture too", async () => {
    const user = userEvent.setup({ delay: null });
    renderWithProviders(<Terminal scenario={scenario} state={state} busy={false} onAction={answer({})} />);
    await user.click(screen.getByRole("button", { name: "System picture" }));
    expect(screen.getByText("The laptop has an address.")).toBeInTheDocument();
  });
});
