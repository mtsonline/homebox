import { useLocalStorage } from "@vueuse/core";

/**
 * Feedback after a scan, like at a supermarket checkout: a short beep and,
 * on phones that support it, a vibration.
 *
 * - success: one short high beep (item recorded)
 * - info: two quick beeps (location set, already checked)
 * - error: one low, longer tone (unknown code, wrong kind of label)
 *
 * Browsers only allow sound after a user gesture, so `unlockScanSound()` is
 * called from the click that starts the camera or submits a code; later
 * camera reads can then play sounds without another gesture.
 */
export type ScanFeedbackKind = "success" | "info" | "error";

let audio: AudioContext | null = null;

function context(): AudioContext | null {
  if (typeof window === "undefined") return null;
  if (!audio) {
    const Ctor =
      window.AudioContext ?? (window as unknown as { webkitAudioContext?: typeof AudioContext }).webkitAudioContext;
    if (!Ctor) return null;
    try {
      audio = new Ctor();
    } catch {
      return null;
    }
  }
  return audio;
}

/** Call from a click/keypress handler so later scans may play sounds. */
export function unlockScanSound() {
  const ctx = context();
  if (ctx && ctx.state === "suspended") void ctx.resume().catch(() => {});
}

function tone(ctx: AudioContext, freq: number, start: number, duration: number, type: OscillatorType) {
  const osc = ctx.createOscillator();
  const gain = ctx.createGain();
  osc.type = type;
  osc.frequency.value = freq;
  // Short attack/release so the beep does not click.
  const t0 = ctx.currentTime + start;
  gain.gain.setValueAtTime(0.0001, t0);
  gain.gain.exponentialRampToValueAtTime(0.15, t0 + 0.01);
  gain.gain.setValueAtTime(0.15, t0 + duration - 0.02);
  gain.gain.exponentialRampToValueAtTime(0.0001, t0 + duration);
  osc.connect(gain).connect(ctx.destination);
  osc.start(t0);
  osc.stop(t0 + duration + 0.02);
}

export function useScanFeedback() {
  /** Remembered per browser; users can switch the beep off. */
  const soundEnabled = useLocalStorage("homebox/inventory/scanSound", true);

  function signal(kind: ScanFeedbackKind) {
    if (soundEnabled.value) {
      const ctx = context();
      if (ctx && ctx.state === "running") {
        try {
          if (kind === "success") {
            tone(ctx, 2000, 0, 0.11, "square");
          } else if (kind === "info") {
            tone(ctx, 1500, 0, 0.07, "square");
            tone(ctx, 1500, 0.11, 0.07, "square");
          } else {
            tone(ctx, 280, 0, 0.32, "sawtooth");
          }
        } catch {
          // Sound is a nice-to-have; never break scanning over it.
        }
      }
    }
    try {
      navigator.vibrate?.(kind === "success" ? 60 : kind === "info" ? [40, 60, 40] : [120, 80, 120]);
    } catch {
      // ignore
    }
  }

  return { soundEnabled, signal };
}
