import { vi } from "vitest";

// The interface language defaults to the browser's. Tests check English text on any machine.
vi.stubGlobal("navigator", { ...globalThis.navigator, language: "en-GB" });
