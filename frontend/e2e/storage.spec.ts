import { account } from "./support/accounts";
import { expect, signIn, test } from "./support/test";

/**
 * Uploads on local S3-compatible storage (D108): the production path that GCP's Cloud Storage takes
 * (the `s3` disks, presigned multipart PUTs from the browser under CORS and the CSP), checked before a
 * deploy. Runs only with E2E_STORAGE=1, against the dev stack started with the `storage` profile and
 * `backend/.env.storage` (DEPLOYMENT_GCP "Test uploads locally"); playwright.config then gives the
 * web server the storage origin for its CSP. `content-packages`, `lab-packages` and `uploads` run the
 * full flows in the same run.
 */
const STORAGE = "http://localhost:9000";
const API_URL = process.env.E2E_API_URL ?? "http://localhost:8000";

test.skip(!process.env.E2E_STORAGE, "needs the storage profile (E2E_STORAGE=1, see DEPLOYMENT_GCP)");

test("an avatar is stored in the uploads bucket and read back from it", async ({ page }) => {
  await signIn(page, account("uploads"));
  await page.goto("/settings/profile");
  await expect(page.getByRole("heading", { level: 1 }).first()).toBeVisible();

  const png = await page.screenshot({ clip: { x: 0, y: 0, width: 80, height: 80 } });
  await page.locator('input[type="file"]').setInputFiles({ name: "avatar.png", mimeType: "image/png", buffer: png });
  await expect(page.getByText("Photo updated.")).toBeVisible();

  const avatar = page.getByRole("button", { name: /^Account: / }).locator("img");
  await expect(avatar).toHaveAttribute("src", new RegExp(`^${STORAGE}/uploads/avatars/\\d+/[A-Za-z0-9]{32}\\.webp$`));
  // The browser loads it from the bucket (img-src), and its bytes are the WebP the API wrote.
  await expect.poll(() => avatar.evaluate((img: HTMLImageElement) => img.complete && img.naturalWidth)).toBe(256);
  const bytes = await (await page.request.get((await avatar.getAttribute("src"))!)).body();
  expect(bytes.subarray(0, 4).toString("latin1")).toBe("RIFF");
  expect(bytes.subarray(8, 12).toString("latin1")).toBe("WEBP");

  await page.getByRole("button", { name: "Remove" }).click();
  await expect(page.getByText("Photo removed.")).toBeVisible();
});

test("a package file goes from the browser to the transfers bucket and the worker reads it back", async ({ page }) => {
  await signIn(page, account("packagesAdmin"), "/admin/courses");
  // In the page, so the browser's CORS and the CSP's connect-src apply to the presigned PUT.
  const result = await page.evaluate(
    async ({ api, storage }) => {
      const base = `${api}/api/v1/admin/content/transfers`;
      const call = async (url: string, init: RequestInit = {}) => {
        const r = await fetch(url, {
          credentials: "include",
          headers: { "Content-Type": "application/json", Accept: "application/json" },
          ...init,
        });
        return r.status === 204 ? null : (await r.json()).data;
      };
      const file = new TextEncoder().encode(
        JSON.stringify({ format: "cybercompass.content", format_version: 1, kind: "e2e-storage-check" }),
      );
      const started = await call(base, {
        method: "POST",
        body: JSON.stringify({ file_name: "e2e-storage.json", size: file.byteLength }),
      });
      const plan = started.upload;
      const onStorage = plan.mode === "s3" && plan.parts.every((p: { url: string }) => p.url.startsWith(`${storage}/`));
      const put = await fetch(plan.parts[0].url, { method: "PUT", body: file });
      const etag = put.headers.get("ETag");
      await call(`${base}/${started.id}/complete`, {
        method: "POST",
        body: JSON.stringify({ parts: [{ number: 1, etag }] }),
      });
      let t = started;
      for (let i = 0; i < 60 && ["uploading", "validating"].includes(t.status); i++) {
        await new Promise((r) => setTimeout(r, 500));
        t = await call(`${base}/${started.id}`);
      }
      await call(`${base}/${started.id}`, { method: "DELETE" });
      return {
        onStorage,
        put: put.status,
        etag,
        status: t.status,
        paths: (t.report?.issues ?? []).map((i: { path: string }) => i.path),
      };
    },
    { api: API_URL, storage: STORAGE },
  );

  expect(result.onStorage).toBe(true);
  expect(result.put).toBe(200);
  expect(result.etag).toBeTruthy(); // exposed by the bucket's CORS rule, as the upload needs it
  // The worker read the file back from the bucket and checked it: the unknown kind is reported.
  expect(result.status).toBe("ready");
  expect(result.paths).toContain("kind");
});
