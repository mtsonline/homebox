<template>
  <BaseCard id="inventory-history-card" collapsable>
    <template #title> {{ $t("inventory.card.title") }} </template>
    <div class="flex flex-col gap-4 border-t p-4 sm:px-6">
      <p class="flex flex-wrap items-center gap-2 text-sm">
        <template v-if="entity.lastInventoriedAt">
          <span>
            {{
              entity.lastInventoriedBy
                ? $t("inventory.card.last_checked_by", {
                    date: fmtDate(entity.lastInventoriedAt, "relative"),
                    name: entity.lastInventoriedBy.name,
                  })
                : $t("inventory.card.last_checked", { date: fmtDate(entity.lastInventoriedAt, "relative") })
            }}
          </span>
          <Badge v-if="entity.inventoryStatus" :variant="statusVariant(entity.inventoryStatus)">
            {{ $t(`inventory.status.${entity.inventoryStatus}`) }}
          </Badge>
        </template>
        <span v-else class="text-muted-foreground">{{ $t("inventory.card.never") }}</span>
      </p>

      <div class="flex flex-wrap gap-2">
        <Button size="sm" variant="outline" :disabled="busy" @click="markFound">
          <MdiCheck class="mr-1" aria-hidden="true" /> {{ $t("inventory.card.mark_found") }}
        </Button>
        <Button
          size="sm"
          variant="ghost"
          :aria-expanded="showHistory"
          :aria-controls="historyId"
          @click="toggleHistory"
        >
          {{ showHistory ? $t("inventory.card.hide_history") : $t("inventory.card.show_history") }}
        </Button>
      </div>

      <div v-if="showHistory" :id="historyId">
        <p v-if="historyLoading" class="text-sm text-muted-foreground">{{ $t("global.loading") }}</p>
        <div
          v-else-if="historyFailed"
          role="alert"
          class="flex flex-wrap items-center gap-2 rounded-md border border-destructive bg-destructive/10 p-3 text-sm text-foreground [.theme-coffee_&]:text-destructive"
        >
          <span>{{ $t("inventory.card.history_failed") }}</span>
          <Button size="sm" variant="outline" @click="loadHistory">{{ $t("inventory.card.history_retry") }}</Button>
        </div>
        <p v-else-if="history.length === 0" class="text-sm text-muted-foreground">
          {{ $t("inventory.card.no_history") }}
        </p>
        <template v-else>
          <!-- Phones: one block per check instead of a cramped table. -->
          <ul class="divide-y text-sm sm:hidden" :aria-label="$t('inventory.card.history')">
            <li v-for="ev in history" :key="ev.id" class="py-2">
              <p class="font-medium">
                {{ $t(`inventory.status.${ev.status}`) }}
                <span v-if="ev.reason" class="font-normal text-muted-foreground">
                  ({{ $t(`inventory.reason.${ev.reason}`) }})
                </span>
              </p>
              <p class="text-muted-foreground">
                {{ fmtDate(ev.createdAt, "short", "datetime") }} ·
                {{ ev.user?.name ?? $t("inventory.card.deleted_user") }}
              </p>
              <p v-if="ev.note" class="whitespace-pre-wrap break-words">{{ ev.note }}</p>
            </li>
          </ul>
          <table class="hidden w-full text-left text-sm sm:table">
            <caption class="sr-only">
              {{
                $t("inventory.card.history")
              }}
            </caption>
            <thead>
              <tr class="border-b text-muted-foreground">
                <th scope="col" class="py-1 pr-2 font-medium">{{ $t("inventory.card.col_date") }}</th>
                <th scope="col" class="py-1 pr-2 font-medium">{{ $t("inventory.card.col_result") }}</th>
                <th scope="col" class="py-1 pr-2 font-medium">{{ $t("inventory.card.col_by") }}</th>
                <th scope="col" class="py-1 font-medium">{{ $t("inventory.card.col_note") }}</th>
              </tr>
            </thead>
            <tbody>
              <tr v-for="ev in history" :key="ev.id" class="border-b last:border-0">
                <td class="whitespace-nowrap py-1 pr-2">{{ fmtDate(ev.createdAt, "short", "datetime") }}</td>
                <td class="py-1 pr-2">
                  {{ $t(`inventory.status.${ev.status}`) }}
                  <span v-if="ev.reason" class="text-muted-foreground"
                    >({{ $t(`inventory.reason.${ev.reason}`) }})</span
                  >
                </td>
                <td class="py-1 pr-2">{{ ev.user?.name ?? $t("inventory.card.deleted_user") }}</td>
                <td class="whitespace-pre-wrap break-words py-1">{{ ev.note }}</td>
              </tr>
            </tbody>
          </table>
        </template>
      </div>
    </div>
  </BaseCard>
</template>

<script setup lang="ts">
  import { ref } from "vue";
  import { useI18n } from "vue-i18n";
  import BaseCard from "@/components/Base/Card.vue";
  import { Badge } from "@/components/ui/badge";
  import { Button } from "@/components/ui/button";
  import { toast } from "@/components/ui/sonner";
  import MdiCheck from "~icons/mdi/check";
  import type { EntityOut, InventoryEventOut } from "~~/lib/api/types/data-contracts";

  const props = defineProps<{ entity: EntityOut }>();
  const emit = defineEmits<{ updated: [] }>();

  const { t } = useI18n();
  const api = useUserApi();
  const historyId = `inventory-history-${useId()}`;

  const busy = ref(false);
  const showHistory = ref(false);
  const historyLoading = ref(false);
  const history = ref<InventoryEventOut[]>([]);
  // A failed request is not an empty history.
  const historyFailed = ref(false);

  function statusVariant(s: string) {
    return s === "found" ? "default" : s === "missing" ? "destructive" : "secondary";
  }

  async function loadHistory() {
    historyLoading.value = true;
    historyFailed.value = false;
    try {
      const res = await api.items.inventory.history(props.entity.id);
      if (res.error || !res.data) {
        historyFailed.value = true;
        history.value = [];
      } else {
        history.value = res.data;
      }
    } catch (err) {
      console.error("loading the inventory history failed", err);
      historyFailed.value = true;
      history.value = [];
    } finally {
      historyLoading.value = false;
    }
  }

  async function toggleHistory() {
    showHistory.value = !showHistory.value;
    if (showHistory.value) await loadHistory();
  }

  async function markFound() {
    busy.value = true;
    try {
      const res = await api.items.inventory.record(props.entity.id, { status: "found" });
      if (res.error) {
        toast.error(t("inventory.toast.record_failed", { name: props.entity.name }));
        return;
      }
      toast.success(t("inventory.card.marked_found"));
      emit("updated");
      if (showHistory.value) await loadHistory();
    } finally {
      busy.value = false;
    }
  }
</script>
