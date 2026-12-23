"use client";

import { ChevronLeft, ChevronRight, RotateCcw } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";

/** The Peel controls, above the stage and never over a band: previous, "Step n of m: <the top layer>", next. */
export function PeelBar({
  step,
  total,
  names,
  onChange,
  onRestart,
}: {
  step: number;
  total: number;
  names: string[];
  onChange: (step: number) => void;
  onRestart: () => void;
}) {
  const t = useTranslations("learn");
  return (
    <div role="group" aria-label={t("diagrams.levels")} className="flex flex-wrap items-center gap-2">
      <Button
        variant="secondary"
        size="sm"
        aria-label={t("diagrams.previousLevel")}
        disabled={step === 0}
        onClick={() => onChange(step - 1)}
      >
        <ChevronLeft aria-hidden />
      </Button>
      <p aria-live="polite" className="max-w-none min-w-0 flex-1 text-sm text-ink">
        {t("layers.peelStep", { current: step + 1, total, names: names.join(", ") })}
      </p>
      <Button
        variant="secondary"
        size="sm"
        aria-label={t("diagrams.nextLevel")}
        disabled={step >= total - 1}
        onClick={() => onChange(step + 1)}
      >
        <ChevronRight aria-hidden />
      </Button>
      <Button variant="secondary" size="sm" disabled={step === 0} onClick={onRestart}>
        <RotateCcw aria-hidden />
        {t("diagrams.restartLevels")}
      </Button>
    </div>
  );
}
