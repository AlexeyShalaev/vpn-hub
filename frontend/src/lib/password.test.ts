import { expect, it } from "vitest";
import { generatePassword } from "./password";

it("пароль подходит под правила любой системы и не повторяется", () => {
  const made = Array.from({ length: 300 }, generatePassword);
  for (const p of made) {
    expect(p).toMatch(/^[a-zA-Z2-9]{5}(-[a-zA-Z2-9]{5}){3}$/);
    expect(p).toMatch(/[a-z]/);
    expect(p).toMatch(/[A-Z]/);
    expect(p).toMatch(/[2-9]/);
  }
  expect(new Set(made).size).toBe(300);
});
