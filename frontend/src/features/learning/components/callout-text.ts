/** Labels the recap and fun-fact callouts print themselves (`learn.callout`), in both locales. */
const LABELS: Record<"recap" | "fun-fact", string[]> = {
  recap: ["In other words", "Nói cách khác"],
  "fun-fact": ["Fun fact", "Chuyện thú vị"],
};

/**
 * Drops a leading copy of the callout's own label ("In other words: …") so the reader
 * does not see it twice; the label stays in the header. Any other text is returned as is.
 */
export function stripOwnLabel(tone: string, text: string): string {
  const labels = LABELS[tone as keyof typeof LABELS];
  if (!labels) return text;
  const trimmed = text.trimStart();
  for (const label of labels) {
    if (trimmed.slice(0, label.length).toLocaleLowerCase() !== label.toLocaleLowerCase()) continue;
    const rest = trimmed.slice(label.length);
    // The label must end the word: "Fun facts" is not "Fun fact".
    if (rest !== "" && /^[\p{L}\p{N}]/u.test(rest)) continue;
    const body = rest.replace(/^\s*[:,—]?\s*/u, "");
    if (!body) return text;
    return body.charAt(0).toLocaleUpperCase() + body.slice(1);
  }
  return text;
}
