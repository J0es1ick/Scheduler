import { expect, test } from "@playwright/test";
import { setup } from "./personal-fixture";

test("language persists without translating course names or changing the route", async ({ page }) => {
  await setup(page);
  await page.goto("/app?section=schedule");
  await expect(page.getByRole("heading", { name: "Ваш день" })).toBeVisible();
  await page.getByRole("button", { name: "English", exact: true }).click();
  await expect(page.locator("html")).toHaveAttribute("lang", "en");
  await expect(page.getByRole("heading", { name: "Your day" })).toBeVisible();
  await expect(page.getByText(/Теоретическая/).first()).toBeVisible();
  expect(new URL(page.url()).searchParams.get("section")).toBe("schedule");
  await page.reload();
  await expect(page.getByRole("heading", { name: "Your day" })).toBeVisible();
  await page.getByRole("button", { name: "Русский", exact: true }).click();
  await expect(page.locator("html")).toHaveAttribute("lang", "ru");
  await expect(page.getByRole("heading", { name: "Ваш день" })).toBeVisible();
});

test("switching account language keeps the current access session", async ({ page }) => {
  await page.route("**/api/account/access", async (route) => {
    const { token, action } = route.request().postDataJSON();
    expect(token).toBe("test-link");
    expect(action).toBe("status");
    await route.fulfill({
      json: {
        message: "Telegram 42 · Студент · ИВТ-21 · 2 подписок · 3 заметок · 4 правок",
        actions: ["recover"],
      },
    });
  });
  await page.goto("/app#account=test-link");
  await page.getByRole("button", { name: "Восстановить аккаунт" }).click();
  await page.locator('input[type="password"]').fill("example");
  await page.getByRole("button", { name: "English", exact: true }).click();
  await expect(page.getByText(/Student · ИВТ-21 · 2 subscriptions/)).toBeVisible();
  await expect(page.locator('input[type="password"]')).toHaveValue("example");
  expect(page.url()).not.toContain("test-link");
});

test("Mini App honors the bot language until a browser preference is saved", async ({ page }) => {
  await setup(page);
  await page.goto("/app?defaultLang=en");
  await expect(page.getByRole("heading", { name: "Your day" })).toBeVisible();
  await page.getByRole("button", { name: "Русский", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Ваш день" })).toBeVisible();
  await page.goto("/app?defaultLang=en");
  await expect(page.getByRole("heading", { name: "Ваш день" })).toBeVisible();
});
