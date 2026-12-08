import type { ReactNode } from "react";
import { cn } from "@/lib/utils";

/**
 * The one header layout for an item that shows an icon, a label and maybe a marker (ARCHITECTURE D97):
 * `[icon][label, wraps freely][marker]`. The icon and the marker each sit in their own column whose height is
 * one line of the label (`1lh`) and are centred in it, so they line up with the label's first line whether it
 * takes one, two or three lines, and the label never wraps under the icon. A column that is not given is not
 * drawn. Size and colour of the text come from the caller's classes, which `1lh` follows (text never scales, D59).
 */
export function ItemHeader({
  icon,
  marker,
  className,
  children,
}: {
  icon?: ReactNode;
  marker?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <span className={cn("flex items-start gap-1.5", className)}>
      {icon ? (
        <span data-slot="icon" className="flex h-[1lh] shrink-0 items-center">
          {icon}
        </span>
      ) : null}
      <span data-slot="label" className="min-w-0 flex-1 [overflow-wrap:anywhere]">
        {children}
      </span>
      {marker ? (
        <span data-slot="marker" className="flex h-[1lh] shrink-0 items-center">
          {marker}
        </span>
      ) : null}
    </span>
  );
}
