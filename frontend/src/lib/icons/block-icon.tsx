"use client";

import type { LucideIcon, LucideProps } from "lucide-react";
import { useEffect, useState, type ReactNode } from "react";
import { cn } from "@/lib/utils";

/*
 * One icon of the registry (backend/contracts/icons, D96), drawn by id. The map of Lucide icons is loaded
 * with import() the first time a block asks for an icon, so lessons without icons never download it.
 * Icons are decoration: always aria-hidden, next to text that says the same thing.
 */
type IconMap = Record<string, LucideIcon>;
let map: IconMap | undefined;
let loading: Promise<IconMap> | undefined;

function loadIcons(): Promise<IconMap> {
  loading ??= import("./lucide.generated").then((m) => (map = m.LUCIDE));
  return loading;
}

export function BlockIcon({
  id,
  className,
  fallback,
  ...props
}: Omit<LucideProps, "aria-hidden" | "ref"> & {
  id: string;
  /** Drawn until the map has loaded (and for an id that is not in it). Inside an SVG pass null. */
  fallback?: ReactNode;
}) {
  const [icons, setIcons] = useState(map);
  useEffect(() => {
    if (icons) return;
    // Always ask: another icon may have started the load after this one rendered, and the promise is shared.
    let live = true;
    void loadIcons().then((m) => live && setIcons(m));
    return () => {
      live = false;
    };
  }, [icons]);
  const Icon = icons?.[id];
  if (!Icon)
    return fallback === undefined ? <span aria-hidden className={cn("inline-block shrink-0", className)} /> : fallback;
  return <Icon aria-hidden focusable={false} data-icon={id} className={cn("shrink-0", className)} {...props} />;
}
