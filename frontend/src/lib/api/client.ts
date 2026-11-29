import { env } from "@/lib/env";
import type { components } from "@/lib/api/schema";

/** Error body of every non-2xx response: RFC 9457 problem details (backend api/common.yaml). */
export type Problem = components["schemas"]["Problem"];
/** One problem with one input; `code` is worded by useIssueText, `message` is the English fallback. */
export type Issue = components["schemas"]["Issue"];

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly issues: Issue[];

  constructor(status: number, body: Partial<Problem>) {
    super(body.title ?? "Request failed");
    this.name = "ApiError";
    this.status = status;
    this.code = body.code ?? (status === 0 ? "network_error" : "server_error");
    this.issues = body.issues ?? [];
  }

  /**
   * Issue messages (English) by dotted path, for callers not yet moved to useIssueText. Each
   * module's phase of the Go migration switches its forms to the worded issues.
   */
  get fieldErrors(): Record<string, string[]> {
    const out: Record<string, string[]> = {};
    for (const issue of this.issues) (out[issue.path] ??= []).push(issue.message);
    return out;
  }

  get isValidation(): boolean {
    return this.status === 422;
  }

  get isUnauthenticated(): boolean {
    return this.status === 401;
  }
}

type Method = "GET" | "POST" | "PUT" | "PATCH" | "DELETE";

export type RequestOptions = {
  body?: unknown;
  query?: Record<string, string | number | boolean | undefined>;
  signal?: AbortSignal;
  headers?: Record<string, string>;
};

const XSRF_COOKIE = "XSRF-TOKEN";

function readCookie(name: string): string | undefined {
  if (typeof document === "undefined") return undefined;
  const match = document.cookie.split("; ").find((row) => row.startsWith(`${name}=`));
  return match ? decodeURIComponent(match.slice(name.length + 1)) : undefined;
}

function buildUrl(path: string, query?: RequestOptions["query"]): string {
  const url = new URL(`${env.apiUrl}${path.startsWith("/") ? path : `/${path}`}`);
  for (const [key, value] of Object.entries(query ?? {})) {
    if (value !== undefined) url.searchParams.set(key, String(value));
  }
  return url.toString();
}

async function parseBody(response: Response): Promise<unknown> {
  if (response.status === 204) return undefined;
  const type = response.headers.get("content-type") ?? "";
  // application/json and application/problem+json
  return type.includes("json") ? response.json() : undefined;
}

/**
 * Low-level request. Sends the Sanctum session cookie and the XSRF header,
 * and turns non-2xx responses into ApiError. Returns the raw JSON body.
 */
export async function request<T>(method: Method, path: string, options: RequestOptions = {}): Promise<T> {
  const headers: Record<string, string> = {
    Accept: "application/json",
    // Server messages (validation, auth) come back in the language the UI is showing.
    ...(typeof document !== "undefined" && document.documentElement.lang
      ? { "Accept-Language": document.documentElement.lang }
      : {}),
    ...options.headers,
  };
  // FormData sets its own multipart type; a Blob is sent as raw bytes (content package parts, F6).
  const raw = options.body instanceof FormData || options.body instanceof Blob;
  if (options.body instanceof Blob) headers["Content-Type"] = "application/octet-stream";
  else if (options.body !== undefined && !raw) headers["Content-Type"] = "application/json";
  if (method !== "GET") {
    const xsrf = readCookie(XSRF_COOKIE);
    if (xsrf) headers["X-XSRF-TOKEN"] = xsrf;
  }

  let response: Response;
  try {
    response = await fetch(buildUrl(path, options.query), {
      method,
      headers,
      credentials: "include",
      signal: options.signal,
      body: options.body === undefined ? undefined : raw ? (options.body as BodyInit) : JSON.stringify(options.body),
    });
  } catch (cause) {
    if (cause instanceof DOMException && cause.name === "AbortError") throw cause;
    throw new ApiError(0, { title: "Network error" });
  }

  const body = await parseBody(response);
  if (!response.ok) {
    throw new ApiError(response.status, (body ?? {}) as Partial<Problem>);
  }
  return body as T;
}

/** Unwraps the `{ data }` success envelope. */
async function data<T>(method: Method, path: string, options?: RequestOptions): Promise<T> {
  const body = await request<{ data: T }>(method, path, options);
  return body?.data as T;
}

export const api = {
  get: <T>(path: string, options?: RequestOptions) => data<T>("GET", path, options),
  post: <T>(path: string, body?: unknown, options?: RequestOptions) => data<T>("POST", path, { ...options, body }),
  put: <T>(path: string, body?: unknown, options?: RequestOptions) => data<T>("PUT", path, { ...options, body }),
  patch: <T>(path: string, body?: unknown, options?: RequestOptions) => data<T>("PATCH", path, { ...options, body }),
  delete: <T>(path: string, options?: RequestOptions) => data<T>("DELETE", path, options),
  /** Sanctum: sets the XSRF-TOKEN cookie before login/register. */
  csrf: () => request<void>("GET", "/sanctum/csrf-cookie"),
};
