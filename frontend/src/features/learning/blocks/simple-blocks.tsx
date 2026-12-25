"use client";

import { BlockIcon } from "@/lib/icons/block-icon";
import { useTranslations } from "next-intl";
import { useState } from "react";
import { cn } from "@/lib/utils";
import { renderInline } from "../components/prose";
import type {
  Bitfield as BitfieldData,
  Comparison as ComparisonData,
  StepThrough as StepThroughData,
  Timeline as TimelineData,
  Tone,
} from "./schemas";
import { ItemHeader } from "./item-header";
import { columnLabel } from "./item-text";
import { StepFrame } from "./stepper";

/** Fill and border per tone, shared by bit fields and step-through parts. */
export const toneClass: Record<Tone, string> = {
  accent: "border-accent bg-accent-soft text-ink",
  attn: "border-attn bg-attn-soft text-ink",
  muted: "border-rule bg-paper-3 text-muted",
  plain: "border-rule-2 bg-paper text-ink",
};

function ColumnTitle({ column }: { column: string | { label: string; icon?: string } }) {
  const icon = typeof column !== "string" && column.icon ? column.icon : null;
  return <ItemHeader icon={icon ? <BlockIcon id={icon} className="size-4" /> : null}>{columnLabel(column)}</ItemHeader>;
}

/**
 * Each compared thing has its own kind colour (k1..k4, D110): its header is the kind's fill with the kind's ink
 * (4.5:1, kind-contrast.test.ts) under a 3 px edge in the kind's solid, and its value cells carry a faint tint of
 * the same fill (ink on it is tested in tension-contrast.test.ts). The header always keeps its name; colour only
 * helps trace a value to its thing.
 */
export const comparisonKind = (column: number) => `k${(column % 4) + 1}`;
export const COMPARISON_TINT = 22; // % of the kind fill mixed into the canvas
const kindTint = (column: number) =>
  `color-mix(in oklab, var(--kind-${comparisonKind(column)}-fill) ${COMPARISON_TINT}%, var(--color-paper-2))`;
const kindHead = (column: number) => {
  const k = comparisonKind(column);
  return {
    "data-kind": k,
    style: {
      background: `var(--kind-${k}-fill)`,
      color: `var(--kind-${k}-ink)`,
      borderTop: `3px solid var(--kind-${k})`,
    },
  };
};

/** A real table on wide screens; one card per compared thing on narrow ones. */
export function Comparison({ data }: { data: ComparisonData }) {
  return (
    <>
      <div className="hidden overflow-hidden rounded-control border border-rule @xl:block">
        <table className="w-full border-collapse text-left text-sm">
          <thead className="bg-paper-3">
            <tr>
              <td className="w-[22%] border-b border-rule p-3" />
              {data.columns.map((c, i) => (
                <th key={i} scope="col" className="border-b border-l border-rule p-3 font-title" {...kindHead(i)}>
                  <ColumnTitle column={c} />
                </th>
              ))}
            </tr>
          </thead>
          <tbody>
            {data.rows.map((row, r) => (
              <tr key={r} className="align-top [&:not(:last-child)>*]:border-b [&>*]:border-rule">
                <th scope="row" className="p-3 font-title text-muted">
                  {row.label}
                </th>
                {row.values.map((v, c) => (
                  <td
                    key={c}
                    data-kind={comparisonKind(c)}
                    className="border-l border-rule p-3 text-ink"
                    style={{ background: kindTint(c) }}
                  >
                    {renderInline(v)}
                  </td>
                ))}
              </tr>
            ))}
          </tbody>
        </table>
      </div>
      <ul className="flex flex-col gap-3 @xl:hidden">
        {data.columns.map((c, ci) => (
          <li key={ci} className="overflow-hidden rounded-control border border-rule bg-paper-2">
            <p className="px-4 py-2 font-title" {...kindHead(ci)}>
              <ColumnTitle column={c} />
            </p>
            <dl className="flex flex-col gap-2 p-4 text-sm">
              {data.rows.map((row, r) => (
                <div key={r} className="flex flex-col gap-0.5">
                  <dt>{row.label}</dt>
                  <dd className="text-ink">{renderInline(row.values[ci] ?? "")}</dd>
                </div>
              ))}
            </dl>
          </li>
        ))}
      </ul>
    </>
  );
}

