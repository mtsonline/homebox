<template>
  <div class="flex flex-col gap-3">
    <!-- Camera first: the picture then sits right under the scan result. -->
    <Button type="button" variant="outline" class="w-full" :aria-pressed="cameraOn" @click="toggleCamera">
      <component :is="cameraOn ? MdiCameraOff : MdiCameraOutline" class="mr-2" aria-hidden="true" />
      {{ cameraOn ? $t("inventory.scan.camera_stop") : $t("inventory.scan.camera_start") }}
    </Button>
    <template v-if="cameraOn">
      <div v-if="cameraError" class="rounded-md border border-destructive bg-destructive/10 p-3 text-sm" role="alert">
        {{ cameraError }}
      </div>
      <!-- The frame lights up in the result's colour after each scan. -->
      <div class="rounded-xl border-4 transition-colors duration-300" :class="frameClass">
        <video ref="video" :class="videoClass" poster="data:image/gif,AAAA" muted playsinline />
      </div>
      <Select v-if="sources.length > 1" v-model="selectedSource">
        <SelectTrigger class="w-full" :aria-label="$t('scanner.select_video_source')">
          <SelectValue :placeholder="$t('scanner.select_video_source')" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="s in sources" :key="s.deviceId" :value="s.deviceId">{{ s.label }}</SelectItem>
        </SelectContent>
      </Select>
    </template>

    <!-- Not a <form>: this is also used inside the start form. -->
    <div class="flex flex-col gap-1.5">
      <Label :for="inputId" class="px-1">{{ label }}</Label>
      <div class="flex gap-2">
        <Input
          :id="inputId"
          ref="inputRef"
          v-model="code"
          class="min-w-0 font-mono"
          autocomplete="off"
          autocapitalize="off"
          spellcheck="false"
          :aria-describedby="hint ? hintId : undefined"
          @keydown.enter.prevent="submit"
        />
        <Button type="button" variant="secondary" class="shrink-0" :disabled="!code.trim()" @click="submit">
          {{ submitLabel }}
        </Button>
      </div>
      <p v-if="hint" :id="hintId" class="px-1 text-xs text-muted-foreground">{{ hint }}</p>
    </div>
  </div>
</template>

<script setup lang="ts">
  import { computed, onUnmounted, ref, watch } from "vue";
  import type { Result } from "@zxing/library";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Label } from "@/components/ui/label";
  import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
  import MdiCameraOutline from "~icons/mdi/camera-outline";
  import MdiCameraOff from "~icons/mdi/camera-off";
  import { useCodeScanner } from "~/composables/use-code-scanner";
  import { unlockScanSound, type ScanFeedbackKind } from "~/composables/use-scan-feedback";

  /**
   * Code entry for the inventory: a text field (typing, handheld scanners
   * that act as a keyboard) plus an optional camera. Emits each code once.
   */
  const props = withDefaults(
    defineProps<{
      label: string;
      submitLabel: string;
      hint?: string;
      busy?: boolean;
      /** Turn the camera on when the component appears. */
      startCamera?: boolean;
      /** Latest scan result; a new id flashes the camera frame. */
      signal?: { id: number; kind: ScanFeedbackKind } | null;
    }>(),
    { hint: "", busy: false, startCamera: false, signal: null }
  );

  const emit = defineEmits<{ code: [code: string] }>();

  const id = useId();
  const inputId = `inventory-code-${id}`;
  const hintId = `inventory-code-hint-${id}`;

  // aspect-video is a valid utility the lint plugin does not know.
  const videoClass = "block aspect-video max-h-[50vh] w-full rounded-lg bg-muted object-cover";

  const code = ref("");
  const cameraOn = ref(props.startCamera);
  const video = ref<HTMLVideoElement>();
  const inputRef = ref<{ $el?: HTMLElement } | null>(null);

  // A label stays in view for a while; ignore it until another code was read
  // or a few seconds passed.
  const CAMERA_REPEAT_MS = 4000;
  let last = { text: "", at: 0 };

  const {
    sources,
    selectedSource,
    errorMessage: cameraError,
    resume,
  } = useCodeScanner({
    video,
    active: cameraOn,
    onResult: (result: Result) => {
      const text = result.getText();
      const now = Date.now();
      if (props.busy) {
        // The previous code is still being handled: read this one again
        // later (it stays in view), without treating it as seen.
        setTimeout(resume, 500);
        return;
      }
      if (text !== last.text || now - last.at > CAMERA_REPEAT_MS) {
        last = { text, at: now };
        emit("code", text);
      } else {
        last.at = now;
      }
      setTimeout(resume, 500);
    },
  });

  // Flash the camera frame for a moment after each result.
  const flashKind = ref<ScanFeedbackKind | null>(null);
  let flashTimer: ReturnType<typeof setTimeout> | undefined;
  watch(
    () => props.signal?.id,
    () => {
      if (!props.signal) return;
      flashKind.value = props.signal.kind;
      clearTimeout(flashTimer);
      flashTimer = setTimeout(() => (flashKind.value = null), 900);
    }
  );
  onUnmounted(() => clearTimeout(flashTimer));
  const frameClass = computed(() =>
    flashKind.value === "success"
      ? "border-primary"
      : flashKind.value === "info"
        ? "border-secondary"
        : flashKind.value === "error"
          ? "border-destructive"
          : "border-transparent"
  );

  function toggleCamera() {
    // A click is a user gesture: allow scan beeps from now on.
    unlockScanSound();
    cameraOn.value = !cameraOn.value;
  }

  // Typed codes (also from handheld scanners, which type fast) wait while
  // the previous code is handled, so none is lost.
  const queue: string[] = [];
  function flushQueue() {
    if (props.busy) return;
    const next = queue.shift();
    if (next !== undefined) emit("code", next);
  }
  watch(
    () => props.busy,
    busy => {
      if (!busy) flushQueue();
    }
  );

  function submit() {
    unlockScanSound();
    const value = code.value;
    code.value = "";
    if (!value.trim()) return;
    queue.push(value);
    flushQueue();
  }

  function stopCamera() {
    cameraOn.value = false;
  }

  function focus() {
    (inputRef.value?.$el as HTMLInputElement | undefined)?.focus?.();
  }

  defineExpose({ stopCamera, focus });
</script>
