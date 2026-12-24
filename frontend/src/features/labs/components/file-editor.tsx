"use client";

import { useTranslations } from "next-intl";
import { useId, useState } from "react";
import { Button } from "@/components/ui/button";
import type { ShellEdit } from "../types";

/** The most one save may hold, in bytes as the engine counts it: an accented letter takes two or three. */
const MAX_BYTES = 6000;

/** What `nano` opens: the file as plain text, saved back through the server engine like any command. */
export function FileEditor({
  edit,
  busy,
  problem,
  onSave,
  onClose,
}: {
  edit: ShellEdit;
  busy: boolean;
  /** Why the last save failed, in the words of the simulated tool. */
  problem: string | null;
  onSave: (text: string) => void;
  onClose: () => void;
}) {
  const t = useTranslations("labs.shell.editor");
  const [text, setText] = useState(edit.text);
  const [asking, setAsking] = useState(false);
  const id = useId();
  const tooLong = new TextEncoder().encode(text).length > MAX_BYTES;
  const leave = () => (text === edit.text || edit.read_only ? onClose() : setAsking(true));

  return (
    <div className="flex min-h-0 flex-1 flex-col gap-2 p-3">
      <label htmlFor={id} className="font-mono text-[0.8125rem] text-ink">
        {t("file", { path: edit.path })}
      </label>
      {edit.read_only ? <p className="text-sm text-bad">{t("readOnly")}</p> : null}
      <textarea
        id={id}
        autoFocus
        value={text}
        readOnly={edit.read_only}
        aria-invalid={tooLong || undefined}
        aria-describedby={tooLong ? `${id}-long` : undefined}
        spellCheck={false}
        onChange={(event) => setText(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Escape") leave();
        }}
        className="min-h-48 w-full flex-1 resize-none rounded-control border border-field-edge bg-paper p-3 font-mono text-[0.8125rem] leading-relaxed whitespace-pre text-ink"
      />
      {tooLong ? (
        <p id={`${id}-long`} className="text-sm text-bad">
          {t("tooLong")}
        </p>
      ) : null}
      {problem ? (
        <p role="alert" className="text-sm text-bad">
          {problem}
        </p>
      ) : null}
      {asking ? (
        <div role="alert" className="flex flex-wrap items-center justify-end gap-2">
          <p className="text-sm text-ink">{t("unsaved")}</p>
          <Button variant="ghost" size="sm" onClick={() => setAsking(false)}>
            {t("keep")}
          </Button>
          <Button variant="danger" size="sm" onClick={onClose}>
            {t("discard")}
          </Button>
        </div>
      ) : (
        <div className="flex flex-wrap justify-end gap-2">
          <Button variant="ghost" size="sm" onClick={leave}>
            {edit.read_only ? t("close") : t("cancel")}
          </Button>
          {edit.read_only ? null : (
            <Button size="sm" loading={busy} disabled={tooLong} onClick={() => onSave(text)}>
              {t("save")}
            </Button>
          )}
        </div>
      )}
    </div>
  );
}
