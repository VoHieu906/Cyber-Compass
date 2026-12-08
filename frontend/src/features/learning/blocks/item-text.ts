/** The text of a step, whether it is written as a string or as `{text, icon}`. */
export const stepText = (s: string | { text: string }) => (typeof s === "string" ? s : s.text);

/** The title of a comparison column, whether it is written as a string or as `{label, icon}`. */
export const columnLabel = (c: string | { label: string }) => (typeof c === "string" ? c : c.label);
