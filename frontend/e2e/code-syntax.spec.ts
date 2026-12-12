import fs from "node:fs";
import path from "node:path";
import { account } from "./support/accounts";
import { publishPost } from "./support/blog";
import { expect, signIn, test } from "./support/test";

/**
 * Code that is not shell is coloured by four lexical roles (F17 Part D, D101): comment, string, number and
 * keyword. Real pages, both themes: the roles differ from plain text by more than colour (a comment is italic,
 * a keyword is medium weight), `text` stays plain, and copying gives the text exactly. Contrast is a unit test.
 * Set F17_SHOTS to a folder to also write screenshots there.
 */
const PY = [
  "import re",
  "",
  "def count(lines):  # '#' here starts a comment",
  '    pattern = re.compile(r"Failed password for (\\S+)  # not a comment")',
  '    """A docstring',
  "    with a # inside it and 3 numbers: 1, 2.5, 0x1F",
  '    """',
  "    return len(lines) > 100",
].join("\n");
const ASM = [
  "section .text",
  "global _start",
  "_start:",
  "    mov eax, 4          ; write(1, msg, len)",
  "    mov ebx, 1          # stdout",
  "    mov ecx, msg",
  "    mov edx, 0FFh",
  "    int 0x80",
  '    msg: db "a;b # c", 10',
].join("\n");
const RISCV = [
  "sum:",
  "        ble     a1, zero, .L4    # if n <= 0, skip the loop",
  "        mv      a5, a0           # a5 = pointer to a[0]",
  ".L3:",
  "        lw      a4, 0(a5)        # load a[i] from memory into a4",
  "        bne     a5, a3, .L3      # not at the end yet? go round again",
  "        ret",
].join("\n");
const C = [
  "#include <stdio.h>",
  "int main(void) {",
  '  printf("100%% // not a comment\\n"); // real comment',
  "  return 0;",
  "}",
].join("\n");
const TEXT = "# not a comment, 'not a string', 42";

const section = (language: string, code: string) =>
  ({ type: "code", heading: `Sample ${language}`, payload: { code, language } }) as never;

for (const theme of ["light", "dark"] as const) {
  test(`python, assembly and c code is coloured by role, text stays plain (${theme})`, async ({ browser }) => {
    test.setTimeout(240_000);
    const admin = await browser.newPage();
    await signIn(admin, account("zoomAdmin"));
    const slug = `e2e-code-${theme}-${Date.now().toString(36)}`;
    await publishPost(admin, {
      slug,
      title: "E2E code colouring",
      summary: "Code colouring, for the end-to-end suite.",
      tags: ["e2e-code"],
      sections: [
        section("python", PY),
        section("asm", ASM),
        section("c", C),
        section("text", TEXT),
        section("riscv", RISCV),
      ],
    });
    await admin.close();

    const context = await browser.newContext({
      colorScheme: theme,
      permissions: ["clipboard-read", "clipboard-write"],
    });
    const page = await context.newPage();
    await page.setViewportSize({ width: 900, height: 1200 });
    await page.goto(`/blog/${slug}`);
    const blocks = page.locator("pre");
    await expect(blocks).toHaveCount(5);
    const [py, asm, c, text, rv] = [0, 1, 2, 3, 4].map((i) => blocks.nth(i));
    await expect(py).toBeVisible();

    const style = (block: typeof py, role: string, prop: "color" | "fontStyle" | "fontWeight") =>
      block
        .locator(`[data-tok="${role}"]`)
        .first()
        .evaluate((e, p) => getComputedStyle(e)[p as "color"], prop);
    const ink = await py.evaluate((e) => getComputedStyle(e.querySelector("code")!).color);

    // Python: each role is its own span, and a # inside a string or docstring is not a comment.
    await expect(py.locator('[data-tok="comment"]')).toHaveText(["# '#' here starts a comment"]);
    expect(await style(py, "comment", "fontStyle")).toBe("italic");
    expect(await style(py, "reserved", "fontWeight")).toBe("500");
    for (const role of ["comment", "string", "number", "reserved"])
      expect(await style(py, role, "color")).not.toBe(ink);
    await expect(py.locator('[data-tok="string"]').first()).toHaveText(
      'r"Failed password for (\\S+)  # not a comment"',
    );
    await expect(py.locator('[data-tok="number"]')).toContainText(["100"]);

    // Assembly: both comment styles, hex numbers, mnemonics; a ; or # in a string is not a comment.
    await expect(asm.locator('[data-tok="comment"]')).toHaveText(["; write(1, msg, len)", "# stdout"]);
    await expect(asm.locator('[data-tok="number"]')).toContainText(["4", "1", "0FFh", "0x80", "10"]);
    await expect(asm.locator('[data-tok="string"]')).toHaveText(['"a;b # c"']);
    await expect(asm.locator('[data-tok="reserved"]').first()).toHaveText("section");

    // C: #include is a directive, <stdio.h> a string, a // inside a string is not a comment.
    await expect(c.locator('[data-tok="reserved"]').first()).toHaveText("#include");
    await expect(c.locator('[data-tok="comment"]')).toHaveText(["// real comment"]);

    // RISC-V: every mnemonic is reserved, the 0 offset a number, each # a comment; labels stay plain.
    await expect(rv.locator('[data-tok="reserved"]')).toHaveText(["ble", "mv", "lw", "bne", "ret"]);
    await expect(rv.locator('[data-tok="number"]')).toHaveText(["0"]);
    await expect(rv.locator('[data-tok="comment"]')).toHaveCount(4);
    await expect(rv.locator("[data-tok]", { hasText: /^\.L[34]:?$/ })).toHaveCount(0);

    // Plain text stays plain.
    await expect(text.locator("[data-tok]")).toHaveCount(0);

    // No token is a tab stop, and copying gives the text exactly (the Windows clipboard turns \n into \r\n).
    expect(await page.locator("pre [data-tok][tabindex]").count()).toBe(0);
    await py.locator("xpath=..").getByRole("button", { name: /copy/i }).click();
    expect((await page.evaluate(() => navigator.clipboard.readText())).replace(/\r\n/g, "\n")).toBe(PY);

    if (process.env.F17_SHOTS) {
      fs.mkdirSync(process.env.F17_SHOTS, { recursive: true });
      for (const [name, block] of [
        ["python", py],
        ["asm", asm],
        ["c", c],
        ["riscv", rv],
      ] as const)
        await block.locator("xpath=..").screenshot({ path: path.join(process.env.F17_SHOTS, `${name}-${theme}.png`) });
    }
    await context.close();
  });
}
