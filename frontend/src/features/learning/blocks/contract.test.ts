import { readdirSync, readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { blockSchemas, sectionSourcesSchema } from "./schemas";

/*
 * Contract (ARCHITECTURE D18): for every block type, the zod mirror accepts and rejects exactly
 * the fixtures the backend's JSON Schemas and cross-reference checks do. The fixtures live with
 * the backend schemas, and Pest runs the same files through the BlockRegistry.
 */
const FIXTURES = resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures");
const load = (name: string): unknown[] => JSON.parse(readFileSync(`${FIXTURES}/${name}`, "utf8"));
const types = Object.keys(blockSchemas) as (keyof typeof blockSchemas)[];

it("has a zod schema for every backend fixture set, and fixtures for every schema", () => {
  const fixtureTypes = new Set(
    readdirSync(FIXTURES)
      .filter((f) => /\.(in)?valid\.json$/.test(f)) // not the guide examples' sources
      .map((f) => f.replace(/\.(in)?valid\.json$/, "")),
  );
  expect([...fixtureTypes].sort()).toEqual([...types].sort());
});

describe.each(types)("%s contract", (type) => {
  const schema = blockSchemas[type];

  it.each(load(`${type}.valid.json`).map((p, i) => [i, p]))("accepts valid fixture #%i", (_i, payload) => {
    expect(schema.safeParse(payload).error?.issues ?? []).toEqual([]);
  });

  it.each(load(`${type}.invalid.json`).map((p, i) => [i, p]))("rejects invalid fixture #%i", (_i, payload) => {
    expect(schema.safeParse(payload).success).toBe(false);
  });
});

// The guide's further examples ({payload, sources}) are accepted by the same mirrors.
describe("further guide examples", () => {
  const extras = readdirSync(FIXTURES).filter((f) => /\.example-\d+\.json$/.test(f));
  it("exist for tension", () => expect(extras).toContain("tension.example-2.json"));
  it.each(extras)("%s is accepted by the zod schemas", (file) => {
    const type = file.split(".")[0] as keyof typeof blockSchemas;
    const { payload, sources } = JSON.parse(readFileSync(`${FIXTURES}/${file}`, "utf8"));
    expect(blockSchemas[type].safeParse(payload).error?.issues ?? []).toEqual([]);
    expect(sectionSourcesSchema.safeParse(sources).error?.issues ?? []).toEqual([]);
  });
});

// Section sources (D68) share one schema across block types; Pest runs the same fixtures.
describe("section sources contract", () => {
  const dir = resolve(__dirname, "../../../../../backend/contracts/documents/fixtures");
  const fixtures = (kind: string): unknown[] => JSON.parse(readFileSync(`${dir}/sources.${kind}.json`, "utf8"));

  it.each(fixtures("valid").map((s, i) => [i, s]))("accepts valid fixture #%i", (_i, sources) => {
    expect(sectionSourcesSchema.safeParse(sources).error?.issues ?? []).toEqual([]);
  });

  it.each(fixtures("invalid").map((s, i) => [i, s]))("rejects invalid fixture #%i", (_i, sources) => {
    expect(sectionSourcesSchema.safeParse(sources).success).toBe(false);
  });
});

// Rule parity (D105): every layer-stack case is refused by zod with the server's code at the server's path
// (backend TestLayerStackRules reads the same file).
describe("layer-stack rule cases", () => {
  const cases: { name: string; path: string; code: string; payload: unknown }[] = load(
    "layer-stack.cases.json",
  ) as never;
  it.each(cases.map((c) => [c.name, c]))("%s", (_name, c) => {
    const issues = blockSchemas["layer-stack"].safeParse(c.payload).error?.issues ?? [];
    const found = issues.map(
      (i) => `${i.path.join(".")} ${(i as { params?: { code?: string } }).params?.code ?? i.code}`,
    );
    expect(found).toContain(`${c.path} ${c.code}`);
    // No other rule fires (a cycle names each of its layers, all with the same code).
    expect(found.filter((f) => !f.endsWith(` ${c.code}`))).toEqual([]);
  });
});

// Rule parity (D112): the legend cases are refused by zod with the server's code at the server's path, and nothing
// else (backend TestDiagramColourRules reads the same file).
describe("diagram colour rule cases", () => {
  const cases: { name: string; type: keyof typeof blockSchemas; path: string; code: string; payload: unknown }[] = load(
    "diagram-colors.cases.json",
  ) as never;
  it.each(cases.map((c) => [c.name, c]))("%s", (_name, c) => {
    const issues = blockSchemas[c.type].safeParse(c.payload).error?.issues ?? [];
    const found = issues.map(
      (i) => `${i.path.join(".")} ${(i as { params?: { code?: string } }).params?.code ?? i.code}`,
    );
    expect(found).toEqual([`${c.path} ${c.code}`]);
  });
});