export function Timeline({ data }: { data: TimelineData }) {
  return (
    // One grid on the list so every "when" shares a column (capped at 9rem, longer text wraps); rows use
    // display:contents and the rail's bottom padding sits on the detail cell so the line stays unbroken.
    <ol data-testid="timeline" className="grid grid-cols-1 @md:grid-cols-[fit-content(9rem)_1fr] @md:gap-x-4">
      {data.events.map((e, i) => (
        <li key={i} className="contents">
          <span className="measured pt-0.5 text-sm text-muted @md:text-right">{e.when}</span>
          <div className="relative flex flex-col gap-1 border-l border-rule-2 pb-5 pl-5 in-[li:last-child]:pb-0">
            <span
              aria-hidden
              className="absolute top-1.5 -left-[5px] size-[9px] rounded-full border border-accent bg-paper"
            />
            <ItemHeader
              className="font-title text-ink"
              icon={e.icon ? <BlockIcon id={e.icon} className="size-4 text-muted" /> : null}
            >
              {e.title}
            </ItemHeader>
            {e.detail ? <span className="max-w-measure text-sm text-ink-2">{renderInline(e.detail)}</span> : null}
          </div>
        </li>
      ))}
    </ol>
  );
}

/** Bits grouped into labelled fields; fields wrap as whole units on narrow screens. */
export function Bitfield({ data }: { data: BitfieldData }) {
  const t = useTranslations("learn.blocks");
  return (
    <div className="flex flex-col gap-5">
      {data.rows.map((row, r) => (
        <figure key={r} className="flex flex-col gap-2">
          <figcaption className="measured text-sm text-ink">{row.label}</figcaption>
          <div className="flex flex-wrap gap-x-2 gap-y-3">
            {row.fields.map((f, i) => (
              <div key={i} className="flex min-w-0 flex-col gap-1">
                <div
                  className="flex flex-wrap gap-y-1"
                  role="img"
                  aria-label={t("bitsAlt", { label: f.label, bits: f.bits, value: parseInt(f.bits, 2) })}
                >
                  {(f.bits.match(/.{1,8}/g) ?? []).map((byte, byteIndex, bytes) => (
                    <span key={byteIndex} data-slot="byte" className={cn("flex", byteIndex > 0 && "-ml-px")}>
                      {byte.split("").map((bit, bitIndex) => (
                        <span
                          key={bitIndex}
                          aria-hidden
                          className={cn(
                            "measured flex h-7 w-[1.15rem] items-center justify-center border-y border-r text-sm first:border-l",
                            byteIndex === 0 && "first:rounded-l-chip",
                            byteIndex === bytes.length - 1 && "last:rounded-r-chip",
                            toneClass[f.tone ?? "plain"],
                            bit === "0" && "opacity-75",
                          )}
                        >
                          {bit}
                        </span>
                      ))}
                    </span>
                  ))}
                </div>
                <span className="text-xs text-muted">
                  {f.label}
                  {data.show_decimal ? <span className="measured text-ink"> = {parseInt(f.bits, 2)}</span> : null}
                </span>
              </div>
            ))}
          </div>
        </figure>
      ))}
    </div>
  );
}

/** A walkthrough: each step's parts and values; values that changed since the last step are marked. */
export function StepThrough({ data }: { data: StepThroughData }) {
  const t = useTranslations("learn.blocks");
  const [current, setCurrent] = useState(0);
  const step = data.steps[Math.min(current, data.steps.length - 1)];
  const previous = current > 0 ? new Map((data.steps[current - 1].state ?? []).map((s) => [s.label, s.value])) : null;

  return (
    <StepFrame current={current} total={data.steps.length} onChange={setCurrent}>
      <div
        className="flex flex-col gap-4 rounded-control border border-rule bg-paper-3 p-5 @max-xl:px-10"
        aria-live="polite"
      >
        <h3 className="text-[length:var(--text-lg)] font-title">{step.title}</h3>
        {step.parts?.length ? (
          <ol className="flex flex-wrap gap-1" aria-label={t("parts")}>
            {step.parts.map((p, i) => (
              <li
                key={i}
                className={cn("measured rounded-chip border px-2.5 py-1.5 text-sm", toneClass[p.tone ?? "plain"])}
              >
                {p.label}
              </li>
            ))}
          </ol>
        ) : null}
        <p className="text-ink-2">{renderInline(step.text)}</p>
        {step.state?.length ? (
          <dl className="grid gap-x-6 gap-y-1.5 text-sm @xl:grid-cols-2">
            {step.state.map((s, i) => {
              const changed = previous !== null && previous.get(s.label) !== s.value;
              return (
                <div key={i} className="flex items-baseline gap-2">
                  <dt>{s.label}</dt>
                  <dd
                    className={cn(
                      "measured min-w-0 [overflow-wrap:anywhere]",
                      changed ? "rounded-chip bg-accent-soft px-1 text-ink" : "text-ink",
                    )}
                  >
                    {s.value}
                    {changed ? <span className="sr-only"> ({t("changed")})</span> : null}
                  </dd>
                </div>
              );
            })}
          </dl>
        ) : null}
      </div>
    </StepFrame>
  );
}
