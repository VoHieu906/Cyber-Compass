import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { expect, it } from "vitest";

/*
 * The AI authoring guide holds the content rules and the rules of every block word for word as in
 * CONTENT_AUTHORING_GUIDE (D71, D117), so a chatbot and a human author follow the same ones. The api
 * container cannot read docs/, so the guide's source holds a copy, one fragment per rule. When this
 * fails, copy the changed section into the other file and run content:format-guide.
 */
const root = resolve(__dirname, "../../../..");
const read = (path: string) => readFileSync(resolve(root, path), "utf8").replaceAll("\r\n", "\n");
const doc = read("docs/CONTENT_AUTHORING_GUIDE.md");
const source = read("backend/resources/content-format/AI_AUTHORING_GUIDE.source.md");

/** The text under a heading, up to the next heading of level 2 or 3. */
const docSection = (isHeading: (heading: string) => boolean) => {
  const sections = doc.split(/^(?=#{2,3} )/m).filter((part) => isHeading(part.split("\n", 1)[0].replace(/^#+ /, "")));
  expect(sections).toHaveLength(1);
  return sections[0].slice(sections[0].indexOf("\n")).trim();
};

const rules = [...source.matchAll(/<!-- include: (.*?) -->\n([\s\S]*?)\n<!-- end include -->/g)];
const blocks = [...source.matchAll(/<!-- block: (.*?) -->\n([\s\S]*?)\n<!-- end block -->/g)];

it("finds the shared rules and all block types", () => {
  expect(rules.length).toBeGreaterThanOrEqual(9);
  const documented = [...doc.matchAll(/^### `([a-z0-9-]+)`: /gm)].map((match) => match[1]);
  expect(blocks.map((match) => match[1])).toEqual(documented);
});

it.each(rules.map((match) => [match[1], match[2]]))("%s is the same in both guides", (title, text) => {
  expect(text).toBe(docSection((heading) => heading.replace(/^\d+\. /, "") === title));
});

it.each(blocks.map((match) => [match[1], match[2]]))("the rules of %s are the same in both guides", (type, text) => {
  expect(text).toBe(docSection((heading) => heading.startsWith(`\`${type}\`: `)));
});
