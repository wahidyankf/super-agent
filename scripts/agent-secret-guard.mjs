// This repository endpoint owns secret classification. Global transports never import this module.
import { readFileSync, existsSync, realpathSync } from "node:fs";
import path from "node:path";
import { pathToFileURL } from "node:url";

/**
 * @param {string} reason
 * @returns {{hookSpecificOutput: {hookEventName: string, permissionDecision: string, permissionDecisionReason: string}}}
 */
function deny(reason) {
  return {
    hookSpecificOutput: { hookEventName: "PreToolUse", permissionDecision: "deny", permissionDecisionReason: reason },
  };
}
/**
 * @param {string} glob
 * @returns {RegExp}
 */
function pattern(glob) {
  const subtree = "/**";
  const nested = "**/";
  const recursive = "**";
  const directory = glob.endsWith(subtree);
  const expression = directory ? glob.slice(0, -subtree.length) : glob;
  let result = "^";
  for (let i = 0; i < expression.length; i++) {
    if (expression.startsWith(nested, i)) {
      result += "(?:.*/)?";
      i += nested.length - 1;
    } else if (expression.startsWith(recursive, i)) {
      result += ".*";
      i += recursive.length - 1;
    } else if (expression.charAt(i) === "*") {
      result += "[^/]*";
    } else if (expression.charAt(i) === "?") {
      result += "[^/]";
    } else {
      result += expression.charAt(i).replaceAll(/[.*+?^${}()|[\]\\]/gu, String.raw`\$&`);
    }
  }
  return new RegExp(`${result}${directory ? "(?:/.*)?" : ""}$`, "i");
}
/**
 * @param {string} filename
 * @returns {string}
 */
function physical(filename) {
  let parent = filename;
  while (!existsSync(parent)) {
    const next = path.dirname(parent);
    if (next === parent) {
      return filename;
    }
    parent = next;
  }
  return path.resolve(realpathSync(parent), path.relative(parent, filename));
}

/**
 * @param {unknown} value
 * @returns {value is Record<string, unknown>}
 */
function isRecord(value) {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

/**
 * @param {unknown} value
 * @returns {value is string[]}
 */
function isStringArray(value) {
  return Array.isArray(value) && value.every((item) => typeof item === "string");
}

/**
 * @param {unknown} payload
 * @param {unknown} policy
 * @param {string} root
 * @param {unknown} [effectKind]
 * @returns {ReturnType<typeof deny> | undefined}
 */
export function decide(payload, policy, root, effectKind = "dereference") {
  if (effectKind !== "namespace" && effectKind !== "dereference") {
    return deny("Invalid repository effect kind; tool refused.");
  }
  if (!isRecord(payload) || !isRecord(payload.tool_input) || typeof payload.tool_name !== "string") {
    return deny("Invalid repository policy invocation; tool refused.");
  }
  if (!isRecord(policy) || !isStringArray(policy.protected_paths) || !isStringArray(policy.allowed_paths)) {
    return deny("Repository secret policy is invalid; tool refused.");
  }
  const subtreePatterns = policy.protected_paths.filter((glob) => glob.endsWith("/**")).map((glob) => pattern(glob));
  const filePatterns = policy.protected_paths.filter((glob) => !glob.endsWith("/**")).map((glob) => pattern(glob));
  const allowedPatterns = policy.allowed_paths.map((glob) => pattern(glob));
  const input = payload.tool_input;
  /**
   * @param {string} filename
   * @returns {boolean}
   */
  const blocked = (filename) => {
    const workdir = input.workdir ?? root;
    if (typeof workdir !== "string") {
      throw new TypeError("Invalid tool working directory");
    }
    const absolute = path.resolve(workdir, filename);
    // Only the endpoint may supply validated internal namespace effects. Raw native/CLI calls dereference.
    const effect =
      effectKind === "namespace"
        ? path.resolve(physical(path.dirname(absolute)), path.basename(absolute))
        : physical(absolute);
    const candidates = [filename, path.relative(root, absolute), path.relative(root, effect)];
    return candidates.some(
      (candidate) =>
        subtreePatterns.some((glob) => glob.test(candidate)) ||
        (filePatterns.some((glob) => glob.test(candidate)) && !allowedPatterns.some((glob) => glob.test(candidate))),
    );
  };
  if (input.include_ignored_files === true && policy.protected_paths.length > 0) {
    return deny("Repository secret policy refuses searches that include ignored files.");
  }
  for (const filename of [
    payload.requested_path,
    payload.target_path,
    input.file_path,
    input.path,
    input.relative_path,
  ]) {
    if (typeof filename === "string" && blocked(filename)) {
      return deny("Repository secret policy refuses this protected path.");
    }
  }
  if (payload.tool_name === "Bash") {
    if (typeof input.command !== "string") {
      return deny("Invalid shell invocation; tool refused.");
    }
    // Metadata reveals filenames only. Chaining, redirection or substitution ends this carve-out.
    if (
      /^\s*(?:rtk\s+)?(?:\/[-\w/.]+\/)?git\s+(?:check-ignore|ls-files|status)\b[^\n;&|<>`$()]*$/u.test(input.command)
    ) {
      return;
    }
    // Bounded literal reference guard, including quoted snippets and assignments. It is not a shell AST.
    const text = input.command.replaceAll(/["']/gu, "");
    const tokens = text.split(/[\s;|&()=<>`,]+/u).filter(Boolean);
    if (tokens.some((token) => blocked(token))) {
      return deny("Repository secret policy refuses shell references to protected paths.");
    }
  }
}
const [, entry] = process.argv;
if (entry !== undefined && import.meta.url === pathToFileURL(entry).href) {
  let result;
  try {
    const root = realpathSync(path.resolve(path.dirname(entry), ".."));
    result = decide(
      JSON.parse(readFileSync(0, "utf8")),
      JSON.parse(readFileSync(path.resolve(root, ".agents/agent-policy.json"), "utf8")),
      root,
    );
  } catch {
    result = deny("Repository secret policy could not be loaded; tool refused.");
  }
  if (result) {
    process.stdout.write(`${JSON.stringify(result)}\n`);
  }
}
