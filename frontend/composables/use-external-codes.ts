import { parseScanResult } from "./utils";

// The same rule as IsHomeboxLink in the backend's entity schema.
const HOMEBOX_PATH = /\/((item|location|tag|label|template)\/[0-9a-fA-F-]{36}|(a|assets)\/[\d-]+)(\/[a-z-]+)?\/?$/;

/** Whether the scanner would open code as a Homebox page: such a code can't be an external code. */
export const isHomeboxLink = (code: string) => HOMEBOX_PATH.test(parseScanResult(code.trim())?.pathname ?? "");

export function useExternalCodesEnabled() {
  const { selectedCollection, load } = useCollections();
  if (!selectedCollection.value) void load();
  return computed(() => selectedCollection.value?.externalCodesEnabled ?? false);
}

/** The message of a failed save, with the reason if the external code was the problem. */
export function withExternalCodeReason(message: string, data: unknown): string {
  const reason = (data as { fields?: Record<string, string> } | null)?.fields?.externalCode;
  return reason ? `${message} ${reason}` : message;
}

export function useExternalCodesUniqueDefault() {
  const { selectedCollection } = useCollections();
  return computed(() => selectedCollection.value?.externalCodesUniqueDefault ?? false);
}
