import { readFileSync } from "node:fs";
import { resolve } from "node:path";
import { describe, expect, it } from "vitest";
import { refUrl } from "./cluster-refs";

const pairs = JSON.parse(
  readFileSync(resolve(__dirname, "../../../../../backend/contracts/blocks/fixtures/cluster.refs.json"), "utf8"),
) as { ref: string; url: string }[];

describe("refUrl", () => {
  it.each(pairs)("$ref links to $url", ({ ref, url }) => expect(refUrl(ref)).toBe(url));
  it.each(["", "t1557", "T155", "T1557.1", "CWE-", "CVE-21-1", "CAPEC-12345", "T1557 ", "https://x.test/T1557"])(
    "makes no link for %j",
    (bad) => expect(refUrl(bad)).toBeNull(),
  );
});
