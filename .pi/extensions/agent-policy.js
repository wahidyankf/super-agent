// Pi's guard for this repository's protected paths. Every model tool call is judged by the repository's secret
// classification, scripts/agent-secret-guard.mjs, against .agents/agent-policy.json, and a call that cannot be judged is
// refused. It enforces no resource boundary: this repository tracks no compute guard hook for any harness. Adapted from
// the shared catalog (commit `3fc68b4`), whose extension asks a policy endpoint this repository does not have.
import { readFileSync, realpathSync } from "node:fs";
import { homedir } from "node:os";
import { join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

const guard = new URL("../../scripts/agent-secret-guard.mjs", import.meta.url);
// The spaces that Pi's tools read as a plain space.
const spaces = /[\u{a0}\u{2000}-\u{200a}\u{202f}\u{205f}\u{3000}]/gu;

// opened rewrites a path as Pi's tools do before they open it, so the classification judges the same file.
function opened(path) {
  const plain = path.replace(spaces, " ").replace(/^@/, "");
  if (plain === "~" || plain.startsWith("~/"))
    return join(homedir(), plain.slice(2));
  return plain.startsWith("file://") ? fileURLToPath(plain) : plain;
}

// The arguments that Pi's own tools declare. A call to one of them that carries any other argument is refused, so the
// policy judges the same call that Pi runs.
const declared = new Map([
  ["read", ["path", "offset", "limit"]],
  ["write", ["path", "content"]],
  ["edit", ["path", "edits"]],
  ["bash", ["command", "timeout"]],
  ["powershell", ["command", "timeout"]],
  [
    "grep",
    ["pattern", "path", "glob", "ignoreCase", "literal", "context", "limit"],
  ],
  ["find", ["pattern", "path", "limit"]],
  ["ls", ["path", "limit"]],
]);

// refusal is why the extension itself refuses a call, or "". grep runs only without an including glob; a glob that
// starts with ! only excludes.
function refusal(tool, input) {
  const known = declared.get(tool);
  const extra = known
    ? Object.keys(input).filter((name) => !known.includes(name))
    : [];
  if (extra.length)
    return (
      `Repository policy refuses arguments that Pi's ${tool} tool does not declare: ${extra.join(", ")}. ` +
      "Remove them."
    );
  const { glob } = input;
  const excludes =
    glob === undefined ||
    (typeof glob === "string" && (glob === "" || glob.startsWith("!")));
  return tool === "grep" && !excludes
    ? "Repository secret policy runs grep only without an including glob. " +
        "Narrow the search with path instead; a glob that starts with ! may exclude."
    : "";
}

// judge resolves with why the repository classification refuses the call, or "" when it may run. The classification is
// loaded for each call, so that a missing or broken file refuses instead of leaving Pi without a guard.
async function judge(cwd, tool, input) {
  try {
    const { decide } = await import(guard.href);
    const root = realpathSync(fileURLToPath(new URL("../", guard)));
    const policy = JSON.parse(
      readFileSync(new URL("../.agents/agent-policy.json", guard), "utf8"),
    );
    const judged = { ...input };
    if (typeof judged.path === "string")
      judged.path = resolve(cwd, opened(judged.path));
    const name = tool === "bash" || tool === "powershell" ? "Bash" : tool;
    const result = decide(
      { tool_name: name, tool_input: judged },
      policy,
      root,
    );
    return result?.hookSpecificOutput.permissionDecisionReason ?? "";
  } catch {
    return "Repository secret policy could not judge this call; tool refused.";
  }
}

export default function (pi) {
  pi.on("tool_call", async (event, ctx) => {
    const reason =
      refusal(event.toolName, event.input) ||
      (await judge(ctx.cwd, event.toolName, event.input));
    return reason ? { block: true, reason } : undefined;
  });
}
