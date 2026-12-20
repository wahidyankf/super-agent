// Generate this machine's agent adapters when OpenCode loads this project and when it creates a session here. The script
// bounds its own wait, reports its failure as one warning, and exits 0, so nothing here waits for it.
import { execFile } from "node:child_process";
import { fileURLToPath } from "node:url";

const script = fileURLToPath(new URL("../../scripts/generate-local-adapters.sh", import.meta.url));

interface Events {
  readonly subscribe: (filter: { readonly types: readonly string[] }) => AsyncIterable<unknown>;
}

function warn(message: string): void {
  if (message !== "") {
    process.stderr.write(`${message}\n`);
  }
}

function report(error: unknown): void {
  warn(`warning: adapter generation stopped watching: ${String(error)}`);
}

const plugin = {
  id: "generate-adapters",
  setup: async ({ event }: { readonly event: Events }): Promise<void> => {
    let running = false;
    const finished = (error: { readonly message: string } | null, _stdout: string, stderr: string): void => {
      running = false;
      const message = stderr.trim();
      warn(message === "" ? (error?.message ?? "") : message);
    };
    const generate = (): void => {
      if (running) {
        return;
      }
      running = true;
      execFile("bash", [script], finished);
    };
    // OpenCode can create a project's first session before it loads the project's plugins, so loading generates too.
    generate();
    const watch = async (): Promise<void> => {
      try {
        for await (const _ of event.subscribe({
          types: ["session.created"],
        })) {
          generate();
        }
      } catch (error) {
        report(error);
      }
    };
    // The subscription runs for the session lifetime. Setup returns immediately; the watcher handles its own errors.
    void watch();
  },
};

export default plugin;
