import { ExternalLink } from "lucide-react";
import type { ReactNode } from "react";
import { parseInline, type InlineNode } from "@/lib/inline-markup";
import { isHttpsUrl } from "../blocks/schemas";

/**
 * Renders the lesson prose format: blank-line separated paragraphs, "- " bullet lists,
 * "1. " numbered lists, and the inline markup of lib/inline-markup.ts (D114). Everything becomes
 * React text nodes, never HTML, so content cannot inject markup or script. Only https links
 * become links (the API refuses others on save); anything else stays plain text.
 */

type Block =
  | { kind: "paragraph"; text: string }
  | { kind: "list"; items: string[] }
  | { kind: "ordered"; items: string[]; start: number };

const NUMBERED = /^(\d{1,3})[.)]\s+/;

export function parseBlocks(text: string): Block[] {
  return text
    .replace(/\r\n/g, "\n")
    .split(/\n{2,}/)
    .map((chunk) => chunk.trim())
    .filter(Boolean)
    .map((chunk): Block => {
      const lines = chunk.split("\n").map((l) => l.trim());
      if (lines.every((l) => l.startsWith("- "))) {
        return { kind: "list", items: lines.map((l) => l.slice(2).trim()) };
      }
      if (lines.every((l) => NUMBERED.test(l))) {
        return {
          kind: "ordered",
          start: Number(NUMBERED.exec(lines[0])![1]),
          items: lines.map((l) => l.replace(NUMBERED, "").trim()),
        };
      }
      return { kind: "paragraph", text: lines.join(" ") };
    });
}

export function renderInline(text: string): ReactNode[] {
  return renderNodes(parseInline(text));
}

function renderNodes(nodes: InlineNode[]): ReactNode[] {
  return nodes.map((node, index) => {
    switch (node.kind) {
      case "text":
        return node.text;
      case "code":
        // The code face has no bold or italic file, so inside bold or italic text it keeps its own.
        return (
          <code
            key={index}
            className="measured rounded-chip border border-rule bg-paper-3 px-1 py-px text-[0.9em] text-ink [em_&]:not-italic [strong_&]:font-medium"
          >
            {node.text}
          </code>
        );
      case "bold":
        return (
          <strong key={index} className="font-title-strong text-ink">
            {renderNodes(node.children)}
          </strong>
        );
      case "italic":
        return (
          <em key={index} className="font-emphasis italic">
            {renderNodes(node.children)}
          </em>
        );
      case "underline":
        return (
          <u key={index} className="underline decoration-current decoration-[1.5px] underline-offset-[0.2em]">
            {renderNodes(node.children)}
          </u>
        );
      case "link":
        if (!isHttpsUrl(node.url)) return node.label;
        return (
          <a
            key={index}
            href={node.url}
            target="_blank"
            rel="noopener noreferrer nofollow"
            referrerPolicy="no-referrer"
            className="text-accent underline decoration-[color-mix(in_oklab,var(--color-accent)_45%,transparent)] underline-offset-2 hover:decoration-accent"
          >
            {node.label}
            <ExternalLink aria-hidden className="ml-0.5 inline size-3 align-baseline" />
          </a>
        );
    }
  });
}

export function Prose({ text }: { text: string }) {
  return (
    <div className="flex flex-col gap-4">
      {parseBlocks(text).map((block, i) => {
        if (block.kind === "list") {
          return (
            <ul key={i} className="flex max-w-measure flex-col gap-2 pl-5 [list-style:disc] marker:text-muted">
              {block.items.map((item, j) => (
                <li key={j}>{renderInline(item)}</li>
              ))}
            </ul>
          );
        }
        if (block.kind === "ordered") {
          return (
            <ol key={i} start={block.start} className="flex max-w-measure flex-col gap-2 pl-6 [list-style:decimal] marker:text-muted">
              {block.items.map((item, j) => (
                <li key={j}>{renderInline(item)}</li>
              ))}
            </ol>
          );
        }
        return <p key={i}>{renderInline(block.text)}</p>;
      })}
    </div>
  );
}
