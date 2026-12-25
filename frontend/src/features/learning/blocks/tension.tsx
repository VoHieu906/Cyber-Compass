"use client";

import { motion } from "motion/react";
import { useTranslations } from "next-intl";
import { useState, type KeyboardEvent, type PointerEvent } from "react";
import { useWidth } from "@/lib/charts/use-width";
import { useMediaQuery } from "@/lib/use-media-query";
import { cn } from "@/lib/utils";
import { renderInline } from "../components/prose";
import type { Tension as TensionData } from "./schemas";
import { TextVersion } from "./text-version";

/*
 * A trade-off between two sides (ARCHITECTURE D93). A slider moves through 2 to 7 named settings and a
 * beam tilts toward the side the setting favours; only the beam rotates, every label stays HTML at full
 * size (D23, D27). The slider is a real ARIA slider whose value text is the setting's label, the panel
 * under it is a polite live region, and a text version and a print list carry every setting. With reduced
 * motion nothing animates and the end state is the same.
 */

const MAX_TILT = 10; // degrees at position 0 or 100
const MAX_BEAM = 560; // px
const SIDE_PAD = 40; // px each side of the track, room for the end labels to centre on their stops
const MIN_STOP_GAP = 48; // px between stops; closer than this the stop labels give way to the slider's own value
const SPRING = { type: "spring", stiffness: 140, damping: 16 } as const;
const FOCUS_RING = "focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-focus";

/**
 * The track (D110, the one gradient in the design system): side A's hue through a neutral centre to side B's, one
 * continuous blend in OKLab. Stops, the thumb and the recommended mark sit on a paper halo, so each keeps 4.5:1
 * against what is right around it wherever it lands on the gradient.
 */
export const TENSION_GRADIENT =
  "linear-gradient(in oklab to right, var(--tension-a), var(--tension-mid), var(--tension-b))";
const HALO = "ring-2 ring-paper";
const SIDE_HUE = { left: "var(--tension-a)", right: "var(--tension-b)" } as const;
export const FAVOURED_TINT = 9; // % of the side's hue behind the favoured side (its text is tested at 4.5:1)

export const tiltOf = (position: number) => Math.round(((position - 50) / 50) * MAX_TILT * 100) / 100;

