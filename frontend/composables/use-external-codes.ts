const HOMEBOX_LINK =
  /^[^?#]*\/((item|location|tag|label|template)\/[0-9a-f-]{36}|(a|assets)\/[\d-]+)(\/[a-z-]+)?\/?([?#]|$)/i;

export const isHomeboxLink = (code: string) => HOMEBOX_LINK.test(code.trim());

export function useExternalCodesEnabled() {
  const { selectedCollection, load } = useCollections();
  if (!selectedCollection.value) void load();
  return computed(() => selectedCollection.value?.externalCodesEnabled ?? false);
}
