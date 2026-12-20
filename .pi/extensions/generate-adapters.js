// Generate this machine's agent adapters when a Pi session starts. The script reports its own failure as one warning
// and exits 0, and a session start never fails because of it.
import { execFile } from "node:child_process";
import { fileURLToPath } from "node:url";
import { promisify } from "node:util";

const script = fileURLToPath(new URL("../../scripts/generate-local-adapters.sh", import.meta.url));

const run = promisify(execFile);

/**
 * @typedef {{ hasUI?: boolean, ui: { notify: (message: string, level: "warning") => void } }} Context
 * @typedef {{ on: (name: "session_start", handler: (event: unknown, ctx: Context) => Promise<void>) => void }} Pi
 */

/** @param {Pi} pi */
export default function registerGenerator(pi) {
  pi.on("session_start", async (_event, ctx) => {
    let warning = "";
    try {
      const { stderr } = await run("bash", [script], { timeout: 120_000 });
      warning = stderr.trim();
    } catch (error) {
      if (error !== null && typeof error === "object" && "stderr" in error && typeof error.stderr === "string") {
        warning = error.stderr.trim();
      }
    }
    if (warning !== "" && ctx.hasUI) {
      ctx.ui.notify(warning, "warning");
    }
  });
}
