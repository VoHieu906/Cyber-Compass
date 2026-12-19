"use client";

import { AlertTriangle } from "lucide-react";
import { useTranslations } from "next-intl";
import { Component, type ErrorInfo, type ReactNode } from "react";

/**
 * The placeholder for a block that cannot be shown (F20, D105): a section the server marks `broken`, a payload the
 * client's contract refuses, or a block that throws while rendering. One sentence for the reader; the issues are
 * admin detail and only the editor shows them.
 */
export function BrokenBlock() {
  const t = useTranslations("learn");
  return (
    <div
      role="note"
      data-testid="broken-block"
      className="flex items-start gap-2.5 rounded-control border border-dashed border-attn bg-attn-soft p-4 text-sm text-ink"
    >
      <AlertTriangle aria-hidden className="mt-0.5 size-4 shrink-0 text-attn" />
      <p>{t("brokenBlock")}</p>
    </div>
  );
}

/** Catches a render error inside one block so the rest of the page stays; `resetKey` retries when the block changes. */
export class BlockBoundary extends Component<{ resetKey: unknown; children: ReactNode }, { failed: boolean; key: unknown }> {
  state = { failed: false, key: this.props.resetKey };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  static getDerivedStateFromProps(props: { resetKey: unknown }, state: { failed: boolean; key: unknown }) {
    return props.resetKey === state.key ? null : { failed: false, key: props.resetKey };
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error("A block failed to render", error, info.componentStack);
  }

  render() {
    return this.state.failed ? <BrokenBlock /> : this.props.children;
  }
}
