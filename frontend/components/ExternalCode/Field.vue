<template>
  <div class="relative">
    <FormTextField v-model="code" :label="$t('items.external_code')" :inline="!returnTo" />
    <Button
      class="absolute bottom-0.5 right-0.5"
      size="icon"
      variant="ghost"
      :aria-label="$t('scanner.title')"
      @click="scan"
    >
      <MdiQrcodeScan />
    </Button>
  </div>
</template>

<script setup lang="ts">
  import { Button } from "~/components/ui/button";
  import { useDialog } from "~/components/ui/dialog-provider";
  import { DialogID } from "~/components/ui/dialog-provider/utils";
  import FormTextField from "~/components/Form/TextField.vue";
  import MdiQrcodeScan from "~icons/mdi/qrcode-scan";

  const props = defineProps<{ returnTo?: DialogID.CreateEntity }>();
  const code = defineModel<string>();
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
