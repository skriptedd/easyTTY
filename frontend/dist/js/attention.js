// When a long job finishes while easyTTY is in the background, its taskbar
// button blinks until the window is in front again. The message itself is
// the usual toast, waiting in easyTTY.
import { api } from "./api.js";

let last = 0;

/** Blink the taskbar button – only when easyTTY is not the active window. */
export function attention() {
  if (document.hasFocus()) return;
  const now = Date.now();
  if (now - last < 2000) return; // one blink for a burst of events
  last = now;
  api.Attention().catch(() => {});
}
