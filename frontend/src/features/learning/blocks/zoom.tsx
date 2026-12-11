"use client";

import { BlockIcon } from "@/lib/icons/block-icon";
import { ChevronDown, ChevronRight, ZoomIn } from "lucide-react";
import { motion } from "motion/react";
import { useTranslations } from "next-intl";
import { useEffect, useId, useRef, useState, type ReactNode } from "react";
import { useMediaQuery } from "@/lib/use-media-query";
import { cn } from "@/lib/utils";
import { renderInline } from "../components/prose";
import type { Zoom as ZoomData } from "./schemas";
import { ItemHeader } from "./item-header";
import { toneClass } from "./simple-blocks";
import { StepFrame } from "./stepper";
import { TextVersion } from "./text-version";

/*
 * The same pattern at smaller and smaller scales (ARCHITECTURE D91). Level n is a small diagram; its
 * `focus` item is the zoom target. Zooming grows that item's own box to the full width and shows the next
 * level inside it, while the item's siblings shrink into a strip of chips above (layout A): one layout at
 * every width, and text never scales. The grow and shrink is Motion's shared layout (`layoutId` on the item
 * at its level and again on the box it becomes); with reduced motion nothing animates and the end state is
 * the same. A text version and a print version list every level.
 */

type Level = ZoomData["levels"][number];
type Item = Level["items"][number];

const FOCUS_RING = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus";
const SPRING = { duration: 0.38, ease: [0.22, 1, 0.36, 1] as const };

/** A box that, unless motion is reduced, shares its layout with the box of the same id elsewhere in the block. */
function Shared({
  layoutId,
  reduce,
  className,
  testId,
  children,
}: {
  layoutId: string;
  reduce: boolean;
  className?: string;
  testId?: string;
  children: ReactNode;
}) {
  if (reduce)
    return (
      <div data-testid={testId} className={className}>
        {children}
      </div>
    );
  return (
    <motion.div data-testid={testId} layout layoutId={layoutId} transition={SPRING} className={className}>
      {children}
    </motion.div>
  );
}

/** The marker at the item's corner says what a click does: `zoom` goes in a level, `detail` opens a line below (turned up while open). */
function ItemFace({ item, marker, open }: { item: Item; marker?: "zoom" | "detail"; open?: boolean }) {
  return (
    <>
      <ItemHeader
        className="font-title"
        icon={item.icon ? <BlockIcon id={item.icon} className="size-4 text-muted" /> : null}
        marker={
          marker === "zoom" ? (
            <ZoomIn aria-hidden className="size-4 text-accent" />
          ) : marker === "detail" ? (
            <ChevronDown
              aria-hidden
              data-testid="detail-marker"
              className={cn("size-4 text-accent", open && "rotate-180")}
            />
          ) : null
        }
      >
        {item.label}
      </ItemHeader>
      {item.note ? <span className="block text-sm text-muted tabular-nums">{item.note}</span> : null}
    </>
  );
}

function Grid({ children }: { children: ReactNode }) {
  return <ul className="grid grid-cols-[repeat(auto-fit,minmax(9rem,1fr))] gap-2">{children}</ul>;
}

function SameAsAbove({ text }: { text: string }) {
  const t = useTranslations("learn.zoom");
  return (
    // No fill and no side bar, so it reads on every parent tone: a hairline, the label in ink-2, the sentence in ink.
    <div data-testid="same-as-above" className="flex flex-col gap-0.5 border-t border-ink-2/30 pt-2">
      <ItemHeader
        className="text-sm font-title text-ink-2"
        icon={<BlockIcon id="repeat" className="size-3.5 text-accent" />}
      >
        {t("sameAsAbove")}
      </ItemHeader>
      <p className="text-ink">{renderInline(text)}</p>
    </div>
  );
}