export function Tension({ data }: { data: TensionData }) {
  const t = useTranslations("learn.tension");
  const reduce = useMediaQuery("(prefers-reduced-motion: reduce)");
  const [ref, width] = useWidth<HTMLDivElement>();
  const { settings } = data;
  const last = settings.length - 1;
  const [index, setIndex] = useState(() =>
    Math.max(
      0,
      settings.findIndex((s) => s.id === data.initial),
    ),
  );
  const current = settings[index];
  const recommended = data.recommended ? settings.find((s) => s.id === data.recommended!.setting) : undefined;
  const gap = width > 0 ? (width - SIDE_PAD * 2) / last : Infinity;
  const compact = gap < MIN_STOP_GAP;
  const labelW = Math.min(96, gap - 4);
  const tilt = tiltOf(current.position);
  const select = (i: number) => setIndex(Math.min(last, Math.max(0, i)));

  const beamLen = Math.min(width - 32, MAX_BEAM);
  const stageH = Math.ceil(beamLen * Math.sin((MAX_TILT * Math.PI) / 180)) + 48;

  function onKeyDown(e: KeyboardEvent) {
    const to: Record<string, number> = {
      ArrowRight: index + 1,
      ArrowUp: index + 1,
      PageUp: index + 1,
      ArrowLeft: index - 1,
      ArrowDown: index - 1,
      PageDown: index - 1,
      Home: 0,
      End: last,
    };
    if (!(e.key in to)) return;
    e.preventDefault();
    select(to[e.key]);
  }
  function fromPointer(e: PointerEvent<HTMLDivElement>) {
    const box = e.currentTarget.getBoundingClientRect();
    if (box.width > 0) select(Math.round(((e.clientX - box.left) / box.width) * last));
  }

  const favoured = current.position < 50 ? "left" : current.position > 50 ? "right" : "";
  const side = (key: "left" | "right") => (
    <div
      data-favoured={favoured === key ? "true" : undefined}
      data-side={key}
      className={cn(
        "flex min-w-0 flex-col gap-1 rounded-control border border-t-4 bg-paper-2 p-3",
        favoured !== key && "border-rule",
        key === "right" && "text-right",
      )}
      style={
        favoured === key
          ? {
              borderColor: SIDE_HUE[key],
              background: `color-mix(in oklab, ${SIDE_HUE[key]} ${FAVOURED_TINT}%, var(--color-paper-2))`,
            }
          : { borderTopColor: SIDE_HUE[key] }
      }
    >
      <p className="font-title [overflow-wrap:anywhere] text-ink">{data[key].label}</p>
      {data[key].description ? (
        <p className="text-sm [overflow-wrap:anywhere] text-ink-2">{renderInline(data[key].description!)}</p>
      ) : null}
    </div>
  );
  const effects = (s: (typeof settings)[number]) => [
    { key: "left" as const, text: s.left_effect },
    { key: "right" as const, text: s.right_effect },
  ];

  const beamStyle = { width: beamLen, left: (width - beamLen) / 2, top: stageH / 2 - 24 };
  const beamClass = "absolute h-3 rounded-full bg-ink-2";
  const caps = (
    <>
      <span aria-hidden className="absolute -top-1.5 -left-1 size-6 rounded-full border-2 border-ink-2 bg-paper" />
      <span aria-hidden className="absolute -top-1.5 -right-1 size-6 rounded-full border-2 border-ink-2 bg-paper" />
    </>
  );

  return (
    <div
      ref={ref}
      data-testid="tension"
      data-motion={reduce ? "off" : "on"}
      data-compact={compact ? "true" : undefined}
      className="@container flex flex-col gap-3"
    >
      <div className="grid grid-cols-2 gap-3">
        {side("left")}
        {side("right")}
      </div>

      {width > 0 ? (
        <div aria-hidden className="relative" style={{ height: stageH }}>
          {reduce ? (
            <div
              data-testid="tension-beam"
              data-tilt={tilt}
              className={beamClass}
              style={{ ...beamStyle, transform: `rotate(${tilt}deg)` }}
            >
              {caps}
            </div>
          ) : (
            <motion.div
              data-testid="tension-beam"
              data-tilt={tilt}
              className={beamClass}
              style={beamStyle}
              initial={false}
              animate={{ rotate: tilt }}
              transition={SPRING}
            >
              {caps}
            </motion.div>
          )}
          <span
            className="absolute w-8 bg-rule-2 [clip-path:polygon(50%_0,100%_100%,0_100%)]"
            style={{ left: width / 2 - 16, top: stageH / 2 - 14, height: 38 }}
          />
        </div>
      ) : (
        <div className="h-32" />
      )}

      <div
        role="group"
        aria-label={t("label", { left: data.left.label, right: data.right.label })}
        className="flex flex-col gap-2"
      >
        <div className={compact ? "pb-2" : undefined} style={{ paddingInline: SIDE_PAD }}>
          <div
            data-testid="tension-track"
            onPointerDown={(e) => {
              e.currentTarget.setPointerCapture?.(e.pointerId);
              fromPointer(e);
              e.currentTarget.querySelector<HTMLElement>("[role=slider]")?.focus();
            }}
            onPointerMove={(e) => {
              if (e.buttons === 1) fromPointer(e);
            }}
            className="relative h-8 cursor-pointer touch-none select-none"
          >
            <div
              aria-hidden
              data-testid="tension-gradient"
              className="absolute inset-x-0 top-1/2 h-2 -translate-y-1/2 rounded-full"
              // The plain colour shows where a browser cannot interpolate in OKLab and drops the gradient.
              style={{ backgroundColor: "var(--color-rule-2)", backgroundImage: TENSION_GRADIENT }}
            />
            {settings.map((s, i) => (
              <div
                key={s.id}
                data-testid={`tension-stop-${s.id}`}
                aria-hidden
                onClick={() => select(i)}
                className="absolute top-1/2 -translate-x-1/2 -translate-y-1/2 cursor-pointer"
                style={{ left: `${(i / last) * 100}%` }}
              >
                <span className={cn("block size-2.5 rounded-full", HALO, i === index ? "bg-accent" : "bg-ink-2")} />
                {s.id === recommended?.id ? (
                  <span
                    data-testid="tension-recommended-mark"
                    className={cn("absolute -top-4 left-1/2 size-2.5 -translate-x-1/2 rotate-45 bg-accent", HALO)}
                  />
                ) : null}
                {!compact ? (
                  <span
                    data-testid={`tension-stop-label-${s.id}`}
                    style={{ width: Number.isFinite(labelW) ? labelW : 80 }}
                    className={cn(
                      "absolute top-5 left-1/2 -translate-x-1/2 text-center text-xs leading-tight [overflow-wrap:anywhere]",
                      i === index ? "font-title text-ink" : "text-muted",
                    )}
                  >
                    {s.label}
                  </span>
                ) : null}
              </div>
            ))}
            <div
              role="slider"
              tabIndex={0}
              aria-label={t("slider")}
              aria-orientation="horizontal"
              aria-valuemin={0}
              aria-valuemax={last}
              aria-valuenow={index}
              aria-valuetext={current.label}
              onKeyDown={onKeyDown}
              className={cn(
                "absolute top-1/2 size-6 -translate-x-1/2 -translate-y-1/2 rounded-full border-2 border-accent bg-paper shadow-sm",
                HALO,
                !reduce && "transition-[left] duration-200",
                FOCUS_RING,
              )}
              style={{ left: `${(index / last) * 100}%` }}
            />
          </div>
          {!compact ? (
            // The stop labels are absolute: these unseen copies, one on the other, are as tall as the tallest of them.
            <div aria-hidden data-testid="tension-label-room" className="invisible grid min-h-8 justify-items-center">
              {settings.map((s) => (
                <span
                  key={s.id}
                  data-label={s.label}
                  style={{ width: Number.isFinite(labelW) ? labelW : 80 }}
                  className="col-start-1 row-start-1 text-center text-xs leading-tight font-title [overflow-wrap:anywhere] before:content-[attr(data-label)]"
                />
              ))}
            </div>
          ) : null}
        </div>
        {recommended ? (
          <p data-testid="tension-recommended-legend" className="text-sm text-muted">
            {t("recommended", { label: recommended.label })}
          </p>
        ) : null}
      </div>

      <div
        data-testid="tension-panel"
        aria-live="polite"
        className="flex flex-col gap-2 rounded-control border border-rule bg-paper-2 p-3 text-sm print:hidden"
      >
        <p className="font-title text-ink">{current.label}</p>
        <p className="text-ink-2">{renderInline(current.text)}</p>
        {effects(current).some((e) => e.text) ? (
          <div className="grid gap-2 @md:grid-cols-2">
            {effects(current).map((e) =>
              e.text ? (
                <p key={e.key} className="text-ink-2">
                  <span className="block font-title text-ink">{data[e.key].label}</span>
                  {e.text}
                </p>
              ) : null,
            )}
          </div>
        ) : null}
        {recommended?.id === current.id && data.recommended?.note ? (
          <p className="text-ink-2">
            <span className="mr-1 font-title text-ink">{t("recommendedHere")}</span>
            {data.recommended.note}
          </p>
        ) : null}
      </div>

      <TextVersion testId="tension-text">
        <p>{t("sides", { left: data.left.label, right: data.right.label })}</p>
        <ol className="mt-2 flex list-decimal flex-col gap-2 pl-5">
          {settings.map((s) => (
            <li key={s.id}>
              <span className="text-ink">{s.label}</span>: {renderInline(s.text)}
              {effects(s).map((e) =>
                e.text ? (
                  <span key={e.key} className="block">
                    {data[e.key].label}: {e.text}
                  </span>
                ) : null,
              )}
              {s.id === recommended?.id ? (
                <span className="block">
                  {t("recommendedHere")} {data.recommended?.note ?? ""}
                </span>
              ) : null}
            </li>
          ))}
        </ol>
      </TextVersion>

      <ol data-testid="tension-print" className="hidden list-decimal flex-col gap-2 pl-5 text-sm print:flex">
        {settings.map((s) => (
          <li key={s.id}>
            <span className="font-title">{s.label}</span>: {renderInline(s.text)}
            {effects(s).map((e) =>
              e.text ? (
                <span key={e.key} className="block">
                  {data[e.key].label}: {e.text}
                </span>
              ) : null,
            )}
          </li>
        ))}
      </ol>
    </div>
  );
}
