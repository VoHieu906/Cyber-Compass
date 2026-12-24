"use client";

import { useTranslations } from "next-intl";
import { useId, useState } from "react";
import { Button } from "@/components/ui/button";
import type { ShellEdit } from "../types";

/** The most one save may hold (the engine refuses more). */
const MAX_TEXT = 6000;

/** What `nano` opens: the file as plain text, saved back through the server engine like any command. */
export function FileEditor({
  edit,
  busy,
  onSave,
  onClose,
}: {
  edit: ShellEdit;
  busy: boolean;
  onSave: (text: string) => void;
  onClose: () => void;
}) {
  const t = useTranslations("labs.shell.editor");
  const [text, setText] = useState(edit.text);
  const id = useId();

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
        maxLength={MAX_TEXT}
        spellCheck={false}
        onChange={(event) => setText(event.target.value)}
        onKeyDown={(event) => {
          if (event.key === "Escape") onClose();
        }}
        className="min-h-48 w-full flex-1 resize-none rounded-control border border-field-edge bg-paper p-3 font-mono text-[0.8125rem] leading-relaxed whitespace-pre text-ink"
      />
      <div className="flex flex-wrap justify-end gap-2">
        <Button variant="ghost" size="sm" onClick={onClose}>
          {edit.read_only ? t("close") : t("cancel")}
        </Button>
        {edit.read_only ? null : (
          <Button size="sm" loading={busy} onClick={() => onSave(text)}>
            {t("save")}
          </Button>
        )}
      </div>
    </div>
  );
}
