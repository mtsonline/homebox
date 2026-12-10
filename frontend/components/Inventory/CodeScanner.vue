<template>
  <div class="flex flex-col gap-3">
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
        <Button type="button" variant="secondary" class="shrink-0" :disabled="busy || !code.trim()" @click="submit">
          {{ submitLabel }}
        </Button>
      </div>
      <p v-if="hint" :id="hintId" class="px-1 text-xs text-muted-foreground">{{ hint }}</p>
    </div>

    <Button type="button" variant="outline" class="w-full" :aria-pressed="cameraOn" @click="cameraOn = !cameraOn">
      <component :is="cameraOn ? MdiCameraOff : MdiCameraOutline" class="mr-2" aria-hidden="true" />
      {{ cameraOn ? $t("inventory.scan.camera_stop") : $t("inventory.scan.camera_start") }}
    </Button>
    <template v-if="cameraOn">
      <div v-if="cameraError" class="rounded-md border border-destructive bg-destructive/10 p-3 text-sm" role="alert">
        {{ cameraError }}
      </div>
      <video ref="video" :class="videoClass" poster="data:image/gif,AAAA" muted playsinline />
      <Select v-if="sources.length > 1" v-model="selectedSource">
        <SelectTrigger class="w-full" :aria-label="$t('scanner.select_video_source')">
          <SelectValue :placeholder="$t('scanner.select_video_source')" />
        </SelectTrigger>
        <SelectContent>
          <SelectItem v-for="s in sources" :key="s.deviceId" :value="s.deviceId">{{ s.label }}</SelectItem>
        </SelectContent>
      </Select>
    </template>
  </div>
</template>

<script setup lang="ts">
  import { ref } from "vue";
  import type { Result } from "@zxing/library";
  import { Button } from "@/components/ui/button";
  import { Input } from "@/components/ui/input";
  import { Label } from "@/components/ui/label";
  import { Select, SelectContent, SelectItem, SelectTrigger, SelectValue } from "@/components/ui/select";
  import MdiCameraOutline from "~icons/mdi/camera-outline";
  import MdiCameraOff from "~icons/mdi/camera-off";
  import { useCodeScanner } from "~/composables/use-code-scanner";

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
    }>(),
    { hint: "", busy: false, startCamera: false }
  );

  const emit = defineEmits<{ code: [code: string] }>();

  const id = useId();
  const inputId = `inventory-code-${id}`;
  const hintId = `inventory-code-hint-${id}`;

  // aspect-video is a valid utility the lint plugin does not know.
  const videoClass = "aspect-video max-h-[50vh] w-full rounded-lg bg-muted object-cover";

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
      if (text !== last.text || now - last.at > CAMERA_REPEAT_MS) {
        last = { text, at: now };
        emit("code", text);
      } else {
        last.at = now;
      }
      setTimeout(resume, 500);
    },
  });

  function submit() {
    const value = code.value;
    code.value = "";
    if (value.trim()) emit("code", value);
  }

  function stopCamera() {
    cameraOn.value = false;
  }

  function focus() {
    (inputRef.value?.$el as HTMLInputElement | undefined)?.focus?.();
  }

  defineExpose({ stopCamera, focus });
</script>
