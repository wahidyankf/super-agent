// Unit tests for scripts/lib/entry.mjs, which every thin entry script runs through. The script-test-layers-tests gate
// runs this file.
import assert from "node:assert/strict";
import { test } from "node:test";

import { runEntry } from "./lib/entry.mjs";

/** @returns {{process: {exitCode: number | undefined}}} A host whose process records the exit status. */
function fakeHost() {
  return { process: { exitCode: undefined } };
}

await test("the entry that is the program runs main on its host and keeps the exit status", () => {
  const host = fakeHost();
  /** @type {unknown[]} */
  const seen = [];
  const status = 3;
  runEntry(
    { main: true },
    (given) => {
      seen.push(given);
      return status;
    },
    host,
  );
  assert.deepEqual(seen, [host]);
  assert.equal(host.process.exitCode, status);
});

await test("an imported entry runs nothing and leaves the exit status alone", () => {
  const host = fakeHost();
  runEntry({ main: false }, () => assert.fail("main must not run"), host);
  assert.equal(host.process.exitCode, undefined);
});

await test("a Node.js that cannot say whether the entry is the program fails instead of passing silently", () => {
  const host = fakeHost();
  assert.throws(() => runEntry({}, () => assert.fail("main must not run"), host), /needs Node\.js 24\.2 or later/u);
});
