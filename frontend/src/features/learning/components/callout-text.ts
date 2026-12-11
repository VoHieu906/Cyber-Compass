/** Labels the recap and fun-fact callouts print themselves (`learn.callout`), in both locales. */
const LABELS: Record<"recap" | "fun-fact", string[]> = {
  recap: ["In other words", "Nói cách khác"],
  "fun-fact": ["Fun fact", "Chuyện thú vị"],
};

/**
 * Drops a leading copy of the callout's own label ("In other words: …") so the reader
 * does not see it twice; the label stays in the header. The label counts only when `:`, `,` or `—`
 * (or the end of the text) follows it; "In other words more cores…" is a sentence and stays as written.
 */
export function stripOwnLabel(tone: string, text: string): string {
  const labels = LABELS[tone as keyof typeof LABELS];
  if (!labels) return text;
  const trimmed = text.trimStart();
  for (const label of labels) {
    if (trimmed.slice(0, label.length).toLocaleLowerCase() !== label.toLocaleLowerCase()) continue;
    // The rule (same as the editor hint): the label, optional spaces, then ":", "," or "—", or the end of the text.
    const m = /^\s*(?:[:,—]\s*|$)/u.exec(trimmed.slice(label.length));
    if (!m) continue;
    const body = trimmed.slice(label.length + m[0].length);
    return body.charAt(0).toLocaleUpperCase() + body.slice(1);
  }
  return text;
}