export function Zoom({ data }: { data: ZoomData }) {
  const t = useTranslations("learn.zoom");
  const uid = useId();
  const reduce = useMediaQuery("(prefers-reduced-motion: reduce)");
  const [depth, setDepth] = useState(0);
  const [selected, setSelected] = useState<string | null>(null);
  const heading = useRef<HTMLHeadingElement>(null);
  const moveFocus = useRef(false);
  const levels = data.levels;
  const level = levels[depth];
  const parent = depth > 0 ? levels[depth - 1] : null;
  const zoomed = parent?.items.find((i) => i.id === parent.focus) ?? null;
  const id = (levelIndex: number, itemId: string) => `${uid}-${levelIndex}-${itemId}`;

  // Arrow buttons keep focus where it is; zooming from an item, chip or breadcrumb moves it to the new level's title.
  useEffect(() => {
    if (!moveFocus.current) return;
    moveFocus.current = false;
    heading.current?.focus({ preventScroll: true });
  }, [depth]);

  function go(to: number, focusTitle = false) {
    moveFocus.current = focusTitle;
    setSelected(null);
    setDepth(Math.max(0, Math.min(levels.length - 1, to)));
  }

  const detail = level.items.find((i) => i.id === selected && i.detail);
  const hasDetail = level.items.some((i) => i.detail && i.id !== level.focus);
  const body = (
    <>
      <h3
        ref={heading}
        tabIndex={-1}
        className="font-title text-[length:var(--text-lg)] outline-none focus-visible:outline-2 focus-visible:outline-focus"
      >
        {level.title}
      </h3>
      {level.caption ? <p className="text-ink-2">{renderInline(level.caption)}</p> : null}
      {level.same_as_above ? <SameAsAbove text={level.same_as_above} /> : null}
      <Grid>
        {level.items.map((item) => {
          const isFocus = item.id === level.focus;
          const box = cn("block h-full w-full rounded-control border p-3 text-left", toneClass[item.tone ?? "plain"]);
          return (
            <li key={item.id} className="min-w-0">
              <Shared layoutId={id(depth, item.id)} reduce={reduce} className="h-full">
                {isFocus ? (
                  <button
                    type="button"
                    aria-label={t("zoomInto", { label: item.label })}
                    onClick={() => go(depth + 1, true)}
                    className={cn(box, FOCUS_RING, "ring-1 ring-accent hover:ring-2")}
                  >
                    <ItemFace item={item} marker="zoom" />
                  </button>
                ) : item.detail ? (
                  <button
                    type="button"
                    aria-expanded={selected === item.id}
                    onClick={() => setSelected(selected === item.id ? null : item.id)}
                    className={cn(
                      box,
                      FOCUS_RING,
                      "hover:border-accent",
                      selected === item.id && "border-accent bg-accent-soft",
                    )}
                  >
                    <ItemFace item={item} marker="detail" open={selected === item.id} />
                  </button>
                ) : (
                  <div className={box}>
                    <ItemFace item={item} />
                  </div>
                )}
              </Shared>
            </li>
          );
        })}
      </Grid>
      {hasDetail ? (
        <p className="text-sm text-muted">
          {t.rich("detailHint", {
            icon: () => <ChevronDown aria-hidden className="inline size-4 align-text-bottom text-accent" />,
          })}
        </p>
      ) : null}
      <div aria-live="polite" className={cn("text-sm text-ink-2", !detail && "sr-only")}>
        {detail?.detail ? (
          <p>
            <span className="mr-2 font-title text-ink">{detail.label}</span>
            {renderInline(detail.detail)}
          </p>
        ) : null}
      </div>
    </>
  );

  return (
    <div data-testid="zoom" data-motion={reduce ? "off" : "on"} className="@container flex flex-col gap-3">
      <div className="print:hidden">
        <StepFrame current={depth} total={levels.length} onChange={(n) => go(n)} unit="level">
          <div className="flex flex-col gap-3 @max-xl:px-9">
            {depth > 0 ? (
              <nav aria-label={t("breadcrumb")}>
                <ol className="flex flex-wrap items-center gap-x-1 gap-y-0.5 text-sm">
                  {levels.slice(0, depth + 1).map((l, i) => (
                    <li key={i} className="flex items-center gap-1">
                      {i > 0 ? <ChevronRight aria-hidden className="size-3.5 text-muted" /> : null}
                      {i === depth ? (
                        <span aria-current="step" className="font-title text-ink">
                          {l.title}
                        </span>
                      ) : (
                        <button
                          type="button"
                          onClick={() => go(i, true)}
                          className={cn("rounded-control text-accent underline-offset-2 hover:underline", FOCUS_RING)}
                        >
                          {l.title}
                        </button>
                      )}
                    </li>
                  ))}
                </ol>
              </nav>
            ) : null}
            <div data-testid="zoom-live" className="flex flex-col gap-3 print:hidden">
              {parent && zoomed ? (
                <>
                  <div role="group" aria-label={t("outer")} className="flex flex-wrap gap-1.5">
                    {parent.items
                      .filter((i) => i.id !== zoomed.id)
                      .map((i) => (
                        <Shared key={i.id} layoutId={id(depth - 1, i.id)} reduce={reduce}>
                          <button
                            type="button"
                            aria-label={t("zoomOutTo", { label: i.label, title: parent.title })}
                            onClick={() => go(depth - 1, true)}
                            className={cn(
                              "rounded-chip border px-2 py-1 text-sm hover:border-accent",
                              toneClass[i.tone ?? "plain"],
                              FOCUS_RING,
                            )}
                          >
                            {i.label}
                          </button>
                        </Shared>
                      ))}
                  </div>
                  <Shared
                    layoutId={id(depth - 1, zoomed.id)}
                    reduce={reduce}
                    testId="zoom-frame"
                    className={cn("rounded-control border p-3 @xl:p-4", toneClass[zoomed.tone ?? "plain"])}
                  >
                    <div className="flex flex-col gap-3">
                      <div className="flex flex-col gap-1">
                        <p className="flex flex-wrap items-baseline gap-x-2">
                          <ItemHeader
                            className="font-title text-ink"
                            icon={zoomed.icon ? <BlockIcon id={zoomed.icon} className="size-4 text-muted" /> : null}
                          >
                            {zoomed.label}
                          </ItemHeader>
                          {zoomed.note ? <span className="text-sm text-muted tabular-nums">{zoomed.note}</span> : null}
                        </p>
                        {zoomed.detail ? <p className="text-sm text-ink-2">{renderInline(zoomed.detail)}</p> : null}
                      </div>
                      {reduce ? (
                        <div className="flex flex-col gap-3">{body}</div>
                      ) : (
                        <motion.div
                          key={depth}
                          initial={{ opacity: 0 }}
                          animate={{ opacity: 1 }}
                          transition={{ delay: 0.16, duration: 0.25 }}
                          className="flex flex-col gap-3"
                        >
                          {body}
                        </motion.div>
                      )}
                    </div>
                  </Shared>
                </>
              ) : (
                body
              )}
            </div>
          </div>
        </StepFrame>
      </div>

      <TextVersion testId="zoom-text">
        <ol className="flex list-decimal flex-col gap-3 pl-5">
          {levels.map((l, i) => (
            <li key={i}>
              <span className="font-title text-ink">{l.title}</span>
              {l.caption ? <span className="block">{l.caption}</span> : null}
              {l.same_as_above ? (
                <p>
                  <strong className="font-title">{t("sameAsAbove")}:</strong> {l.same_as_above}
                </p>
              ) : null}
              <ul className="mt-1 flex list-disc flex-col gap-0.5 pl-5">
                {l.items.map((item) => (
                  <li key={item.id}>
                    <span className="text-ink">{item.label}</span>
                    {item.note ? <span className="text-muted"> ({item.note})</span> : null}
                    {item.detail ? <span>: {item.detail}</span> : null}
                  </li>
                ))}
              </ul>
              {l.focus ? (
                <p className="mt-1">{t("target", { label: l.items.find((x) => x.id === l.focus)?.label ?? "" })}</p>
              ) : null}
            </li>
          ))}
        </ol>
      </TextVersion>

      <div data-testid="zoom-print" className="hidden flex-col gap-6 print:flex">
        {levels.map((l, i) => (
          <section key={i} className="flex break-inside-avoid flex-col gap-2">
            <p className="text-xs font-title tracking-wide text-muted uppercase">{t("level", { n: i + 1 })}</p>
            <h3 className="font-title text-[length:var(--text-lg)]">{l.title}</h3>
            {l.caption ? <p>{renderInline(l.caption)}</p> : null}
            {l.same_as_above ? <SameAsAbove text={l.same_as_above} /> : null}
            <Grid>
              {l.items.map((item) => (
                <li key={item.id} className={cn("rounded-control border p-3", toneClass[item.tone ?? "plain"])}>
                  <ItemFace item={item} marker={item.id === l.focus ? "zoom" : undefined} />
                  {item.detail ? <span className="mt-1 block text-sm">{renderInline(item.detail)}</span> : null}
                </li>
              ))}
            </Grid>
            {l.focus ? (
              <p className="text-sm">{t("target", { label: l.items.find((x) => x.id === l.focus)?.label ?? "" })}</p>
            ) : null}
          </section>
        ))}
      </div>
    </div>
  );
}
