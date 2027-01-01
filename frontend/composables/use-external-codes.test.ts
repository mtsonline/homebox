import { describe, expect, test } from "vitest";
import { isHomeboxLink } from "./use-external-codes";
// Shared with the backend's test, so both sides apply the same rule.
import fixture from "../../backend/internal/data/repo/testdata/homebox_links.json";

describe("isHomeboxLink", () => {
  test.each(fixture.links)("%s is a link", code => expect(isHomeboxLink(code)).toBe(true));
  test.each(fixture.notLinks)("%s is not a link", code => expect(isHomeboxLink(code)).toBe(false));
});
