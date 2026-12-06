import { expect, test } from "@playwright/test";

test("adds a transaction through the entry dialog", async ({ page }) => {
  await page.goto("/ledger/editor");
  await expect(page.locator(".cm-content")).toBeVisible();

  await page.locator(".tab-editor").getByRole("button", { name: "Buchung hinzufügen" }).click();
  await expect(page.locator(".modal.is-active")).toBeVisible();

  await page.getByLabel("Empfänger / Beschreibung").fill("Test Shop");
  await page.getByLabel("Konto 1").selectOption({ label: "+ Neu…" });
  await page.getByLabel("Konto 1").fill("Expenses:Test");
  await page.getByLabel("Betrag 1").fill("10");
  await page.getByLabel("Konto 2").selectOption({ label: "+ Neu…" });
  await page.getByLabel("Konto 2").fill("Assets:Test");

  const preview = page.locator(".add-entry-preview");
  await expect(preview).toContainText("Test Shop");
  await expect(preview).toContainText("Expenses:Test");
  await expect(preview).toContainText("Assets:Test");

  await page.getByRole("button", { name: "In Editor übernehmen" }).click();

  await expect(page.locator(".modal.is-active")).toHaveCount(0);
  await expect(page.locator(".cm-content")).toContainText("Test Shop");
  await expect(page.getByText(/Buchung zu main\.ledger hinzugefügt/)).toBeVisible();
});
