import { execFileSync } from "node:child_process";
import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import * as lucideReact from "lucide-react";
import { expect, it } from "vitest";
import { ICON_IDS } from "./ids.generated";
import { LUCIDE } from "./lucide.generated";
import { ICONS, KIND_ICONS } from "./registry.generated";

const contract = JSON.parse(
  readFileSync(resolve(__dirname, "../../../../backend/contracts/icons/registry.json"), "utf8"),
);

it("generated files are up to date with the contract (npm run icons:gen)", () => {
  expect(() => execFileSync(process.execPath, ["scripts/gen-icons.mjs", "--check"], { stdio: "pipe" })).not.toThrow();
});

it("lists exactly the contract's ids", () => {
  expect(ICONS.map((i) => i.id)).toEqual(contract.icons.map((i: { id: string }) => i.id));
  expect([...ICON_IDS]).toEqual(contract.icons.map((i: { id: string }) => i.id));
  expect(Object.keys(LUCIDE).sort()).toEqual(ICONS.map((i) => i.id).sort());
});

it("maps every id to a Lucide icon that exists in the installed version", () => {
  const exported = lucideReact as unknown as Record<string, unknown>;
  for (const icon of contract.icons) {
    const name = icon.lucide
      .split("-")
      .map((p: string) => p[0].toUpperCase() + p.slice(1))
      .join("");
    expect(exported[name], `${icon.id} -> ${name}`).toBeDefined();
    expect(LUCIDE[icon.id as keyof typeof LUCIDE], icon.id).toBe(exported[name]);
  }
});

it("gives every topology and cluster device kind an icon", () => {
  for (const id of Object.values(KIND_ICONS)) expect(LUCIDE[id]).toBeDefined();
  expect(Object.keys(KIND_ICONS)).toHaveLength(13);
});

it("keeps the topology picture of every kind the same as its registry icon", async () => {
  const { DEVICE_ICONS } = await import("@/features/learning/blocks/topology");
  for (const [kind, id] of Object.entries(KIND_ICONS)) {
    if (kind !== "concept") expect(DEVICE_ICONS[kind as keyof typeof DEVICE_ICONS], kind).toBe(LUCIDE[id]);
  }
});
