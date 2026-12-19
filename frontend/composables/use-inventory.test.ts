import { describe, expect, test } from "vitest";
import {
  inventoryDueBefore,
  localDayStart,
  locationWithDescendants,
  parseScannedCode,
  subtractMonths,
} from "./use-inventory";

const ID = "0b7e6c1e-3c8a-4f4e-9d0e-6c2f1a7b9e01";

describe("parseScannedCode", () => {
  test("Homebox labels", () => {
    expect(parseScannedCode(`https://hb.example/item/${ID}`, false)).toEqual({ kind: "entity", id: ID });
    expect(parseScannedCode(`https://hb.example/location/${ID.toUpperCase()}/`, false)).toEqual({
      kind: "entity",
      id: ID,
    });
    expect(parseScannedCode("https://hb.example/a/000-123", false)).toEqual({ kind: "asset", assetId: "000-123" });
    expect(parseScannedCode("https://hb.example/assets/000-123", false)).toEqual({ kind: "asset", assetId: "000-123" });
    // Asset labels without the dash, as Homebox prints them.
    expect(parseScannedCode("https://hb.example/a/000001", false)).toEqual({ kind: "asset", assetId: "000001" });
    // Sub-pages of an item still point to it.
    expect(parseScannedCode(`https://hb.example/item/${ID}/edit`, false)).toEqual({ kind: "entity", id: ID });
  });

  test("tag, label and template labels can't be counted", () => {
    for (const kind of ["tag", "label", "template"]) {
      expect(parseScannedCode(`https://hb.example/${kind}/${ID}`, true)).toEqual({
        kind: "not_countable",
        code: `https://hb.example/${kind}/${ID}`,
      });
    }
  });

  test("protocol-less labels and sub-path installs", () => {
    expect(parseScannedCode(`hb.example/item/${ID}`, false)).toEqual({ kind: "entity", id: ID });
    expect(parseScannedCode(`https://hb.example/homebox/location/${ID}`, false)).toEqual({ kind: "entity", id: ID });
    expect(parseScannedCode("hb.example/homebox/a/000-123", false)).toEqual({ kind: "asset", assetId: "000-123" });
  });

  test("typed asset IDs, with scanner suffix", () => {
    expect(parseScannedCode("000-042\r\n", false)).toEqual({ kind: "asset", assetId: "000-042" });
    expect(parseScannedCode("#000-042", false)).toEqual({ kind: "asset", assetId: "000-042" });
    // Plain numbers are not asset IDs (they may be product barcodes).
    expect(parseScannedCode("000001", true)).toEqual({ kind: "external", code: "000001" });
    expect(parseScannedCode("4006381333931", false)).toEqual({ kind: "unknown", code: "4006381333931" });
  });

  test("other codes depend on external codes", () => {
    expect(parseScannedCode("SHELF-01", true)).toEqual({ kind: "external", code: "SHELF-01" });
    expect(parseScannedCode("SHELF-01", false)).toEqual({ kind: "unknown", code: "SHELF-01" });
    // A foreign URL is an external code, not a Homebox label.
    expect(parseScannedCode("https://acme.example/tag/7", true)).toEqual({
      kind: "external",
      code: "https://acme.example/tag/7",
    });
    expect(parseScannedCode("https://shop.example/items", true)).toEqual({
      kind: "external",
      code: "https://shop.example/items",
    });
  });
});

describe("locationWithDescendants", () => {
  const tree = [
    {
      id: "a",
      name: "A",
      type: "location",
      children: [
        { id: "b", name: "B", type: "location", children: [{ id: "c", name: "C", type: "location", children: [] }] },
      ],
    },
    { id: "d", name: "D", type: "location", children: [] },
  ];

  test("includes nested locations", () => {
    expect(locationWithDescendants(tree, "a")).toEqual(["a", "b", "c"]);
    expect(locationWithDescendants(tree, "b")).toEqual(["b", "c"]);
    expect(locationWithDescendants(tree, "d")).toEqual(["d"]);
  });

  test("falls back to the location itself", () => {
    expect(locationWithDescendants(null, "x")).toEqual(["x"]);
    expect(locationWithDescendants(tree, "x")).toEqual(["x"]);
  });
});

describe("inventoryDueBefore", () => {
  const now = new Date("2026-12-10T12:00:00Z");
  test("choices", () => {
    expect(inventoryDueBefore("all", undefined, now)).toBeUndefined();
    expect(inventoryDueBefore("missing", undefined, now)).toBeUndefined();
    expect(inventoryDueBefore("never", undefined, now)).toBe("1970-01-01");
    expect(inventoryDueBefore("custom", "2026-06-01", now)).toBe(new Date(2026, 5, 1).toISOString());
    expect(inventoryDueBefore("custom", "", now)).toBeUndefined();
    expect(inventoryDueBefore("3", undefined, now)!.slice(0, 7)).toBe("2026-09");
  });
});

describe("localDayStart", () => {
  test("midnight in the browser's time zone", () => {
    const got = new Date(localDayStart("2026-12-19")!);
    expect([got.getFullYear(), got.getMonth(), got.getDate(), got.getHours(), got.getMinutes()]).toEqual([
      2026, 11, 19, 0, 0,
    ]);
  });
  test("invalid days", () => {
    expect(localDayStart(undefined)).toBeUndefined();
    expect(localDayStart("2026-02-30")).toBeUndefined();
    expect(localDayStart("19.12.2026")).toBeUndefined();
  });
});

describe("subtractMonths", () => {
  const ymd = (d: Date) =>
    `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, "0")}-${String(d.getDate()).padStart(2, "0")}`;
  test("month end clamps to the shorter month", () => {
    expect(ymd(subtractMonths(new Date(2026, 2, 31, 12), 1))).toBe("2026-02-28");
    expect(ymd(subtractMonths(new Date(2028, 2, 31, 12), 1))).toBe("2028-02-29");
    expect(ymd(subtractMonths(new Date(2026, 4, 31, 12), 1))).toBe("2026-04-30");
  });
  test("other days and year boundaries", () => {
    expect(ymd(subtractMonths(new Date(2026, 2, 15, 12), 1))).toBe("2026-02-15");
    expect(ymd(subtractMonths(new Date(2026, 0, 31, 12), 3))).toBe("2025-10-31");
    expect(ymd(subtractMonths(new Date(2026, 11, 31, 12), 12))).toBe("2025-12-31");
  });
  test("an item checked on 1 March is not due on 31 March (one month)", () => {
    const due = inventoryDueBefore("1", undefined, new Date(2026, 2, 31, 12))!;
    expect(new Date(2026, 2, 1, 12).toISOString() > due).toBe(true);
  });
});
