import { computed } from "vue";
import type { EntityOut, EntitySummary, InventoryCheck, TreeItem } from "~~/lib/api/types/data-contracts";
import { matchHomeboxLink, normalizeExternalCode } from "./use-external-codes";

export type InventoryStatus = "found" | "missing" | "retired";
export type InventoryReason = NonNullable<InventoryCheck["reason"]>;

export const INVENTORY_REASONS: InventoryReason[] = ["sold", "disposed", "lost", "broken", "donated", "other"];

/** Mirrors the backend's column limit. */
export const INVENTORY_NOTE_MAX_LENGTH = 1000;

/**
 * "Due" choices of the start form. `never` lists only entities that were
 * never inventoried; `missing` those whose last check found them missing;
 * `all` lists everything; the others list entities not inventoried within
 * that many months (or since a custom date).
 */
export type InventoryDue = "never" | "missing" | "all" | "1" | "3" | "6" | "12" | "custom";

/** A due date far enough in the past that only never-inventoried entities match. */
const NEVER_INVENTORIED_BEFORE = "1970-01-01";

/**
 * Converts a due choice to the API's `inventoryDueBefore` filter, or
 * undefined for "everything".
 */
export function inventoryDueBefore(due: InventoryDue, customDate?: string, now = new Date()): string | undefined {
  switch (due) {
    case "all":
    case "missing":
      return undefined;
    case "never":
      return NEVER_INVENTORIED_BEFORE;
    case "custom":
      return localDayStart(customDate);
    default:
      return subtractMonths(now, Number(due)).toISOString();
  }
}

/**
 * The start of a picked day (YYYY-MM-DD) in the browser's time zone, as an
 * RFC 3339 time. The API reads a bare date as midnight UTC, which would move
 * checks made around midnight to the wrong day.
 */
export function localDayStart(day?: string): string | undefined {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(day ?? "");
  if (!m) return undefined;
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  if (d.getFullYear() !== Number(m[1]) || d.getMonth() !== Number(m[2]) - 1 || d.getDate() !== Number(m[3])) {
    return undefined;
  }
  return d.toISOString();
}

/**
 * The same day and time `months` months earlier, on the target month's last
 * day when it is shorter (31 March minus one month is 28/29 February, not
 * 3 March).
 */
export function subtractMonths(from: Date, months: number): Date {
  const d = new Date(from);
  const day = d.getDate();
  d.setDate(1);
  d.setMonth(d.getMonth() - months);
  const lastDay = new Date(d.getFullYear(), d.getMonth() + 1, 0).getDate();
  d.setDate(Math.min(day, lastDay));
  return d;
}

/** IDs of a location and all locations below it in the tree. */
export function locationWithDescendants(tree: TreeItem[] | null, id: string): string[] {
  if (!tree) return [id];

  const find = (items: TreeItem[]): TreeItem | undefined => {
    for (const item of items) {
      if (item.id === id) return item;
      const hit = item.children ? find(item.children) : undefined;
      if (hit) return hit;
    }
    return undefined;
  };

  const root = find(tree);
  if (!root) return [id];

  const ids: string[] = [];
  const walk = (item: TreeItem) => {
    ids.push(item.id);
    item.children?.forEach(walk);
  };
  walk(root);
  return ids;
}

export type ScannedTarget =
  | { kind: "entity"; id: string }
  | { kind: "asset"; assetId: string }
  | { kind: "external"; code: string }
  | { kind: "not_countable"; code: string }
  | { kind: "unknown"; code: string };

/**
 * Reads a scanned or typed code: a Homebox label URL (/item/…, /location/…,
 * /a/… or /assets/…), an asset ID like 000-001, or (when the collection
 * uses them) an external code.
 */
export function parseScannedCode(raw: string, externalCodesEnabled: boolean): ScannedTarget {
  const code = normalizeExternalCode(raw);

  // Homebox's own labels, with the same rule as the scanner dialog.
  const link = matchHomeboxLink(code);
  if (link) {
    switch (link.kind) {
      case "item":
      case "location":
        return { kind: "entity", id: link.id };
      case "asset":
        return { kind: "asset", assetId: link.id };
      default:
        // Tag, label or template labels: not something you can count.
        return { kind: "not_countable", code };
    }
  }

  // An asset ID typed or scanned on its own needs the dash ("000-001"):
  // plain numbers are product barcodes or other systems' codes.
  const assetId = /^#?(\d+-\d+)$/.exec(code);
  if (assetId) return { kind: "asset", assetId: assetId[1]! };

  if (externalCodesEnabled && code) return { kind: "external", code };
  return { kind: "unknown", code };
}

/**
 * Inventory (stocktake): check items against what is physically there. The
 * feature is opt-in per collection; when it is off its UI stays hidden.
 */
export function useInventory() {
  const api = useUserApi();
  const { selectedCollection, ensureLoaded } = useCollections();
  ensureLoaded();
  const externalCodes = useExternalCodes();

  const enabled = computed(() => selectedCollection.value?.inventoryEnabled === true);

  /**
   * Resolves a scanned code to an entity, or null when nothing matches.
   * `failed` means the lookup itself failed (network or server error), so
   * whether something matches is unknown.
   */
  async function resolve(
    raw: string
  ): Promise<{ target: ScannedTarget; entity: EntityOut | EntitySummary | null; failed?: boolean }> {
    const target = parseScannedCode(raw, externalCodes.enabled.value);
    const failed = { target, entity: null, failed: true };

    try {
      switch (target.kind) {
        case "entity": {
          const res = await api.items.get(target.id);
          if (res.error && res.status >= 500) return failed;
          return { target, entity: !res.error && res.data ? res.data : null };
        }
        case "asset": {
          const res = await api.assets.get(target.assetId);
          if (res.error && res.status >= 500) return failed;
          const items = res.data?.items ?? [];
          return { target, entity: !res.error && items.length === 1 ? items[0]! : null };
        }
        case "external": {
          const res = await externalCodes.lookup(target.code);
          if (res.status === "error") return failed;
          return { target, entity: res.status === "found" ? res.entity : null };
        }
        default:
          return { target, entity: null };
      }
    } catch (err) {
      console.error("inventory lookup failed", err);
      return failed;
    }
  }

  return { enabled, resolve };
}
