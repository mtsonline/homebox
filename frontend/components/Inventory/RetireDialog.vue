<template>
  <Dialog :dialog-id="DialogID.InventoryRetire">
    <DialogScrollContent>
      <DialogHeader class="pr-8">
        <DialogTitle>{{ t("inventory.retire.title", { name: entity?.name ?? "" }) }}</DialogTitle>
        <DialogDescription>{{ t("inventory.retire.description") }}</DialogDescription>
      </DialogHeader>

      <form class="flex flex-col gap-4" @submit.prevent="submit">
        <fieldset class="flex flex-col gap-2">
          <legend class="mb-1 px-1 text-sm font-medium">{{ t("inventory.retire.reason") }}</legend>
          <div class="grid grid-cols-2 gap-2">
            <label
              v-for="r in INVENTORY_REASONS"
              :key="r"
              class="flex cursor-pointer items-center gap-2 rounded-md border px-3 py-2 text-sm has-[:checked]:border-primary has-[:checked]:bg-primary/10 has-[:focus-visible]:ring-2 has-[:focus-visible]:ring-ring"
            >
              <input v-model="reason" type="radio" name="inventory-retire-reason" :value="r" class="accent-primary" />
              {{ t(`inventory.reason.${r}`) }}
            </label>
          </div>
        </fieldset>

        <div v-if="reason === 'sold'" class="grid gap-3 sm:grid-cols-3">
          <div class="flex flex-col gap-1.5">
            <Label :for="`${idBase}-sold-date`" class="px-1">{{ t("items.sold_at") }}</Label>
            <Input :id="`${idBase}-sold-date`" v-model="soldDate" type="date" />
          </div>
          <div class="flex flex-col gap-1.5">
            <Label :for="`${idBase}-sold-to`" class="px-1">{{ t("items.sold_to") }}</Label>
            <Input :id="`${idBase}-sold-to`" v-model="soldTo" maxlength="255" autocomplete="off" />
          </div>
          <div class="flex flex-col gap-1.5">
            <Label :for="`${idBase}-sold-price`" class="px-1">{{ t("items.sold_price") }}</Label>
            <Input
              :id="`${idBase}-sold-price`"
              v-model="soldPrice"
              type="number"
              min="0"
              step="0.01"
              inputmode="decimal"
            />
          </div>
        </div>

        <FormTextArea v-model="note" :label="t('inventory.retire.note')" :max-length="INVENTORY_NOTE_MAX_LENGTH" />

        <DialogFooter>
          <Button type="button" variant="ghost" @click="closeDialog(DialogID.InventoryRetire)">
            {{ t("global.cancel") }}
          </Button>
          <Button type="submit" variant="destructive" :disabled="!reason">
            {{ t("inventory.retire.submit") }}
          </Button>
        </DialogFooter>
      </form>
    </DialogScrollContent>
  </Dialog>
</template>

<script setup lang="ts">
  import { ref } from "vue";
  import { useI18n } from "vue-i18n";
  import { DialogID, useDialog } from "@/components/ui/dialog-provider/utils";
  import {
    Dialog,
    DialogScrollContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
  } from "@/components/ui/dialog";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Label } from "@/components/ui/label";
  import FormTextArea from "~/components/Form/TextArea.vue";
  import { INVENTORY_NOTE_MAX_LENGTH, INVENTORY_REASONS, type InventoryReason } from "~/composables/use-inventory";
  import { toDateOnlyString } from "~/lib/datelib/dateOnly";

  const { t } = useI18n();
  const { closeDialog, registerOpenDialogCallback } = useDialog();
  const idBase = useId();

  const entity = ref<{ id: string; name: string } | null>(null);
  const reason = ref<InventoryReason | "">("");
  const note = ref("");
  const soldDate = ref("");
  const soldTo = ref("");
  const soldPrice = ref<string | number>("");

  onMounted(() => {
    const cleanup = registerOpenDialogCallback(DialogID.InventoryRetire, params => {
      entity.value = params.entity;
      reason.value = "";
      note.value = "";
      soldDate.value = toDateOnlyString(new Date());
      soldTo.value = "";
      soldPrice.value = "";
    });
    onUnmounted(cleanup);
  });

  function submit() {
    if (!reason.value) return;
    const sold = reason.value === "sold";
    const price = Number(soldPrice.value);
    closeDialog(DialogID.InventoryRetire, {
      status: "retired",
      reason: reason.value,
      note: note.value.trim(),
      ...(sold
        ? {
            soldDate: soldDate.value || undefined,
            soldTo: soldTo.value.trim(),
            soldPrice: Number.isFinite(price) && price > 0 ? price : 0,
          }
        : {}),
    });
  }
</script>
