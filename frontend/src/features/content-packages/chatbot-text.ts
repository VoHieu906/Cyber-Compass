import type { PackageReport } from "./types";

/** The package format this app reads (`Format` and `FormatVersion` in backend/internal/content/packages). */
export const PACKAGE_FORMAT = "cybercompass.content";
export const PACKAGE_VERSION = 1;

/** The most error lines the text carries (the API already sends at most 100). */
export const MAX_ERROR_LINES = 100;

/**
 * The errors of a rejected package as plain text to paste back into the chatbot that wrote it.
 * Always English, whatever the interface language: it is read by the chatbot, which writes the
 * content in English (O2).
 */
export function chatbotErrorText(
  report: Pick<PackageReport, "issues" | "more_issues"> & { kind?: string | null },
): string {
  // The server's message already says what was expected, what was found and an example. The line has
  // the form both AI guides describe: place, code, message.
  const all = report.issues.map((issue) => `- ${issue.path} [${issue.code}]: ${issue.message}`);
  // A badly broken package can fail thousands of checks: the first ones are enough to act on.
  const lines = all.slice(0, MAX_ERROR_LINES);
  const more = all.length - lines.length + (report.more_issues ?? 0);
  const total = lines.length + more;
  const count = total === 1 ? "1 error" : `${total} errors`;

  // A lab package is written from its own guide and has no uuids or keys (D81).
  const lab = report.kind === "lab";

  return [
    `CyberCompass ${lab ? "lab" : "content"} package (format "${PACKAGE_FORMAT}", version ${PACKAGE_VERSION}): ${count}.`,
    ...lines,
    ...(more > 0
      ? [`…and ${more} more ${more === 1 ? "error" : "errors"}. Fix these first; checking again will list the rest.`]
      : []),
    "",
    lab
      ? "Fix only these errors, following the AI lab authoring guide (LAB_AUTHORING_GUIDE.md): keep the slug, every id and everything else unchanged, make sure at least one reference solution completes every task and no decoy does, and return the complete package as one valid JSON document in its own code block or file. Short notes to me may follow it, never inside it."
      : "Fix only these errors, keep every uuid and key unchanged, and return the complete package as one valid JSON document in its own code block or file. Short notes to me may follow it, never inside it.",
  ].join("\n");
}
