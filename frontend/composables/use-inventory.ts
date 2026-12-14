import { computed } from "vue";
import type { EntityOut, EntitySummary, InventoryCheck, TreeItem } from "~~/lib/api/types/data-contracts";
import { normalizeExternalCode, useExternalCodes } from "./use-external-codes";
import { parseScanResult } from "./utils";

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
      return customDate || undefined;
    default: {
      const d = new Date(now);
      d.setMonth(d.getMonth() - Number(due));
      return d.toISOString();
    }
  }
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
  | { kind: "unknown"; code: string };

/**
 * Reads a scanned or typed code: a Homebox label URL (/item/…, /location/…,
 * /a/… or /assets/…), an asset ID like 000-001, or (when the collection
 * uses them) an external code.
 */
export function parseScannedCode(raw: string, externalCodesEnabled: boolean): ScannedTarget {
  const code = normalizeExternalCode(raw);

  // Full or protocol-less URL ("example.com/item/…"), like the main scanner.
  // The path may carry a sub-path prefix ("/homebox/item/…").
  const url = parseScanResult(code);
  if (url) {
    const path = url.pathname.replace(/[^a-zA-Z0-9-_/]/g, "");
    const entity = /\/(?:item|location)\/([0-9a-fA-F-]{36})\/?$/.exec(path);
    if (entity) return { kind: "entity", id: entity[1]!.toLowerCase() };
    const asset = /\/(?:a|assets)\/(\d+-\d+)\/?$/.exec(path);
    if (asset) return { kind: "asset", assetId: asset[1]! };
  }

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

  /** Resolves a scanned code to an entity, or null when nothing matches. */
  async function resolve(raw: string): Promise<{ target: ScannedTarget; entity: EntityOut | EntitySummary | null }> {
    const target = parseScannedCode(raw, externalCodes.enabled.value);

    switch (target.kind) {
      case "entity": {
        const res = await api.items.get(target.id);
        if (!res.error && res.data) return { target, entity: res.data };
        // Another system's label can look like a Homebox URL; try it as an
        // external code before giving up.
        if (externalCodes.enabled.value) {
          const ext = await externalCodes.lookup(normalizeExternalCode(raw));
          if (ext.status === "found") return { target, entity: ext.entity };
        }
        return { target, entity: null };
      }
      case "asset": {
        const res = await api.assets.get(target.assetId);
        const items = res.data?.items ?? [];
        return { target, entity: !res.error && items.length === 1 ? items[0]! : null };
      }
      case "external": {
        const res = await externalCodes.lookup(target.code);
        return { target, entity: res.status === "found" ? res.entity : null };
      }
      default:
        return { target, entity: null };
    }
  }

  return { enabled, resolve };
}
