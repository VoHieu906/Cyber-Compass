"use client";

import { useTranslations } from "next-intl";
import { useState } from "react";
import { Button } from "@/components/ui/button";
import { Dialog } from "@/components/ui/dialog";
import { controlClasses } from "@/components/ui/input";
import { cn } from "@/lib/utils";
import type { ShellTool } from "../types";

/**
 * "What do you want to do?" (D120): from an intention to a command with its parts explained. The list
 * is every command this lab runs and is the same in every state, so it cannot say which one solves a task.
 */
export function CommandHelper({
  open,
  toolbox,
  onClose,
  onUse,
}: {
  open: boolean;
  toolbox: ShellTool[];
  onClose: () => void;
  onUse: (command: string) => void;
}) {
  const t = useTranslations("labs.shell.helper");
  const [query, setQuery] = useState("");
  const [chosen, setChosen] = useState<string | null>(null);
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);
  const matches = toolbox.filter((tool) => {
    const text = [tool.goal, tool.about, ...tool.usage, ...tool.flags.map((flag) => flag.means)].join(" ").toLowerCase();
    return words.every((word) => text.includes(word));
  });

  return (
    <Dialog open={open} onClose={onClose} title={t("title")} description={t("intro")} closeLabel={t("close")}>
      <div className="flex min-h-0 flex-col gap-3">
        <label htmlFor="lab-helper-search" className="sr-only">
          {t("search")}
        </label>
        <input
          id="lab-helper-search"
          type="search"
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder={t("placeholder")}
          autoComplete="off"
          className={controlClasses(false, "text-sm")}
        />
        <p role="status" className="text-xs">
          {t("count", { count: matches.length })}
        </p>
        <ul className="flex max-h-[50dvh] flex-col gap-1.5 overflow-y-auto pr-1">
          {matches.map((tool) => {
            const id = tool.usage[0];
            const expanded = chosen === id;
            return (
              <li key={id} className={cn("rounded-control border", expanded ? "border-accent bg-paper-2" : "border-rule")}>
                <button
                  type="button"
                  aria-expanded={expanded}
                  onClick={() => setChosen(expanded ? null : id)}
                  className="flex w-full flex-col px-3 py-2 text-left"
                >
                  <span className="text-sm font-medium text-ink">{tool.goal}</span>
                  <code className="text-xs [overflow-wrap:anywhere]">{tool.usage[0]}</code>
                </button>
                {expanded ? (
                  <div className="flex flex-col gap-3 border-t border-rule px-3 py-3 text-sm">
                    <p>{tool.about}</p>
                    <dl className="grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-1">
                      {tool.parts.map((part) => (
                        <Explained key={part.text} text={part.text} means={part.means} />
                      ))}
                      {tool.flags.map((flag) => (
                        <Explained
                          key={flag.names.join()}
                          text={flag.names.join(", ") + (flag.value ? ` <${flag.value}>` : "")}
                          means={flag.means}
                        />
                      ))}
                    </dl>
                    {tool.root ? <p>{t("root")}</p> : null}
                    <div className="flex flex-col items-start gap-1.5">
                      {tool.usage.map((usage) => (
                        <Button key={usage} variant="secondary" size="sm" className="h-auto max-w-full py-1.5" onClick={() => onUse(usage)}>
                          <span className="text-left whitespace-normal">
                            {t("use")} <code className="[overflow-wrap:anywhere]">{usage}</code>
                          </span>
                        </Button>
                      ))}
                    </div>
                  </div>
                ) : null}
              </li>
            );
          })}
        </ul>
      </div>
    </Dialog>
  );
}

function Explained({ text, means }: { text: string; means: string }) {
  return (
    <>
      <dt>
        <code className="text-xs text-ink">{text}</code>
      </dt>
      <dd>{means}</dd>
    </>
  );
}
