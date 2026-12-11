<template>
  <!--
    Visual result of the last scan. Screen readers get the same text from the
    page's live region, so this box is not announced again.
  -->
  <div
    v-if="feedback"
    :key="feedback.id"
    class="flex items-start gap-2 rounded-md border-2 p-3"
    :class="[flashClass, styles[feedback.kind].box]"
    data-testid="scan-feedback"
    :data-kind="feedback.kind"
  >
    <component :is="styles[feedback.kind].icon" class="mt-0.5 size-6 shrink-0" aria-hidden="true" />
    <div class="min-w-0">
      <p class="break-words text-base font-semibold">{{ feedback.title }}</p>
      <p v-if="feedback.detail" class="break-words text-sm">{{ feedback.detail }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
  import type { Component } from "vue";
  import MdiCheckCircle from "~icons/mdi/check-circle";
  import MdiInformation from "~icons/mdi/information";
  import MdiAlertCircle from "~icons/mdi/alert-circle";
  import type { ScanFeedbackKind } from "~/composables/use-scan-feedback";

  export type ScanFeedback = { id: number; kind: ScanFeedbackKind; title: string; detail?: string };

  defineProps<{ feedback: ScanFeedback | null }>();

  // Classes from the scoped styles below (kept out of the template so the
  // Tailwind lint does not flag them).
  const flashClass = "scan-feedback";

  const styles: Record<ScanFeedbackKind, { box: string; icon: Component }> = {
    success: { box: "border-primary bg-primary/15 text-foreground scan-feedback--success", icon: MdiCheckCircle },
    info: { box: "border-secondary bg-secondary/10 text-foreground scan-feedback--info", icon: MdiInformation },
    error: { box: "border-destructive bg-destructive/10 text-foreground scan-feedback--error", icon: MdiAlertCircle },
  };
</script>

<style scoped>
  /* A short flash when a new result appears (new key = new element). */
  @keyframes scan-flash {
    0% {
      transform: scale(1.03);
      box-shadow: 0 0 0 6px var(--scan-flash);
    }
    100% {
      transform: scale(1);
      box-shadow: 0 0 0 0 transparent;
    }
  }

  .scan-feedback {
    animation: scan-flash 0.6s ease-out;
  }

  .scan-feedback--success {
    --scan-flash: hsl(var(--primary) / 0.45);
  }

  .scan-feedback--info {
    --scan-flash: hsl(var(--secondary) / 0.45);
  }

  .scan-feedback--error {
    --scan-flash: hsl(var(--destructive) / 0.45);
  }

  @media (prefers-reduced-motion: reduce) {
    .scan-feedback {
      animation: none;
    }
  }
</style>
