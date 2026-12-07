import { REF_PATTERN } from "./schemas";

/**
 * The one place a security identifier becomes a link, mirroring backend blocks.RefURL (both run
 * fixtures/cluster.refs.json). Anything that does not match the schema's pattern makes no link.
 */
export function refUrl(ref: string): string | null {
  if (!REF_PATTERN.test(ref)) return null;
  if (ref.startsWith("T")) return `https://attack.mitre.org/techniques/${ref.replace(".", "/")}/`;
  if (ref.startsWith("CWE-")) return `https://cwe.mitre.org/data/definitions/${ref.slice(4)}.html`;
  if (ref.startsWith("CVE-")) return `https://www.cve.org/CVERecord?id=${ref}`;
  return `https://capec.mitre.org/data/definitions/${ref.slice(6)}.html`;
}
