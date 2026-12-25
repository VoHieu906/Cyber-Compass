"use client";

import { useTranslations } from "next-intl";
import dynamic from "next/dynamic";
import type { ReactNode } from "react";
import type { Datum } from "@/lib/charts/chart-parts";
import { BlockIcon } from "@/lib/icons/block-icon";
import { cn } from "@/lib/utils";
import type { ShellStage, ShellTable } from "../types";

// Most outputs are text or a table, so the charts load with the first one that is drawn.
const ChartLoading = () => <div className="h-[132px] rounded-control bg-paper motion-safe:animate-pulse" />;
const ColumnChart = dynamic(() => import("@/lib/charts/column-chart").then((module) => module.ColumnChart), {
  loading: ChartLoading,
});
const LineChart = dynamic(() => import("@/lib/charts/line-chart").then((module) => module.LineChart), {
  loading: ChartLoading,
});

/** Words tools print for a condition. The word itself is always shown; the tone and icon repeat it. */
const GOOD = /^(active|running|up|ok|ready|healthy|available|completed|succeeded|enabled|established|listen|bound|true|allow)$/i;
const BAD =
  /^(failed|down|error|crashloopbackoff|imagepullbackoff|errimagepull|createcontainerconfigerror|oomkilled|evicted|unhealthy|false|deny|deny\(\d+\)|unreachable|100%)$/i;
const WAIT = /^(pending|inactive|dead|activating|containercreating|terminating|unknown|disabled|reloading|progressing|preview)$/i;

/** The same output as a table or a chart. The raw text stays one button away and is what the learner copies from. */
export function OutputVisual({ table }: { table: ShellTable }) {
  const t = useTranslations("labs.shell");
  const charts = table.as === "chart" ? chartsOf(table) : null;
  if (!charts) return <OutputTable table={table} />;
  const isTime = table.rows.every((row) => /\d{1,2}:\d{2}/.test(row[0]));
  const Chart = isTime ? LineChart : ColumnChart;
  return (
    <div className="flex flex-col gap-3 py-1 font-sans">
      <div className={cn("grid gap-x-6 gap-y-3", charts.length > 1 && "xl:grid-cols-2")}>
        {charts.map(({ column, data }) => (
          <figure key={column} className="min-w-0">
            <figcaption className="text-xs font-medium text-ink">
              {t("chartOf", { column, by: table.columns[0] })}
              {table.unit ? ` (${table.unit})` : ""}
            </figcaption>
            <Chart label={`${column}, ${table.columns[0]}`} data={data} formatTick={shortNumber} height={132} />
          </figure>
        ))}
      </div>
      <details suppressHydrationWarning className="text-sm">
        <summary className="w-fit text-ink underline decoration-rule-2 underline-offset-4">{t("chartTable")}</summary>
        <OutputTable table={table} />
      </details>
    </div>
  );
}

function OutputTable({ table }: { table: ShellTable }) {
  return (
    <div className="max-w-full overflow-x-auto py-1">
      <table className="border-collapse text-left font-sans text-[0.8125rem]">
        <thead>
          <tr className="border-b border-rule-2">
            {table.columns.map((column) => (
              <th key={column} scope="col" className="py-1 pr-5 text-xs font-medium whitespace-nowrap text-muted">
                {column}
              </th>
            ))}
          </tr>
        </thead>
        <tbody>
          {table.rows.map((row, rowIndex) => (
            <tr key={rowIndex} className="border-b border-rule last:border-0">
              {row.map((cell, index) => (
                <td key={index} className="py-1 pr-5 align-top text-ink">
                  <Cell text={cell} />
                </td>
              ))}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function Cell({ text }: { text: string }) {
  const look = GOOD.test(text)
    ? { icon: "check", tone: "border-ok bg-ok-soft", mark: "text-ok" }
    : BAD.test(text)
      ? { icon: "failed", tone: "border-bad bg-bad-soft", mark: "text-bad" }
      : WAIT.test(text)
        ? { icon: "time", tone: "border-attn bg-attn-soft", mark: "text-attn" }
        : null;
  if (!look) return <span className="font-mono [overflow-wrap:anywhere]">{text}</span>;
  return (
    <span className={cn("inline-flex items-center gap-1 rounded-chip border px-1.5 font-mono", look.tone)}>
      <BlockIcon id={look.icon} className={cn("size-3", look.mark)} />
      {text}
    </span>
  );
}

const numberIn = (text: string) => parseFloat(text.replace(/,/g, ""));
const shortNumber = (value: number) =>
  Intl.NumberFormat("en", { notation: value >= 10_000 ? "compact" : "standard", maximumFractionDigits: 1 }).format(value);

/** One series per numeric column, or nothing when a cell is not a number (the table is shown instead). */
function chartsOf(table: ShellTable): { column: string; data: Datum[] }[] | null {
  const charts = table.columns.slice(1).map((column, index) => ({
    column,
    data: table.rows.map((row, rowIndex) => ({
      key: String(rowIndex),
      label: row[0],
      detail: row[0],
      value: numberIn(row[index + 1]),
      display: row[index + 1],
    })),
  }));
  return charts.every((chart) => chart.data.every((point) => Number.isFinite(point.value))) ? charts : null;
}

/** What each part of a pipe received and passed on. */
export function PipeStages({ stages }: { stages: ShellStage[] }) {
  const t = useTranslations("labs.shell.pipe");
  return (
    <details suppressHydrationWarning className="py-0.5 font-sans text-sm">
      <summary className="w-fit text-xs text-ink underline decoration-rule-2 underline-offset-4">
        {t("title", { count: stages.length })}
      </summary>
      <ol className="flex flex-wrap items-stretch gap-2 py-2">
        {stages.map((stage, index) => (
          <li key={index} className="flex min-w-0 items-center gap-2">
            {index > 0 ? <BlockIcon id="arrow-right" className="size-4 text-muted" /> : null}
            <div className="flex h-full max-w-72 min-w-0 flex-col gap-1 rounded-control border border-rule-2 bg-paper-2 px-2.5 py-1.5">
              <code className="text-xs [overflow-wrap:anywhere] text-ink">{stage.command}</code>
              <Lines>
                {stage.received === null
                  ? t("first", { passed: stage.passed })
                  : t("counts", { received: stage.received, passed: stage.passed })}
              </Lines>
              {stage.preview ? (
                <pre className="max-h-16 overflow-hidden text-[11px] leading-snug whitespace-pre-wrap text-muted [overflow-wrap:anywhere]">
                  {stage.preview.trimEnd()}
                </pre>
              ) : null}
            </div>
          </li>
        ))}
      </ol>
    </details>
  );
}

const Lines = ({ children }: { children: ReactNode }) => <span className="text-xs text-ink-2">{children}</span>;
