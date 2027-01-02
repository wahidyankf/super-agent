// How every thin entry script starts. An entry names its real seams and calls runEntry, so it holds no logic. Importing
// an entry runs nothing, which lets a unit test load it into its coverage figure.

/**
 * Runs main when the module that calls is the program, and keeps main's result as the exit status.
 * @template {{process: {exitCode?: number | string | null | undefined}}} H - The seams, which hold the process.
 * @param {{main?: boolean}} meta - The import.meta of the entry script.
 * @param {(host: H) => number} main - The program; it returns the exit status.
 * @param {H} host - The seams main runs on.
 */
export function runEntry(meta, main, host) {
  // An older Node.js leaves main undefined, which would read as an import, so every check would pass without running.
  if (meta.main === undefined) {
    throw new Error("this script needs Node.js 24.2 or later, which sets import.meta.main");
  }
  if (meta.main) {
    host.process.exitCode = main(host);
  }
}
