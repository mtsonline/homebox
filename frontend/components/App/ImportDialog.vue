<template>
  <Dialog :dialog-id="DialogID.Import">
    <DialogContent>
      <DialogHeader>
        <DialogTitle>{{ $t("components.app.import_dialog.title") }}</DialogTitle>
        <DialogDescription> {{ $t("components.app.import_dialog.description") }} </DialogDescription>
      </DialogHeader>

      <div class="flex gap-2 rounded bg-destructive p-2 text-destructive-foreground shadow-lg">
        <svg
          xmlns="http://www.w3.org/2000/svg"
          class="mb-auto size-6 shrink-0 stroke-current"
          fill="none"
          viewBox="0 0 24 24"
        >
          <path
            stroke-linecap="round"
            stroke-linejoin="round"
            stroke-width="2"
            d="M12 9v2m0 4h.01m-6.938 4h13.856c1.54 0 2.502-1.667 1.732-3L13.732 4c-.77-1.333-2.694-1.333-3.464 0L3.34 16c-.77 1.333.192 3 1.732 3z"
          />
        </svg>
        <span class="text-sm">
          {{ $t("components.app.import_dialog.change_warning") }}
        </span>
      </div>

      <form class="flex flex-col gap-4" @submit.prevent="submitCsvFile">
        <p v-if="importError" class="break-words text-sm text-destructive" role="alert">{{ importError }}</p>
        <Input ref="importRef" type="file" accept=".csv,.tsv" @change="setFile" />

        <DialogFooter>
          <Button type="submit" :disabled="!importCsv || importLoading"> {{ $t("global.submit") }} </Button>
        </DialogFooter>
      </form>
    </DialogContent>
  </Dialog>
</template>

<script setup lang="ts">
  import { useI18n } from "vue-i18n";
  import { useDialog } from "@/components/ui/dialog-provider";
  import { DialogID } from "@/components/ui/dialog-provider/utils";
  import { toast } from "@/components/ui/sonner";
  import {
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
  } from "@/components/ui/dialog";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";

  const { t } = useI18n();

  const api = useUserApi();

  const importCsv = ref<File | undefined>(undefined);
  const importLoading = ref(false);
  const importError = ref("");
  const { closeDialog, registerOpenDialogCallback } = useDialog();
  const importRef = ref<HTMLInputElement>();
  const unregister = registerOpenDialogCallback(DialogID.Import, () => {
    importCsv.value = undefined;
    importError.value = "";
  });
  onUnmounted(unregister);

  function setFile(e: Event) {
    const result = e.target as HTMLInputElement;
    if (!result.files || result.files.length === 0) {
      return;
    }

    importCsv.value = result.files[0];
  }

  async function submitCsvFile() {
    if (!importCsv.value) {
      toast.error(t("components.app.import_dialog.toast.please_select_file"));
      return;
    }

    importLoading.value = true;
    importError.value = "";

    const { error, data } = await api.items
      .import(importCsv.value)
      .catch(error => ({ error, data: { error: String(error) } }));
    importLoading.value = false;

    if (error) {
      toast.error(t("components.app.import_dialog.toast.import_failed"));
      importError.value = (data as { error?: string })?.error ?? "";
      return;
    }

    // Reset
    closeDialog(DialogID.Import);
    importCsv.value = undefined;

    if (importRef.value) {
      importRef.value.value = "";
    }

    toast.success(t("components.app.import_dialog.toast.import_success"));
  }
</script>
