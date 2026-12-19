import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { buildsDiffer } from "./app-version";

// semver.org's recommended pattern (SemVer 2.0.0).
const SEMVER =
  /^(0|[1-9]\d*)\.(0|[1-9]\d*)\.(0|[1-9]\d*)(?:-((?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*)(?:\.(?:0|[1-9]\d*|\d*[a-zA-Z-][0-9a-zA-Z-]*))*))?(?:\+([0-9a-zA-Z-]+(?:\.[0-9a-zA-Z-]+)*))?$/;
const version = readFileSync("../VERSION", "utf8").trim();

describe("the VERSION file", () => {
  it("is one valid SemVer release version", () => {
    expect(version).toMatch(SEMVER);
    expect(version).not.toContain("-dev");
  });

  it("has its entry in CHANGELOG.md", () => {
    expect(readFileSync("../CHANGELOG.md", "utf8")).toContain(`## [${version}]`);
  });
});

describe("buildsDiffer", () => {
  const build = { version: "1.1.0", sha: "abc1234", builtAt: "2026-12-20T09:30:00Z" };

  it("is false for the same build, whatever the build times", () => {
    expect(buildsDiffer(build, { ...build, builtAt: "2026-12-20T09:31:00Z" })).toBe(false);
  });

  it("is true when the version or the commit differs", () => {
    expect(buildsDiffer(build, { ...build, version: "1.0.0" })).toBe(true);
    expect(buildsDiffer(build, { ...build, sha: "def5678" })).toBe(true);
  });

  it("never counts an unknown commit as a difference", () => {
    expect(buildsDiffer(build, { ...build, sha: "unknown" })).toBe(false);
  });
});
