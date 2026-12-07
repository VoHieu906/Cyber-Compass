/** The colours of a zone or a cluster group: topology's four tones, plus two more for groups (D95). */
export const ZONE_TONE = {
  trusted: "var(--color-ok)",
  untrusted: "var(--color-bad)",
  dmz: "var(--color-attn)",
  neutral: "var(--color-rule-2)",
  accent: "var(--color-accent)",
  muted: "var(--color-muted)",
} as const;
