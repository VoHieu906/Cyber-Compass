// Words, visuals and honest minutes of every lesson (the rule is in README.md, "Length and time").
//   node scripts/course-media/computer-networking-101/measure.mjs [course.yaml] [--set]
// Fails when a lesson states other minutes than its content needs; --set writes the right ones.
import { readFileSync, writeFileSync } from "node:fs";
import { createRequire } from "node:module";
import { join } from "node:path";

const root = process.cwd();
const yaml = createRequire(join(root, "frontend/package.json"))("js-yaml");
const file = process.argv.slice(2).find((a) => !a.startsWith("--")) ?? "backend/content/courses/computer-networking-101.yaml";
let text = readFileSync(file, "utf8");

// The same words as Go's documents.ReadingMinutes: identifiers and settings are not read.
const SKIP = new Set("id key from to parent tone scale unit language color media url code kind shape icon target layout loop loop_kind effect at via uses span style open".split(" "));
const TEXT = new Set(["prose", "callout", "steps", "code", "comparison", "knowledge-check"]);
const count = (string) => (string.match(/[\p{L}\p{N}][\p{L}\p{N}'’-]*/gu) ?? []).length;
function words(value, key = "") {
  if (typeof value === "string") return SKIP.has(key) ? 0 : count(value);
  if (Array.isArray(value)) return value.reduce((sum, item) => sum + words(item, key), 0);
  if (value && typeof value === "object") return Object.entries(value).reduce((sum, [name, item]) => sum + words(item, name), 0);
  return 0;
}

export function measure(lesson) {
  let total = 0, visuals = 0, studied = 0, questions = 0, run = 0, longest = 0;
  for (const { type, heading, payload } of lesson.sections) {
    total += count(heading ?? "") + words(payload);
    if (type === "code") total += payload.code.split("\n").length;
    if (type === "knowledge-check") questions += payload.questions.length;
    if (type === "code" || type === "comparison") studied++;
    if (TEXT.has(type)) longest = Math.max(longest, ++run);
    else (run = 0), visuals++;
  }
  return { total, visuals, longest, minutes: Math.ceil(total / 200 + (visuals + studied + questions) / 2) };
}

let wrong = 0;
for (const chapter of yaml.load(text).chapters)
  for (const lesson of chapter.lessons) {
    const m = measure(lesson);
    const ok = m.minutes === lesson.minutes;
    if (!ok) wrong++;
    console.log(`${lesson.slug.padEnd(42)} ${String(lesson.sections.length).padStart(3)} sections ${String(m.total).padStart(5)} words ${String(m.visuals).padStart(3)} visuals, longest text run ${m.longest}, ${m.minutes} min${ok ? "" : ` (says ${lesson.minutes})`}`);
    if (!ok && process.argv.includes("--set"))
      text = text.replace(new RegExp(`(slug: ${lesson.slug}\\r?\\n[\\s\\S]*?minutes: )\\d+`), `$1${m.minutes}`);
  }
if (process.argv.includes("--set")) writeFileSync(file, text);
else if (wrong) process.exitCode = 1;
