"use client";

import { Shapes, X } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { useState } from "react";
import { Dialog } from "@/components/ui/dialog";
import { BlockIcon } from "@/lib/icons/block-icon";
import { ICONS } from "@/lib/icons/registry.generated";
import { cn } from "@/lib/utils";
import { IconGallery } from "./icon-gallery";

/**
 * The optional `icon` of an item (D96): a button that shows the chosen icon and opens the gallery in a dialog,
 * and a button to remove it. `what` names the item for assistive technology ("Step 2", "Column 1").
 */
export function IconPicker({
  what,
  value,
  onChange,
  error,
}: {
  what: string;
  value: string | undefined;
  onChange: (icon: string | undefined) => void;
  error?: string;
}) {
  const t = useTranslations("content.icons");
  const locale = useLocale() === "vi" ? "vi" : "en";
  const [open, setOpen] = useState(false);
  const current = value ? ICONS.find((i) => i.id === value) : undefined;
  const name = current ? current.label[locale] : value ? value : t("none");
  return (
    <div className="flex shrink-0 flex-col gap-1">
      <div className="flex items-center gap-1">
        <button
          type="button"
          aria-haspopup="dialog"
          aria-label={t("choose", { what, current: name })}
          title={name}
          onClick={() => setOpen(true)}
          className={cn(
            "flex size-10 shrink-0 items-center justify-center rounded-control border bg-paper-3 text-ink hover:border-muted",
            "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
            error ? "border-bad" : "border-field-edge",
          )}
        >
          {value ? (
            <BlockIcon id={value} className="size-5" fallback={<span className="size-5" />} />
          ) : (
            <Shapes aria-hidden className="size-5 text-muted" />
          )}
        </button>
        {value ? (
          <button
            type="button"
            aria-label={t("remove", { what })}
            onClick={() => onChange(undefined)}
            className="rounded-control p-1.5 text-muted hover:text-ink focus-visible:outline-2 focus-visible:outline-focus"
          >
            <X aria-hidden className="size-4" />
          </button>
        ) : null}
      </div>
      {error ? <p className="max-w-40 text-sm text-bad">{error}</p> : null}
      <Dialog
        open={open}
        onClose={() => setOpen(false)}
        title={t("title")}
        description={t("pickerHint", { what })}
        closeLabel={t("close")}
        className="w-[min(60rem,calc(100vw-2*var(--gutter)))]"
      >
        <div className="max-h-[65vh] overflow-y-auto pr-1">
          <IconGallery
            selected={value}
            onPick={(id) => {
              onChange(id);
              setOpen(false);
            }}
          />
        </div>
      </Dialog>
    </div>
  );
}

/** The picker with a visible label, for the forms of blocks whose items carry an optional icon. */
export function IconField({
  what,
  value,
  onChange,
  error,
}: {
  what: string;
  value: string | undefined;
  onChange: (icon: string | undefined) => void;
  error?: string;
}) {
  const t = useTranslations("content.icons");
  return (
    <div className="flex items-center gap-3">
      <span className="text-sm font-medium text-ink">{t("field")}</span>
      <IconPicker what={what} value={value} onChange={onChange} error={error} />
    </div>
  );
}
