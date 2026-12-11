import { readdirSync, readFileSync, statSync } from "node:fs";
import { join, resolve } from "node:path";
import { describe, expect, it } from "vitest";

/* D100: titles and item labels in the learner reader use the title weight tokens, and the face ships those weights. */
const src = resolve(__dirname, "..");
const read = (p: string) => readFileSync(join(src, p), "utf8");

function files(dir: string): string[] {
  return readdirSync(dir).flatMap((n) => {
    const p = join(dir, n);
    return statSync(p).isDirectory() ? files(p) : /\.tsx$/.test(n) && !/\.test\./.test(n) ? [p] : [];
  });
}

describe("title weight (D100)", () => {
  it("defines the two tokens and maps them to utilities", () => {
    expect(read("styles/tokens.css")).toMatch(/--title-weight: 600;\s*--title-weight-strong: 700;/);
    expect(read("app/globals.css")).toContain("--font-weight-title: var(--title-weight);");
    expect(read("app/globals.css")).toContain("--font-weight-title-strong: var(--title-weight-strong);");
  });

  it("loads the weights the tokens ask for, so the browser never fakes a bold", () => {
    expect(read("app/layout.tsx")).toMatch(/Be_Vietnam_Pro[\s\S]*?weight: \["400", "500", "600", "700"\]/);
  });

  it("every heading in the learner reader carries font-title", () => {
    const missing = files(join(src, "features/learning")).flatMap((f) =>
      readFileSync(f, "utf8")
        .split("\n")
        .map((line, i) => ({ f, i, line }))
        .filter(({ line }) => /<h[1-3][\s>]/.test(line) && !line.includes("font-title"))
        .map(({ f: file, i }) => `${file.slice(src.length)}:${i + 1}`),
    );
    // A multi-line tag keeps its className on a later line; check those separately.
    const multiline = files(join(src, "features/learning")).flatMap((f) => {
      const text = readFileSync(f, "utf8");
      return [...text.matchAll(/<h[1-3]\n([\s\S]*?)>/g)]
        .filter((m) => !m[1].includes("font-title"))
        .map(() => f.slice(src.length));
    });
    expect(missing).toEqual([]);
    expect(multiline).toEqual([]);
  });
});
