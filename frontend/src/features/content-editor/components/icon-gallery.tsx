"use client";

import { Search } from "lucide-react";
import { useLocale, useTranslations } from "next-intl";
import { useId, useMemo, useState } from "react";
import { BlockIcon } from "@/lib/icons/block-icon";
import { ICON_GROUPS, ICONS, type IconId } from "@/lib/icons/registry.generated";
import { controlClasses } from "@/components/ui/input";
import { cn } from "@/lib/utils";

/*
 * Every icon of the registry (D96), grouped, with a label in the reader's language, its id and a search over
 * labels, ids, keywords and group names. It is the picker's list and, with no `onPick`, the read-only gallery
 * (admin Icons page) for reviewing the shapes after a registry change.
 */
type Entry = (typeof ICONS)[number];

const fold = (s: string) =>
  s
    .toLowerCase()
    .normalize("NFD")
    .replace(/\p{Diacritic}/gu, "")
    .replace(/đ/g, "d");

export function IconGallery({
  onPick,
  selected,
  showSource = false,
  className,
}: {
  onPick?: (id: IconId) => void;
  selected?: string;
  /** Also print the Lucide icon each id draws (the gallery page, for reviewing swaps). */
  showSource?: boolean;
  className?: string;
}) {
  const t = useTranslations("content.icons");
  const locale = useLocale() === "vi" ? "vi" : "en";
  const [query, setQuery] = useState("");
  const searchId = useId();
  const needle = fold(query.trim());

  const groups = useMemo(() => {
    const matches = (i: Entry, groupLabels: string) =>
      !needle || fold([i.id, i.label.en, i.label.vi, i.lucide, ...i.keywords, groupLabels].join(" ")).includes(needle);
    return ICON_GROUPS.map((g) => {
      const labels = `${g.label.en} ${g.label.vi}`;
      return { group: g, icons: ICONS.filter((i) => i.group === g.id && matches(i, labels)) };
    }).filter((g) => g.icons.length > 0);
  }, [needle]);
  const count = groups.reduce((n, g) => n + g.icons.length, 0);

  return (
    <div className={cn("flex min-w-0 flex-col gap-4", className)}>
      <div className="flex flex-col gap-1.5">
        <label htmlFor={searchId} className="text-sm font-medium text-ink">
          {t("search")}
        </label>
        <div className="relative">
          <Search
            aria-hidden
            className="pointer-events-none absolute top-1/2 left-3 size-4 -translate-y-1/2 text-muted"
          />
          <input
            id={searchId}
            type="search"
            value={query}
            onChange={(e) => setQuery(e.target.value)}
            placeholder={t("searchPlaceholder")}
            autoComplete="off"
            className={controlClasses(false, "pl-9")}
          />
        </div>
        <p role="status" className="text-sm text-muted">
          {count === 0 ? t("noResults", { query: query.trim() }) : t("count", { count })}
        </p>
      </div>
      {groups.map(({ group, icons }) => (
        <section key={group.id} aria-labelledby={`${searchId}-${group.id}`} className="flex flex-col gap-2">
          <h3 id={`${searchId}-${group.id}`} className="text-sm font-medium text-ink">
            {group.label[locale]} <span className="measured text-muted">({icons.length})</span>
          </h3>
          <ul className="grid grid-cols-[repeat(auto-fill,minmax(7.5rem,1fr))] gap-2">
            {icons.map((i) => {
              const body = (
                <>
                  <BlockIcon id={i.id} className="size-6 text-ink" strokeWidth={1.75} />
                  <span className="text-sm leading-tight font-medium text-ink">{i.label[locale]}</span>
                  <span className="measured text-xs leading-tight break-all text-muted">{i.id}</span>
                  {showSource ? (
                    <span className="measured text-[11px] leading-tight break-all text-muted">{i.lucide}</span>
                  ) : null}
                </>
              );
              const cell = "flex h-full w-full flex-col items-center gap-1 rounded-control border p-2.5 text-center";
              return (
                <li key={i.id}>
                  {onPick ? (
                    <button
                      type="button"
                      aria-pressed={selected === i.id}
                      aria-label={`${i.label[locale]} (${i.id})`}
                      onClick={() => onPick(i.id)}
                      className={cn(
                        cell,
                        "transition-[background-color,border-color] duration-[var(--dur-micro)] hover:bg-paper-3 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus",
                        selected === i.id ? "border-accent bg-accent-soft" : "border-rule bg-paper-2",
                      )}
                    >
                      {body}
                    </button>
                  ) : (
                    <div className={cn(cell, "border-rule bg-paper-2")}>{body}</div>
                  )}
                </li>
              );
            })}
          </ul>
        </section>
      ))}
    </div>
  );
}

/**
 * For the blocks edited as JSON: the gallery behind a disclosure. Clicking an icon copies its id, to paste as the
 * value of an `icon` field.
 */
export function IconIdBrowser() {
  const t = useTranslations("content.icons");
  const [copied, setCopied] = useState<string | null>(null);
  return (
    <details className="rounded-control border border-rule p-3">
      <summary className="cursor-pointer text-sm font-medium text-ink">{t("browse")}</summary>
      <div className="mt-3 flex flex-col gap-3">
        <p className="text-sm">{t("copy")}</p>
        <p role="status" className="text-sm text-ink">
          {copied ? t("copied", { id: copied }) : null}
        </p>
        <IconGallery
          className="max-h-96 overflow-y-auto pr-1"
          onPick={(id) => {
            void navigator.clipboard?.writeText(id).then(
              () => setCopied(id),
              () => setCopied(null),
            );
          }}
        />
      </div>
    </details>
  );
}
