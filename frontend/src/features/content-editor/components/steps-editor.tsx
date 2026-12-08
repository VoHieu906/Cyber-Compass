"use client";

import { Plus } from "lucide-react";
import { useTranslations } from "next-intl";
import { useId } from "react";
import { Button } from "@/components/ui/button";
import { controlClasses } from "@/components/ui/input";
import { errorAt, moveItem, type FieldErrors } from "../editor-state";
import { iconedIcon, iconedText, withIcon, withText, type Iconed } from "../icon-items";
import { IconPicker } from "./icon-picker";
import { RowControls } from "./list-editors";

type Step = Iconed<"text">;

/**
 * The steps of a `steps` block (D96): each is its text, or its text with an icon. Changing the text keeps the
 * icon, and removing the icon gives back a plain string, so a block with no icons is saved as it always was.
 */
export function StepsEditor({
  items,
  onChange,
  errors,
  errorPrefix,
  maxItems,
}: {
  items: Step[];
  onChange: (items: Step[]) => void;
  errors: FieldErrors;
  errorPrefix: string;
  maxItems: number;
}) {
  const t = useTranslations("content.editor");
  const groupId = useId();
  const listError = errorAt(errors, errorPrefix);
  return (
    <fieldset className="flex min-w-0 flex-col gap-2" aria-describedby={listError ? `${groupId}-error` : undefined}>
      <legend className="mb-1.5 text-sm font-medium text-ink">{t("steps")}</legend>
      {items.length === 0 ? <p className="text-sm">{t("emptyList")}</p> : null}
      <ol className="flex flex-col gap-2">
        {items.map((item, i) => {
          const label = `${t("steps")} ${i + 1}`;
          const error = errorAt(errors, `${errorPrefix}.${i}`) ?? errorAt(errors, `${errorPrefix}.${i}.text`);
          return (
            <li key={i} className="flex flex-col gap-1">
              <div className="flex items-start gap-2">
                <span aria-hidden className="measured mt-2.5 w-5 shrink-0 text-right text-xs text-muted">
                  {i + 1}
                </span>
                <IconPicker
                  what={label}
                  value={iconedIcon(item)}
                  onChange={(icon) => onChange(items.map((x, j) => (j === i ? withIcon<"text">(x, "text", icon) : x)))}
                  error={errorAt(errors, `${errorPrefix}.${i}.icon`)}
                />
                <textarea
                  value={iconedText(item, "text")}
                  aria-label={label}
                  aria-invalid={Boolean(error)}
                  rows={2}
                  onChange={(e) =>
                    onChange(items.map((x, j) => (j === i ? withText<"text">(x, "text", e.target.value) : x)))
                  }
                  className={controlClasses(Boolean(error), "h-auto py-2")}
                />
                <RowControls
                  index={i}
                  count={items.length}
                  label={label}
                  onMove={(to) => onChange(moveItem(items, i, to))}
                  onRemove={() => onChange(items.filter((_, j) => j !== i))}
                />
              </div>
              {error ? <p className="pl-7 text-sm text-bad">{error}</p> : null}
            </li>
          );
        })}
      </ol>
      {listError ? (
        <p id={`${groupId}-error`} className="text-sm text-bad">
          {listError}
        </p>
      ) : null}
      {items.length < maxItems ? (
        <div>
          <Button variant="ghost" size="sm" onClick={() => onChange([...items, ""])}>
            <Plus aria-hidden />
            {t("addStep")}
          </Button>
        </div>
      ) : null}
    </fieldset>
  );
}
