export type Marker = "**" | "*" | "++";

const LINE = /^(\s*(?:- |\d{1,3}[.)]\s)?\s*)(.*?)(\s*)$/;

/**
 * The edit that puts a marker around the selected words, or takes it away when they have it (D114).
 * Markup ends with its line and a list marker must come first, so each selected line is marked on its own.
 */
export function toggleMarker(value: string, selectionStart: number, selectionEnd: number, marker: Marker) {
  const selected = value.slice(selectionStart, selectionEnd);
  if (selected.includes("\n")) {
    const text = selected
      .split("\n")
      .map((line) => {
        const [, lead, words, rest] = LINE.exec(line)!;
        return words ? lead + marker + words + marker + rest : line;
      })
      .join("\n");
    const selectTo = selectionStart + text.length;
    return { from: selectionStart, to: selectionEnd, text, selectFrom: selectionStart, selectTo };
  }

  // A marker beside a space is plain text, so the spaces stay outside.
  const words = selected.trim() || selected;
  const start = selectionStart + selected.indexOf(words);
  const end = start + words.length;
  const size = marker.length;
  if (words && isMarked(value, start, end, marker)) {
    return { from: start - size, to: end + size, text: words, selectFrom: start - size, selectTo: end - size };
  }
  return { from: start, to: end, text: marker + words + marker, selectFrom: start + size, selectTo: end + size };
}

function isMarked(value: string, start: number, end: number, marker: Marker): boolean {
  const before = /(\*+|\++)$/.exec(value.slice(0, start))?.[0] ?? "";
  const after = /^(\*+|\++)/.exec(value.slice(end))?.[0] ?? "";
  if (before[0] !== marker[0] || after[0] !== marker[0]) return false;
  const run = Math.min(before.length, after.length);
  // Three stars are bold and italic together.
  return run === marker.length || (marker !== "++" && run === 3);
}
