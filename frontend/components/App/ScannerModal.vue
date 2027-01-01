<template>
  <Dialog :dialog-id="DialogID.Scanner">
    <DialogScrollContent @open-auto-focus="focusCodeInput() && $event.preventDefault()">
      <DialogHeader>
        <DialogTitle>{{ t("scanner.title") }}</DialogTitle>
      </DialogHeader>
      <div>
        <!-- Foreground text reads well on the light red box in every theme except
             "coffee", whose foreground is too dark there; it keeps the red text. -->
        <div
          v-if="errorMessage"
          class="mb-5 flex items-center gap-2 rounded-md border border-destructive bg-destructive/10 p-4 text-foreground [.theme-coffee_&]:text-destructive"
          role="alert"
        >
          <MdiAlertCircleOutline class="shrink-0 text-destructive" aria-hidden="true" />
          <span class="text-sm font-medium">{{ errorMessage }}</span>
        </div>
        <div
          v-if="detectedBarcode"
          class="mb-5 flex flex-col items-center gap-2 rounded-md border border-accent-foreground bg-accent p-4 text-accent-foreground"
          role="alert"
        >
          <div class="flex">
            <MdiBarcode class="mr-2" />
            <span class="flex-1 text-center text-sm font-medium">
              {{ detectedBarcodeType }} {{ $t("scanner.barcode_detected_message") }}:
              <strong>{{ detectedBarcode }}</strong>
            </span>
          </div>

          <ButtonGroup>
            <Button type="submit" @click="handleButtonClick">
              {{ $t("scanner.barcode_fetch_data") }}
            </Button>
          </ButtonGroup>
        </div>
        <div v-if="matches" class="mb-5 flex flex-col gap-3 rounded-md border p-4 text-sm" role="alert">
          <template v-if="matches.length">
            <p>{{ t("scanner.multiple_matches") }}</p>
            <a
              v-for="match in matches"
              :key="match.id"
              :href="entityPath(match)"
              class="underline"
              @click.prevent="openEntity(match)"
            >
              {{ match.name }}
            </a>
          </template>
          <template v-else>
            <p>
              {{ t("scanner.unknown_code") }} <code class="break-all">{{ code }}</code>
            </p>
            <div class="flex flex-wrap gap-2">
              <Button size="sm" @click="createWithCode('item')">{{ t("scanner.create_item") }}</Button>
              <Button size="sm" variant="outline" @click="createWithCode('location')">
                {{ t("scanner.create_location") }}
              </Button>
            </div>
            <ItemSelector
              v-model="target"
              v-model:search="search.query.value"
              :label="t('scanner.assign_code')"
              :items="search.results.value"
              item-text="name"
              item-value="id"
              :is-loading="search.isLoading.value"
              :trigger-search="search.triggerSearch"
            />
            <Button size="sm" :disabled="!target || assigning" @click="assignCode">{{ t("global.save") }}</Button>
          </template>
        </div>
        <Button v-if="code && loading" variant="outline" class="mb-5 w-full" @click="reset">
          {{ t("scanner.scan_again") }}
        </Button>
        <!-- eslint-disable-next-line tailwindcss/no-custom-classname -->
        <video ref="video" class="aspect-video w-full rounded-lg bg-muted shadow" poster="data:image/gif,AAAA" />
        <div class="mt-4 flex flex-col gap-3">
          <Select v-model="selectedSource">
            <SelectTrigger class="w-full" :aria-label="t('scanner.select_video_source')">
              <SelectValue :placeholder="t('scanner.select_video_source')" />
            </SelectTrigger>
            <SelectContent>
              <SelectItem v-for="source in sources" :key="source.deviceId" :value="source.deviceId">
                {{ source.label }}
              </SelectItem>
            </SelectContent>
          </Select>
          <form v-if="externalCodesEnabled" class="flex gap-2" @submit.prevent="lookup(typedCode)">
            <Input
              id="scanner-code"
              v-model="typedCode"
              autocomplete="off"
              :aria-label="t('items.external_code')"
              :placeholder="t('items.external_code')"
            />
            <Button type="submit" variant="outline" :disabled="!typedCode.trim()">{{ t("global.search") }}</Button>
          </form>
          <Button v-if="!picking" variant="outline" class="w-full" @click="openArMode">
            <MdiCameraOutline class="mr-2" />
            {{ t("scanner_ar.ar_mode") }}
          </Button>
        </div>
      </div>
    </DialogScrollContent>
  </Dialog>
</template>

