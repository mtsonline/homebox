<script setup lang="ts">
  import { computed, nextTick, ref, watch } from "vue";
  import { useI18n } from "vue-i18n";
  import BaseContainer from "@/components/Base/Container.vue";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Label } from "@/components/ui/label";
  import { Badge } from "@/components/ui/badge";
  import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
  import { toast } from "@/components/ui/sonner";
  import { DialogID, useDialog } from "@/components/ui/dialog-provider/utils";
  import LocationSelector from "~/components/Location/Selector.vue";
  import InventoryRetireDialog from "~/components/Inventory/RetireDialog.vue";
  import InventoryCodeScanner from "~/components/Inventory/CodeScanner.vue";
  import InventoryScanFeedback, { type ScanFeedback } from "~/components/Inventory/ScanFeedback.vue";
  import { Switch } from "@/components/ui/switch";
  import { useScanFeedback, type ScanFeedbackKind } from "~/composables/use-scan-feedback";
  import MdiQrcodeScan from "~icons/mdi/qrcode-scan";
  import MdiCheck from "~icons/mdi/check";
  import MdiHelpCircleOutline from "~icons/mdi/help-circle-outline";
  import MdiArchiveArrowDownOutline from "~icons/mdi/archive-arrow-down-outline";
  import MdiSkipNext from "~icons/mdi/skip-next";
  import MdiMapMarker from "~icons/mdi/map-marker";
  import MdiClipboardCheckOutline from "~icons/mdi/clipboard-check-outline";
  import {
    inventoryDueBefore,
    locationWithDescendants,
    useInventory,
    type InventoryDue,
    type InventoryStatus,
  } from "~/composables/use-inventory";
  import type { EntityOut, EntitySummary, InventoryCheck } from "~~/lib/api/types/data-contracts";
  import type { ItemsQuery } from "~~/lib/api/classes/items";
  import { useLocationStore } from "~~/stores/locations";

  definePageMeta({
    middleware: ["auth"],
  });

  const { t } = useI18n();
  useHead({ title: "HomeBox | " + t("menu.inventory") });

  const api = useUserApi();
  const route = useRoute();
  const router = useRouter();
  const confirm = useConfirm();
  const { openDialog } = useDialog();
  const { enabled, resolve } = useInventory();
  const locationStore = useLocationStore();
  const idBase = useId();
  const { soundEnabled, signal } = useScanFeedback();

  // ---------------------------------------------------------------------------
  // Setup: the run is defined by its filters, kept in the URL so it can be
  // resumed (reload, other device) without any server-side session.

  const DUE_CHOICES: InventoryDue[] = ["never", "1", "3", "6", "12", "custom", "missing", "all"];

  const formLocation = ref<EntitySummary | null>(null);
  const formDue = ref<InventoryDue>("never");
  const formSince = ref("");

  const runLocationId = computed(() => (typeof route.query.loc === "string" ? route.query.loc : ""));
  const runDue = computed<InventoryDue | null>(() => {
    const d = route.query.due;
    return typeof d === "string" && (DUE_CHOICES as string[]).includes(d) ? (d as InventoryDue) : null;
  });
  const runSince = computed(() => (typeof route.query.since === "string" ? route.query.since : ""));
  const running = computed(() => runDue.value !== null);

  // "Start inventory here" on a location page pre-selects that location.
  onMounted(async () => {
    const prefill = route.query.prefill;
    if (typeof prefill !== "string" || running.value) return;
    const res = await api.items.get(prefill);
    if (!res.error && res.data?.entityType?.isLocation) {
      formLocation.value = res.data as unknown as EntitySummary;
    }
  });

  // Picking the location by scanning its label (handy when you don't know
  // what it is called).
  const formScanOpen = ref(false);
  const formScanError = ref<string | null>(null);
  const formScanBusy = ref(false);
  const formScanPanelId = `${idBase}-start-scan`;
  /** Set when the location came from a scan, to show "now press Start". */
  const scannedLocationId = ref<string | null>(null);

  async function handleStartCode(raw: string) {
    if (formScanBusy.value) return;
    formScanBusy.value = true;
    formScanError.value = null;
    try {
      const { target, entities, failed } = await resolve(raw);
      const locations = entities.filter(e => e.entityType?.isLocation);
      const entity = locations.length === 1 ? locations[0]! : undefined;
      if (failed) {
        formScanError.value = t("inventory.scan.lookup_failed");
      } else if (target.kind === "not_countable") {
        formScanError.value = t("inventory.scan.not_countable");
      } else if (!entities.length) {
        formScanError.value = t("inventory.scan.not_found");
      } else if (locations.length > 1) {
        formScanError.value = t("inventory.start.scan_several_locations");
      } else if (!entity) {
        formScanError.value = t("inventory.start.scan_not_location", { name: entities[0]!.name });
      } else {
        // Only selects the location, like picking it from the list; the
        // inventory starts with "Start" (so the due filter can still be set).
        formLocation.value = entity as unknown as EntitySummary;
        scannedLocationId.value = entity.id;
        formScanOpen.value = false;
        signal("success");
        announce(t("inventory.start.scan_selected_next", { location: entity.name }));
        return;
      }
      signal("error");
      announce(formScanError.value);
    } finally {
      formScanBusy.value = false;
    }
  }

  function toggleFormScan() {
    formScanOpen.value = !formScanOpen.value;
    formScanError.value = null;
  }

  function start() {
    if (formDue.value === "custom" && !formSince.value) {
      toast.error(t("inventory.start.custom_date_required"));
      return;
    }
    void router.push({
      query: {
        due: formDue.value,
        ...(formLocation.value ? { loc: formLocation.value.id } : {}),
        ...(formDue.value === "custom" ? { since: formSince.value } : {}),
      },
    });
  }

  function newRun() {
    void router.push({ query: {} });
  }

  // ---------------------------------------------------------------------------
  // Run state

  type RunResult = { status: InventoryStatus; name: string; id: string; moved?: boolean };

  const loading = ref(false);
  const items = ref<EntitySummary[]>([]);
  const results = ref<Record<string, RunResult>>({});
  /** Open items that someone else checked or changed while this run was open. */
  const changedElsewhere = ref<Record<string, { id: string; name: string }>>({});
  /** The list query of the current run, to read the items' current state on Finish. */
  let runQuery: ItemsQuery | null = null;
  const currentId = ref<string | null>(null);
  const scopeLocation = ref<{ id: string; name: string } | null>(null);
  /** Where the user says they are standing; used for "move here". */
  const hereLocation = ref<{ id: string; name: string } | null>(null);
  const movePrompt = ref<{ entity: EntityOut; from: string } | null>(null);
  /** Entities a shared code names, when the scan can't tell which one is meant. */
  const choices = ref<(EntityOut | EntitySummary)[]>([]);
  const announcement = ref("");
  const busy = ref(false);
  const finished = ref(false);
  /** Changes with each (re)loaded run; answers for an earlier run are ignored. */
  let runGeneration = 0;

  const openItems = computed(() => items.value.filter(i => !results.value[i.id] && !changedElsewhere.value[i.id]));
  const doneList = computed(() => Object.values(results.value));
  const current = computed(() => openItems.value.find(i => i.id === currentId.value) ?? openItems.value[0] ?? null);
  const counts = computed(() => {
    const c = { found: 0, missing: 0, retired: 0, moved: 0, elsewhere: Object.keys(changedElsewhere.value).length };
    for (const r of doneList.value) {
      c[r.status]++;
      if (r.moved) c.moved++;
    }
    return c;
  });
  const total = computed(() => items.value.length);
  const doneInList = computed(() => items.value.length - openItems.value.length);
  const progress = computed(() => (total.value ? Math.round((doneInList.value / total.value) * 100) : 100));

  function announce(msg: string) {
    // Clear first so repeating the same text is announced again.
    announcement.value = "";
    void nextTick(() => (announcement.value = msg));
  }

  async function loadRun() {
    if (!running.value) return;
    const generation = ++runGeneration;
    loading.value = true;
    finished.value = false;
    results.value = {};
    changedElsewhere.value = {};
    runQuery = null;
    currentId.value = null;
    movePrompt.value = null;
    choices.value = [];

    try {
      if (locationStore.tree === null) {
        await locationStore.refreshTree();
      }

      let parentIds: string[] | undefined;
      scopeLocation.value = null;
      if (runLocationId.value) {
        parentIds = locationWithDescendants(locationStore.tree, runLocationId.value);
        const loc = await api.items.get(runLocationId.value);
        if (!loc.error && loc.data) {
          scopeLocation.value = { id: loc.data.id, name: loc.data.name };
        }
      }
      hereLocation.value = scopeLocation.value;

      // Only send filters that are set; undefined would end up as the
      // literal string "undefined" in the query.
      const query: ItemsQuery = { orderBy: "location" };
      if (parentIds) query.parentIds = parentIds;
      const dueBefore = inventoryDueBefore(runDue.value!, runSince.value);
      if (dueBefore) query.inventoryDueBefore = dueBefore;
      if (runDue.value === "missing") query.inventoryStatus = ["missing"];
      const res = await api.items.getAll(query);
      if (generation !== runGeneration) return;
      if (res.error || !res.data) {
        toast.error(t("inventory.toast.load_failed"));
        items.value = [];
        return;
      }
      runQuery = query;
      items.value = res.data.items;
    } finally {
      if (generation === runGeneration) loading.value = false;
    }
  }

  watch(
    () => [runDue.value, runLocationId.value, runSince.value],
    () => {
      if (running.value) {
        void loadRun();
      } else {
        runGeneration++;
        items.value = [];
        results.value = {};
        changedElsewhere.value = {};
        runQuery = null;
        finished.value = false;
      }
    },
    { immediate: true }
  );

  function nextAfter(id: string) {
    const idx = openItems.value.findIndex(i => i.id === id);
    const next = openItems.value[idx + 1] ?? openItems.value.find(i => i.id !== id) ?? null;
    currentId.value = next?.id ?? null;
    return next;
  }

  /** Records a check and updates the run. Returns the updated entity or null. */
  async function record(
    entity: { id: string; name: string },
    check: InventoryCheck,
    opts: { silent?: boolean; onConflict?: () => void } = {}
  ): Promise<EntityOut | null> {
    const generation = runGeneration;
    const res = await api.items.inventory.record(entity.id, check);
    // Saved, but the run it belongs to was left or replaced meanwhile.
    if (generation !== runGeneration) return null;
    // A conditional check (ifUnchangedSince) that a change overtook.
    if (res.error && res.status === 409 && opts.onConflict) {
      opts.onConflict();
      return null;
    }
    if (res.error || !res.data) {
      toast.error(t("inventory.toast.record_failed", { name: entity.name }));
      return null;
    }

    const wasCurrent = current.value?.id === entity.id;
    const next = wasCurrent ? nextAfter(entity.id) : current.value;
    results.value = {
      ...results.value,
      [entity.id]: { id: entity.id, name: entity.name, status: check.status },
    };
    if (changedElsewhere.value[entity.id]) {
      const { [entity.id]: _checkedHere, ...rest } = changedElsewhere.value;
      changedElsewhere.value = rest;
    }

    if (!opts.silent) {
      const status = t(`inventory.status.${check.status}`);
      announce(
        next
          ? t("inventory.announce.recorded_next", { name: entity.name, status, next: next.name })
          : t("inventory.announce.recorded", { name: entity.name, status })
      );
    }
    return res.data;
  }

  async function markCurrent(status: "found" | "missing") {
    if (!current.value || busy.value) return;
    busy.value = true;
    try {
      const out = await record(current.value, { status });
      if (out && status === "found") offerMove(out);
    } finally {
      busy.value = false;
    }
  }

  function skipCurrent() {
    if (!current.value) return;
    const next = nextAfter(current.value.id);
    if (next) announce(t("inventory.announce.current", { name: next.name }));
  }

  function retire(entity: { id: string; name: string }) {
    openDialog(DialogID.InventoryRetire, {
      params: { entity: { id: entity.id, name: entity.name } },
      onClose: async check => {
        if (!check) return;
        busy.value = true;
        try {
          await record(entity, check);
        } finally {
          busy.value = false;
        }
      },
    });
  }

  // ---------------------------------------------------------------------------
  // Moving a found item to where the user is standing

  function offerMove(entity: EntityOut) {
    movePrompt.value = null;
    if (!hereLocation.value) return;
    const storedAt = entity.location?.id;
    if (storedAt === hereLocation.value.id) return;
    movePrompt.value = { entity, from: entity.location?.name ?? t("inventory.move.no_location") };
  }

  async function moveHere() {
    const prompt = movePrompt.value;
    const here = hereLocation.value;
    if (!prompt || !here) return;
    const res = await api.items.patch(prompt.entity.id, { id: prompt.entity.id, parentId: here.id });
    if (res.error) {
      toast.error(t("inventory.toast.move_failed"));
      return;
    }
    const r = results.value[prompt.entity.id];
    if (r) results.value = { ...results.value, [r.id]: { ...r, moved: true } };
    movePrompt.value = null;
    announce(t("inventory.announce.moved", { name: prompt.entity.name, location: here.name }));
  }

  // ---------------------------------------------------------------------------
  // Scanning: camera or typed/hardware scanner input

  const runScanner = ref<InstanceType<typeof InventoryCodeScanner> | null>(null);

  /** Result of the last scan, shown at the top of the scan card. */
  const feedback = ref<ScanFeedback | null>(null);
  let feedbackId = 0;

  /** Shows, announces and signals (beep/vibration) the result of a scan. */
  function scanResult(kind: ScanFeedbackKind, title: string, detail?: string) {
    feedback.value = { id: ++feedbackId, kind, title, detail };
    signal(kind);
    announce([title, detail].filter(Boolean).join(" "));
  }

  async function handleCode(raw: string) {
    if (!raw.trim() || busy.value) return;
    busy.value = true;
    choices.value = [];
    try {
      const generation = runGeneration;
      const { target, entities, failed } = await resolve(raw);
      if (generation !== runGeneration) return;
      if (failed) {
        scanResult("error", t("inventory.scan.lookup_failed"));
        return;
      }
      if (target.kind === "not_countable") {
        scanResult("error", t("inventory.scan.not_countable"));
        return;
      }
      if (!entities.length) {
        scanResult("error", t("inventory.scan.not_found"));
        return;
      }
      // A shared code: the one still open in this run, else ask.
      const open = entities.filter(e => items.value.some(i => i.id === e.id) && !results.value[e.id]);
      const entity = entities.length === 1 ? entities[0]! : open.length === 1 ? open[0]! : null;
      if (!entity) {
        choices.value = open.length ? open : entities;
        scanResult("info", t("inventory.scan.choose"));
        return;
      }
      await checkEntity(entity, generation);
    } finally {
      busy.value = false;
    }
  }

  async function chooseEntity(entity: EntityOut | EntitySummary) {
    if (busy.value) return;
    busy.value = true;
    choices.value = [];
    try {
      await checkEntity(entity, runGeneration);
    } finally {
      busy.value = false;
    }
  }

  async function checkEntity(entity: EntityOut | EntitySummary, generation: number) {
    if (entity.entityType?.isLocation) {
      hereLocation.value = { id: entity.id, name: entity.name };
      movePrompt.value = null;
      scanResult("info", t("inventory.announce.here", { location: entity.name }));
      return;
    }

    if (results.value[entity.id]) {
      scanResult("info", t("inventory.announce.already", { name: entity.name }));
      return;
    }

    // Items outside this list (not due, other location) are checked too;
    // they show up in the done list but don't change the progress.
    const inList = items.value.some(i => i.id === entity.id);
    const out = await record(entity, { status: "found" }, { silent: true });
    if (generation !== runGeneration) return;
    if (!out) {
      scanResult("error", t("inventory.toast.record_failed", { name: entity.name }));
      return;
    }
    const next = current.value;
    scanResult(
      "success",
      t("inventory.announce.scanned", { name: entity.name }),
      [
        inList ? "" : t("inventory.announce.not_in_list"),
        next ? t("inventory.announce.current", { name: next.name }) : "",
      ]
        .filter(Boolean)
        .join(" ")
    );
    offerMove(out);
  }

  // ---------------------------------------------------------------------------
  // Finishing

  /**
   * A time from the API as sent (full precision). A Date would lose the
   * sub-millisecond part, which only makes the server refuse the check.
   */
  function asTime(v: Date | string): string {
    return typeof v === "string" ? v : v.toISOString();
  }

  /**
   * Sets aside the open items that someone else checked or changed since the
   * run was loaded: they are left as they are. Returns false when the current
   * state could not be read.
   */
  async function setAsideChangedItems(generation: number): Promise<boolean> {
    if (!runQuery) return false;
    const res = await api.items.getAll(runQuery);
    if (generation !== runGeneration) return false;
    if (res.error || !res.data) return false;
    const now = new Map(res.data.items.map(i => [i.id, i]));
    const changed = { ...changedElsewhere.value };
    for (const item of openItems.value) {
      const fresh = now.get(item.id);
      // Gone from the selection, checked, edited or moved (also with its
      // container, which changes its location): someone else took care of it.
      if (
        !fresh ||
        asTime(fresh.updatedAt) !== asTime(item.updatedAt) ||
        (fresh.location?.id ?? null) !== (item.location?.id ?? null)
      ) {
        changed[item.id] = { id: item.id, name: item.name };
      }
    }
    changedElsewhere.value = changed;
    return true;
  }

  async function finish() {
    if (busy.value) return;
    // No scans while the question is open: an item checked meanwhile would
    // otherwise be marked missing from the list taken here.
    busy.value = true;
    try {
      const generation = runGeneration;
      if (openItems.value.length > 0) {
        if (!(await setAsideChangedItems(generation))) {
          if (generation === runGeneration) {
            const msg = t("inventory.finish.state_failed");
            toast.error(msg);
            announce(msg);
          }
          return;
        }
      }
      const count = openItems.value.length;
      if (count > 0) {
        const { isCanceled } = await confirm.open(t("inventory.finish.confirm_missing", { count }));
        if (isCanceled || generation !== runGeneration) return;
        const failed: string[] = [];
        // Still unchecked at this point (the list can have changed while the
        // question was open). Each is only marked while the item is unchanged
        // since the run was loaded; the server refuses it otherwise.
        for (const item of [...openItems.value]) {
          if (results.value[item.id]) continue;
          const out = await record(
            item,
            {
              status: "missing",
              ifUnchangedSince: asTime(item.updatedAt),
            },
            {
              silent: true,
              onConflict: () => {
                changedElsewhere.value = { ...changedElsewhere.value, [item.id]: { id: item.id, name: item.name } };
              },
            }
          );
          if (generation !== runGeneration) return;
          if (!out && !changedElsewhere.value[item.id]) failed.push(item.name);
        }
        if (failed.length > 0) {
          // The run stays open: the failed items are still in the list and
          // "Finish" can be pressed again.
          const msg = t("inventory.finish.some_failed", { count: failed.length, names: failed.join(", ") });
          toast.error(msg);
          announce(msg);
          return;
        }
      }
      runScanner.value?.stopCamera();
      finished.value = true;
      const elsewhere = Object.keys(changedElsewhere.value).length;
      announce(
        elsewhere > 0
          ? `${t("inventory.finish.done")} ${t("inventory.finish.changed_elsewhere", { count: elsewhere })}`
          : t("inventory.finish.done")
      );
    } finally {
      busy.value = false;
    }
  }

  const summaryHeading = ref<HTMLElement | null>(null);
  watch(finished, async f => {
    if (f) {
      await nextTick();
      summaryHeading.value?.focus();
    }
  });

  function fmtLastChecked(item: EntitySummary) {
    return item.lastInventoriedAt ? fmtDate(item.lastInventoriedAt, "relative") : t("inventory.never");
  }

  function thumb(item: EntitySummary) {
    const id = item.thumbnailId ?? item.imageId;
    return id ? api.authURL(`/entities/${item.id}/attachments/${id}`) : null;
  }

  function statusVariant(s: InventoryStatus) {
    return s === "found" ? "default" : s === "missing" ? "destructive" : "secondary";
  }
