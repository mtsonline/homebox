<template>
  <div>
    <div class="relative">
      <FormTextField v-model="code" :label="$t('items.external_code')" :inline="!returnTo" />
      <Button
        type="button"
        class="absolute bottom-0.5 right-0.5"
        size="icon"
        variant="ghost"
        :aria-label="$t('scanner.title')"
        @click="scan"
      >
        <MdiQrcodeScan aria-hidden="true" />
      </Button>
    </div>
    <div v-if="code?.trim()" class="mt-2">
      <div class="flex items-center gap-2">
        <Checkbox :id="uniqueId" v-model="unique" :aria-describedby="`${uniqueId}-hint`" />
        <label :for="uniqueId" class="cursor-pointer text-sm font-medium">{{ $t("items.external_code_unique") }}</label>
      </div>
      <p :id="`${uniqueId}-hint`" class="mt-1 text-xs text-muted-foreground">
        {{ $t("items.external_code_unique_hint") }}
      </p>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { Button } from "~/components/ui/button";
  import { Checkbox } from "~/components/ui/checkbox";
  import { useDialog } from "~/components/ui/dialog-provider";
  import { DialogID } from "~/components/ui/dialog-provider/utils";
  import FormTextField from "~/components/Form/TextField.vue";
  import MdiQrcodeScan from "~icons/mdi/qrcode-scan";

  const props = defineProps<{ returnTo?: DialogID.CreateEntity }>();
  const code = defineModel<string>();
  const unique = defineModel<boolean>("unique", { default: false });
  const uniqueId = useId();
  const uniqueDefault = useExternalCodesUniqueDefault();

  // A new code (typed into an empty field, or scanned) starts with the
  // collection's default. Sync, so a form can still set it right after.
  // The first value (the loaded entity) is not a new entry.
  watch(
    code,
    (now, before) => {
      if (before !== undefined && !before.trim() && now?.trim()) unique.value = uniqueDefault.value;
    },
    { flush: "sync" }
  );
  const { openDialog } = useDialog();

  const scan = () =>
    openDialog(DialogID.Scanner, {
      params: { pick: true },
      onClose: async scanned => {
        if (scanned) code.value = scanned;
        if (!props.returnTo) return;
        await nextTick();
        openDialog(props.returnTo, { params: { resume: true, externalCode: scanned } });
      },
    });
</script>
