import { HelperSupervisor } from "./src/supervisor.ts";
import type { PluginOptions } from "./src/config-sync.ts";

let activeSupervisor: HelperSupervisor | null = null;
let hooksRegistered = false;

function registerShutdownHooks(): void {
  if (hooksRegistered) return;
  hooksRegistered = true;

  const stop = () => {
    try {
      activeSupervisor?.stop();
    } catch {
      /* ignore */
    }
  };

  for (const sig of ["SIGTERM", "SIGINT"] as const) {
    try {
      process.once(sig, stop);
    } catch {
      /* ignore */
    }
  }
  try {
    process.once("exit", stop);
  } catch {
    /* ignore */
  }
}

// Magpie calls every exported function as a plugin; export ONLY this default plugin object.
export default {
  id: "magpie-perch",
  async server(_input: unknown, options: PluginOptions = {}) {
    if (process.platform !== "win32" && process.platform !== "darwin" && process.platform !== "linux") {
      console.error(`[magpie-perch] floating helper is inactive on ${process.platform}.`);
      return {};
    }

    registerShutdownHooks();
    if (activeSupervisor) {
      activeSupervisor.stop();
    }
    activeSupervisor = new HelperSupervisor({ initialOptions: options });
    activeSupervisor.start();
    return {};
  },
};
