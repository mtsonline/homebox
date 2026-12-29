import { describe, expect, test } from "vitest";
import { isHomeboxLink } from "./use-external-codes";

const id = "0b7f4b0e-6a39-4d39-9c1f-3d8d2b6f7a11";

describe("isHomeboxLink", () => {
  test.each([
    [`https://homebox.local/item/${id}`, true],
    [`https://homebox.local/sub/location/${id}/edit?x`, true],
    ["homebox.local:3100/a/000-001", true],
    ["HTTPS://HOMEBOX.LOCAL/A/000-001", true],
    ["https://shop.example/item/12345", false],
    ["https://shop.example/?next=/a/1", false],
    ["4006381333931", false],
  ])("%s", (code, expected) => expect(isHomeboxLink(code)).toBe(expected));
});