<script setup lang="ts">
  import { computed, ref, watch } from "vue";
  import { BarcodeFormat, BrowserMultiFormatReader, NotFoundException } from "@zxing/library";
  import { useI18n } from "vue-i18n";
  import { DialogID } from "@/components/ui/dialog-provider/utils";
  import { Dialog, DialogHeader, DialogScrollContent, DialogTitle } from "@/components/ui/dialog";
  import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
  import { Button, ButtonGroup } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { toast } from "@/components/ui/sonner";
  import ItemSelector from "~/components/Item/Selector.vue";
  import MdiBarcode from "~icons/mdi/barcode";
  import MdiAlertCircleOutline from "~icons/mdi/alert-circle-outline";
  import MdiCameraOutline from "~icons/mdi/camera-outline";
  import { useDialog } from "@/components/ui/dialog-provider";
  import type { EntitySummary } from "~~/lib/api/types/data-contracts";
  import { useEntityTypeStore } from "~~/stores/entityTypes";

  const { t } = useI18n();
  const api = useUserApi();
  const confirm = useConfirm();
  const entityTypes = useEntityTypeStore();
  const externalCodesEnabled = useExternalCodesEnabled();
  const { activeDialog, openDialog, closeDialog, registerOpenDialogCallback } = useDialog();
  const open = computed(() => activeDialog && activeDialog.value === DialogID.Scanner);

  const sources = ref<MediaDeviceInfo[]>([]);
  const selectedSource = ref<string | null>(null);
  const loading = ref(false);
  const video = ref<HTMLVideoElement>();
  const codeReader = new BrowserMultiFormatReader();
  const errorMessage = ref<string | null>(null);
  const detectedBarcode = ref<string>("");
  const detectedBarcodeType = ref<string>("");
  const picking = ref(false);
  const code = ref("");
  const typedCode = ref("");
  const matches = ref<EntitySummary[] | null>(null);
  const target = ref<EntitySummary | null>(null);
  const assigning = ref(false);
  const search = useItemSearch(api, { immediate: false });

  const LAST_USED_DEVICE_ID_KEY = "homebox:lastUsedDeviceId";

  const handleError = (error: unknown) => {
    console.error("Scanner error:", error);
    errorMessage.value = t("scanner.error");
  };

  const handleButtonClick = () => {
    openDialog(DialogID.ProductImport, { params: { barcode: detectedBarcode.value } });
  };

  const openArMode = () => {
    closeDialog(DialogID.Scanner);
    navigateTo("/scanner-ar");
  };

  const reset = () => {
    code.value = "";
    typedCode.value = "";
    matches.value = null;
    target.value = null;
    detectedBarcode.value = "";
    errorMessage.value = null;
    loading.value = false;
  };

  // === WHY: focusing on a phone opens the keyboard on top of the camera, so only do it with a mouse
  const focusCodeInput = () => {
    const input = matchMedia("(pointer: fine)").matches && document.getElementById("scanner-code");
    if (input) input.focus();
    return !!input;
  };
  watch(externalCodesEnabled, focusCodeInput, { flush: "post" });

  const entityPath = (entity: EntitySummary) => `/${entity.entityType?.isLocation ? "location" : "item"}/${entity.id}`;

  const openEntity = (entity: EntitySummary) => {
    closeDialog(DialogID.Scanner);
    navigateTo(entityPath(entity));
  };

  // === WHY: loading stays true until "scan again", so one code in front of the camera is one request
  const lookup = async (raw: string) => {
    const current = raw.trim();
    reset();
    loading.value = true;
    code.value = current;
    const link = isHomeboxLink(current) && parseScanResult(current);
    if (picking.value) {
      if (link) errorMessage.value = t("scanner.homebox_link");
      else closeDialog(DialogID.Scanner, current);
      return;
    }
    if (link) {
      closeDialog(DialogID.Scanner);
      navigateTo(link.pathname.replace(/[^a-zA-Z0-9-_/]/g, ""));
      return;
    }
    const { data, error } = await api.items.getByExternalCode(current).catch(error => ({ data: [], error }));
    if (code.value !== current) return;
    if (error) {
      handleError(error);
      return;
    }
    if (data.length === 1) {
      openEntity(data[0]!);
      return;
    }
    matches.value = data;
    if (!data.length && /^(\d{8}|\d{12,14})$/.test(current)) detectedBarcode.value = current;
    await entityTypes.ensureFetched();
    search.entityTypeIds.value = entityTypes.allTypes.map(type => type.id);
  };

  const createWithCode = (baseType: "item" | "location") => {
    openDialog(DialogID.CreateEntity, { params: { baseType, externalCode: code.value } });
  };

  const assignCode = async () => {
    const entity = target.value!;
    const externalCode = code.value;
    if (entity.externalCode) {
      const { isCanceled } = await confirm.open(
        t("scanner.replace_code", { name: entity.name, code: entity.externalCode })
      );
      if (isCanceled) return;
    }
    assigning.value = true;
    const { error, data } = await api.items
      .patch(entity.id, { id: entity.id, externalCode })
      .catch(error => ({ error, data: null }));
    assigning.value = false;
    if (error) {
      toast.error(withExternalCodeReason(t("items.toast.failed_save"), data));
      return;
    }
    toast.success(t("items.toast.item_saved"));
    if (code.value === externalCode) openEntity(entity);
    else await refreshNuxtData();
  };

  const startScanner = async () => {
    errorMessage.value = null;
    if (!(navigator && navigator.mediaDevices && "enumerateDevices" in navigator.mediaDevices)) {
      errorMessage.value = t("scanner.unsupported");
      return;
    }

    try {
      // Request camera permission first
      try {
        const stream = await navigator.mediaDevices.getUserMedia({ video: true });
        stream.getTracks().forEach(track => track.stop());
      } catch (err: unknown) {
        if (err instanceof Error && err.name === "NotAllowedError") {
          errorMessage.value = t("scanner.permission_denied");
          return;
        }
        throw err;
      }

      const devices = await codeReader.listVideoInputDevices();
      sources.value = devices;

      if (devices.length > 0) {
        let lastUsedDeviceId: string | null = null;
        try {
          lastUsedDeviceId = localStorage.getItem(LAST_USED_DEVICE_ID_KEY);
        } catch (e) {
          console.debug("failed to read selected camera", e);
        }

        selectedSource.value = devices[0]!.deviceId;
        for (const device of devices) {
          if (device.deviceId === lastUsedDeviceId) {
            selectedSource.value = device.deviceId;
            break;
          } else if (device.label.toLowerCase().includes("back")) {
            selectedSource.value = device.deviceId;
          }
        }
      } else {
        errorMessage.value = t("scanner.no_sources");
      }
    } catch (err) {
      handleError(err);
    }
  };

  const stopScanner = () => {
    codeReader.reset();
    sources.value = [];
    selectedSource.value = null;
    loading.value = false;
  };

  watch(open, async isOpen => {
    if (isOpen) {
      await startScanner();
    } else {
      reset();
      stopScanner();
    }
  });

  watch(selectedSource, async newSource => {
    if (!open.value || !newSource) return;
    codeReader.reset();

    try {
      localStorage.setItem(LAST_USED_DEVICE_ID_KEY, newSource);
    } catch (e) {
      console.warn("failed to persist selected camera", e);
    }

    try {
      await codeReader.decodeFromVideoDevice(newSource, video.value!, (result, err) => {
        if (result && !loading.value) {
          loading.value = true;
          if (externalCodesEnabled.value) {
            void lookup(result.getText());
            return;
          }
          try {
            const url = parseScanResult(result.getText());
            if (!url || !url.pathname.startsWith("/")) {
              throw new Error(t("scanner.invalid_url"));
            }
            const sanitizedPath = url.pathname.replace(/[^a-zA-Z0-9-_/]/g, "");
            closeDialog(DialogID.Scanner);
            navigateTo(sanitizedPath);
          } catch (err) {
            // Check if it's a barcode for a new element
            const bcfmt = result.getBarcodeFormat();

            switch (bcfmt) {
              case BarcodeFormat.EAN_13:
              case BarcodeFormat.UPC_A:
              case BarcodeFormat.UPC_E:
              case BarcodeFormat.UPC_EAN_EXTENSION:
                console.info("Barcode detected");
                detectedBarcode.value = result.getText();
                detectedBarcodeType.value = BarcodeFormat[bcfmt].replaceAll("_", "-");
                break;

              default:
                handleError(err);
            }

            loading.value = false;
          }
        }
        if (err && !(err instanceof NotFoundException)) {
          console.error(err);
          handleError(err);
        }
      });
    } catch (err) {
      handleError(err);
    }
  });

  const unregister = registerOpenDialogCallback(DialogID.Scanner, params => {
    picking.value = params?.pick ?? false;
  });

  onUnmounted(() => {
    unregister();
    stopScanner();
  });
</script>
