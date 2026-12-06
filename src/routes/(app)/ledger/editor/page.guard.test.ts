import { describe, expect, test } from "bun:test";
import { readFileSync } from "node:fs";
import { join } from "node:path";

describe("ledger editor empty state", () => {
  test("offers to create the configured journal when no files exist", () => {
    const loader = readFileSync(join(__dirname, "+page.ts"), "utf-8");
    const page = readFileSync(join(__dirname, "+page.svelte"), "utf-8");

    expect(loader).toMatch(/files\.length\s*>\s*0/);
    expect(loader).toContain("await parent()");
    expect(loader).toContain("journalName");

    expect(page).toContain('operation: "create"');
    expect(page).toContain("ledger.createJournal");
    expect(page).not.toContain("@html");
  });
});