</script>

<template>
  <BaseContainer id="inventory-page" class="flex flex-col gap-6">
    <InventoryRetireDialog />

    <header class="flex flex-wrap items-center justify-between gap-2">
      <h1 class="flex items-center gap-2 text-2xl font-semibold leading-none tracking-tight">
        <MdiClipboardCheckOutline aria-hidden="true" />
        {{ $t("menu.inventory") }}
      </h1>
      <Button v-if="running" variant="outline" size="sm" @click="newRun">{{ $t("inventory.new_run") }}</Button>
    </header>

    <div v-if="!enabled" class="rounded-md border bg-card p-4 text-sm text-muted-foreground">
      {{ $t("inventory.disabled") }}
      <NuxtLink to="/collection/settings" class="font-medium underline">{{ $t("inventory.disabled_link") }}</NuxtLink>
    </div>

    <!-- Setup -->
    <section
      v-else-if="!running"
      class="flex max-w-xl flex-col gap-4 rounded-md border bg-card p-4"
      :aria-labelledby="`${idBase}-start`"
    >
      <h2 :id="`${idBase}-start`" class="text-lg font-semibold">{{ $t("inventory.start.title") }}</h2>
      <ol class="list-inside list-decimal space-y-1 text-sm">
        <li>{{ $t("inventory.start.step_location") }}</li>
        <li>{{ $t("inventory.start.step_due") }}</li>
        <li>{{ $t("inventory.start.step_start") }}</li>
      </ol>
      <p class="text-sm text-muted-foreground">{{ $t("inventory.start.description") }}</p>

      <form class="flex flex-col gap-4" @submit.prevent="start">
        <div class="flex flex-col gap-2">
          <LocationSelector v-model="formLocation" :label="$t('inventory.start.location')" />
          <p class="px-1 text-xs text-muted-foreground">{{ $t("inventory.start.location_hint") }}</p>
          <p
            v-if="formLocation && scannedLocationId === formLocation.id"
            class="rounded-md border-2 border-primary bg-primary/15 p-3 text-sm"
          >
            {{ $t("inventory.start.scan_selected_next", { location: formLocation.name }) }}
          </p>
          <div>
            <Button
              type="button"
              variant="outline"
              size="sm"
              :aria-expanded="formScanOpen"
              :aria-controls="formScanPanelId"
              @click="toggleFormScan"
            >
              <MdiQrcodeScan class="mr-2" aria-hidden="true" />
              {{ formScanOpen ? $t("inventory.start.scan_close") : $t("inventory.start.scan_location") }}
            </Button>
          </div>
          <div v-if="formScanOpen" :id="formScanPanelId" class="flex flex-col gap-3 rounded-md border p-3">
            <div
              v-if="formScanError"
              class="rounded-md border border-destructive bg-destructive/10 p-3 text-sm"
              role="alert"
            >
              {{ formScanError }}
            </div>
            <InventoryCodeScanner
              :label="$t('inventory.start.scan_label')"
              :submit-label="$t('inventory.start.scan_submit')"
              :hint="$t('inventory.start.scan_hint')"
              :busy="formScanBusy"
              start-camera
              @code="handleStartCode"
            />
          </div>
        </div>

        <div class="flex flex-col gap-1.5">
          <Label :for="`${idBase}-due`" class="px-1">{{ $t("inventory.start.due") }}</Label>
          <Select v-model="formDue">
            <SelectTrigger :id="`${idBase}-due`" class="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              <SelectItem v-for="d in DUE_CHOICES" :key="d" :value="d">{{ $t(`inventory.due.${d}`) }}</SelectItem>
            </SelectContent>
          </Select>
        </div>

        <div v-if="formDue === 'custom'" class="flex flex-col gap-1.5">
          <Label :for="`${idBase}-since`" class="px-1">{{ $t("inventory.start.since") }}</Label>
          <Input :id="`${idBase}-since`" v-model="formSince" type="date" required />
        </div>

        <div>
          <Button type="submit" class="w-full sm:w-auto">{{ $t("inventory.start.submit") }}</Button>
        </div>
      </form>
    </section>

    <!-- Run -->
    <template v-else>
      <p v-if="loading" class="text-sm text-muted-foreground">{{ $t("global.loading") }}</p>

      <template v-else-if="!finished">
        <section class="flex flex-col gap-2" :aria-labelledby="`${idBase}-progress`">
          <h2 :id="`${idBase}-progress`" class="sr-only">{{ $t("inventory.progress.title") }}</h2>
          <p class="text-sm">
            {{ $t("inventory.progress.text", { done: doneInList, total }) }}
            <span v-if="scopeLocation" class="text-muted-foreground">
              · {{ $t("inventory.progress.scope", { location: scopeLocation.name }) }}
            </span>
            <span class="text-muted-foreground"> · {{ $t(`inventory.due.${runDue}`) }}</span>
          </p>
          <div
            class="h-2 w-full overflow-hidden rounded-full bg-secondary"
            role="progressbar"
            :aria-valuenow="doneInList"
            aria-valuemin="0"
            :aria-valuemax="total"
            :aria-label="$t('inventory.progress.title')"
          >
            <div class="h-full bg-primary transition-all" :style="{ width: `${progress}%` }" />
          </div>
        </section>

        <div class="grid gap-6 lg:grid-cols-2">
          <!-- Scan -->
          <section
            class="flex min-w-0 flex-col gap-3 rounded-md border bg-card p-4"
            :aria-labelledby="`${idBase}-scan`"
          >
            <h2 :id="`${idBase}-scan`" class="text-lg font-semibold">{{ $t("inventory.scan.title") }}</h2>

            <p class="flex items-center gap-1 text-sm">
              <MdiMapMarker class="size-4 shrink-0" aria-hidden="true" />
              <span v-if="hereLocation">{{ $t("inventory.scan.here", { location: hereLocation.name }) }}</span>
              <span v-else class="text-muted-foreground">{{ $t("inventory.scan.here_unknown") }}</span>
            </p>

            <InventoryScanFeedback :feedback="feedback" />

            <ul v-if="choices.length" class="flex flex-col gap-2" :aria-label="$t('inventory.scan.choose')">
              <li v-for="c in choices" :key="c.id">
                <Button variant="outline" class="w-full justify-start" :disabled="busy" @click="chooseEntity(c)">
                  {{ c.name }}
                  <span v-if="c.parent" class="ml-2 text-muted-foreground">({{ c.parent.name }})</span>
                </Button>
              </li>
            </ul>

            <div
              v-if="movePrompt && hereLocation"
              class="flex flex-col gap-2 rounded-md border bg-accent p-3 text-sm text-accent-foreground"
              role="group"
              :aria-label="$t('inventory.move.title')"
            >
              <p>
                {{
                  $t("inventory.move.question", {
                    name: movePrompt.entity.name,
                    from: movePrompt.from,
                    to: hereLocation.name,
                  })
                }}
              </p>
              <div class="flex gap-2">
                <Button size="sm" @click="moveHere">{{ $t("inventory.move.confirm") }}</Button>
                <Button size="sm" variant="ghost" @click="movePrompt = null">{{ $t("inventory.move.dismiss") }}</Button>
              </div>
            </div>

            <InventoryCodeScanner
              ref="runScanner"
              :label="$t('inventory.scan.code_label')"
              :submit-label="$t('inventory.scan.code_submit')"
              :hint="$t('inventory.scan.code_hint')"
              :busy="busy"
              :signal="feedback"
              @code="handleCode"
            />

            <div class="flex items-center gap-2">
              <Switch :id="`${idBase}-sound`" v-model="soundEnabled" />
              <Label :for="`${idBase}-sound`">{{ $t("inventory.scan.sound") }}</Label>
            </div>
          </section>

          <!-- Current item -->
          <section
            class="flex min-w-0 flex-col gap-3 rounded-md border bg-card p-4"
            :aria-labelledby="`${idBase}-current`"
          >
            <h2 :id="`${idBase}-current`" class="text-lg font-semibold">{{ $t("inventory.current.title") }}</h2>

            <p v-if="!current" class="text-sm text-muted-foreground">{{ $t("inventory.current.none") }}</p>
            <template v-else>
              <div class="flex gap-3">
                <img
                  v-if="thumb(current)"
                  :src="thumb(current)!"
                  alt=""
                  class="size-24 shrink-0 rounded-md border object-cover"
                />
                <div class="min-w-0">
                  <h3 class="break-words text-base font-semibold">
                    <NuxtLink :to="entityPath(current)" class="hover:underline">{{ current.name }}</NuxtLink>
                  </h3>
                  <dl class="mt-1 grid grid-cols-[auto_minmax(0,1fr)] gap-x-2 break-words text-sm">
                    <template v-if="current.parent">
                      <dt class="text-muted-foreground">{{ $t("inventory.current.stored_in") }}</dt>
                      <dd>{{ current.parent.name }}</dd>
                    </template>
                    <template v-if="current.assetId && current.assetId !== '000-000'">
                      <dt class="text-muted-foreground">{{ $t("items.asset_id") }}</dt>
                      <dd class="font-mono">{{ current.assetId }}</dd>
                    </template>
                    <dt class="text-muted-foreground">{{ $t("inventory.last_checked") }}</dt>
                    <dd>{{ fmtLastChecked(current) }}</dd>
                    <template v-if="current.quantity > 1">
                      <dt class="text-muted-foreground">{{ $t("global.quantity") }}</dt>
                      <dd>{{ current.quantity }}</dd>
                    </template>
                  </dl>
                </div>
              </div>

              <div class="flex flex-wrap gap-2">
                <Button :disabled="busy" @click="markCurrent('found')">
                  <MdiCheck class="mr-1" aria-hidden="true" /> {{ $t("inventory.action.found") }}
                </Button>
                <Button variant="outline" :disabled="busy" @click="markCurrent('missing')">
                  <MdiHelpCircleOutline class="mr-1" aria-hidden="true" /> {{ $t("inventory.action.missing") }}
                </Button>
                <Button variant="outline" :disabled="busy" @click="retire(current)">
                  <MdiArchiveArrowDownOutline class="mr-1" aria-hidden="true" /> {{ $t("inventory.action.retire") }}
                </Button>
                <Button variant="ghost" :disabled="busy || openItems.length < 2" @click="skipCurrent">
                  <MdiSkipNext class="mr-1" aria-hidden="true" /> {{ $t("inventory.action.skip") }}
                </Button>
              </div>
            </template>
          </section>
        </div>

        <div class="grid gap-6 lg:grid-cols-2">
          <section class="min-w-0 rounded-md border bg-card p-4" :aria-labelledby="`${idBase}-open`">
            <h2 :id="`${idBase}-open`" class="mb-2 text-lg font-semibold">
              {{ $t("inventory.list.open", { count: openItems.length }) }}
            </h2>
            <p v-if="openItems.length === 0" class="text-sm text-muted-foreground">
              {{ $t("inventory.list.open_empty") }}
            </p>
            <ul v-else class="max-h-96 divide-y overflow-y-auto">
              <li v-for="item in openItems" :key="item.id">
                <button
                  type="button"
                  class="block min-h-11 w-full break-words rounded px-1 py-2 text-left text-sm hover:underline focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
                  :aria-current="current?.id === item.id ? 'true' : undefined"
                  :class="{ 'font-semibold': current?.id === item.id }"
                  @click="currentId = item.id"
                >
                  {{ item.name }}
                  <span v-if="item.parent" class="text-muted-foreground"> · {{ item.parent.name }}</span>
                </button>
              </li>
            </ul>
          </section>

          <section class="min-w-0 rounded-md border bg-card p-4" :aria-labelledby="`${idBase}-done`">
            <h2 :id="`${idBase}-done`" class="mb-2 text-lg font-semibold">
              {{ $t("inventory.list.done", { count: doneList.length }) }}
            </h2>
            <p v-if="doneList.length === 0" class="text-sm text-muted-foreground">
              {{ $t("inventory.list.done_empty") }}
            </p>
            <ul v-else class="max-h-96 divide-y overflow-y-auto">
              <li
                v-for="r in [...doneList].reverse()"
                :key="r.id"
                class="flex min-h-11 flex-wrap items-center justify-between gap-x-2 gap-y-1 py-2"
              >
                <NuxtLink :to="`/item/${r.id}`" class="min-w-0 break-words text-sm hover:underline">{{
                  r.name
                }}</NuxtLink>
                <span class="flex shrink-0 gap-1">
                  <Badge v-if="r.moved" variant="outline">{{ $t("inventory.status.moved") }}</Badge>
                  <Badge :variant="statusVariant(r.status)">{{ $t(`inventory.status.${r.status}`) }}</Badge>
                </span>
              </li>
            </ul>
          </section>
        </div>

        <div>
          <Button :disabled="busy" @click="finish">{{ $t("inventory.finish.button") }}</Button>
          <p v-if="openItems.length > 0" class="mt-1 text-xs text-muted-foreground">
            {{ $t("inventory.finish.hint", { count: openItems.length }) }}
          </p>
        </div>
      </template>

      <!-- Summary -->
      <section v-else class="flex flex-col gap-3 rounded-md border bg-card p-4" :aria-labelledby="`${idBase}-summary`">
        <h2 :id="`${idBase}-summary`" ref="summaryHeading" tabindex="-1" class="text-lg font-semibold outline-none">
          {{ $t("inventory.summary.title") }}
        </h2>
        <ul class="text-sm">
          <li>{{ $t("inventory.summary.found", { count: counts.found }) }}</li>
          <li>{{ $t("inventory.summary.missing", { count: counts.missing }) }}</li>
          <li>{{ $t("inventory.summary.retired", { count: counts.retired }) }}</li>
          <li v-if="counts.moved">{{ $t("inventory.summary.moved", { count: counts.moved }) }}</li>
          <li v-if="counts.elsewhere">{{ $t("inventory.summary.changed_elsewhere", { count: counts.elsewhere }) }}</li>
        </ul>
        <template v-if="counts.missing">
          <h3 class="font-medium">{{ $t("inventory.summary.missing_list") }}</h3>
          <ul class="list-inside list-disc text-sm">
            <li v-for="r in doneList.filter(x => x.status === 'missing')" :key="r.id">
              <NuxtLink :to="`/item/${r.id}`" class="hover:underline">{{ r.name }}</NuxtLink>
            </li>
          </ul>
        </template>
        <template v-if="counts.elsewhere">
          <h3 class="font-medium">{{ $t("inventory.summary.changed_elsewhere_list") }}</h3>
          <ul class="list-inside list-disc text-sm">
            <li v-for="r in Object.values(changedElsewhere)" :key="r.id">
              <NuxtLink :to="`/item/${r.id}`" class="hover:underline">{{ r.name }}</NuxtLink>
            </li>
          </ul>
        </template>
        <div>
          <Button variant="outline" @click="newRun">{{ $t("inventory.new_run") }}</Button>
        </div>
      </section>
    </template>

    <p class="sr-only" role="status" aria-live="polite">{{ announcement }}</p>
  </BaseContainer>
</template>
