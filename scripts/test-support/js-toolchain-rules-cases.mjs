// Regression cases for each rule of the JavaScript toolchain check, run at two levels. Each case takes a small tracked
// tree that holds every rule, changes one thing, and expects exactly the findings that change earns.
// check-js-toolchain.test.mjs runs them on a tree held in memory, and check-js-toolchain.rules.integration.test.mjs on
// a temporary Git repository.
import assert from "node:assert/strict";
import { test } from "node:test";

const NODE = "24.24.0";
const DIGEST_LENGTH = 64;
const LONG_LINE = 121;
const TOO_DEEP = 18;
// The linters read a literal directive in this file as their own, so the fixtures build the word from two parts.
const DISABLE = ["oxlint", "disable"].join("-");

const PACKAGE = {
  devDependencies: { typescript: "7.0.2" },
  packageManager: "pnpm@12.29.0",
  scripts: { lint: "oxlint --type-aware --deny-warnings ." },
};
const TSCONFIG = { compilerOptions: { allowJs: true, checkJs: true, noUncheckedIndexedAccess: true, strict: true } };

/**
 * @param {unknown} value
 * @returns {string} A workflow or action file; JSON is YAML.
 */
function yaml(value) {
  return JSON.stringify(value);
}

/**
 * @param {readonly string[]} categories - The oxlint categories the checker requires.
 * @param {...string} rules - The lines of the top-level rules block.
 * @returns {string} An .oxlintrc.json with every category at error.
 */
function oxlintConfig(categories, ...rules) {
  return [
    "{",
    '  "categories": {',
    categories.map((category) => `    "${category}": "error"`).join(",\n"),
    "  },",
    '  "rules": {',
    ...rules,
    "  },",
    '  "overrides": []',
    "}",
    "",
  ].join("\n");
}

/**
 * @param {readonly string[]} categories - The oxlint categories the checker requires.
 * @returns {Readonly<Record<string, string>>} A tree that holds every rule.
 */
export function ruleTree(categories) {
  return {
    ".mise.toml": `[tools]\nnode = "${NODE}"\npnpm = "12.29.0"\n`,
    ".oxlintrc.json": oxlintConfig(categories),
    "package.json": JSON.stringify(PACKAGE),
    "pnpm-lock.yaml": "",
    "pnpm-workspace.yaml": "minimumReleaseAge: 10080\n",
    "repo-config.yml": "gates:\n  entries:\n    - id: js-typecheck\n",
    "tsconfig.json": JSON.stringify(TSCONFIG),
  };
}

/**
 * Runs every rule case at one level.
 * @param {(files: Record<string, string>) => {status: number | null, stdout: string, stderr: string}} run - Runs the
 *   checker on a repository that tracks exactly these files.
 * @param {readonly string[]} categories - The oxlint categories the checker requires.
 */
export async function rulesCases(run, categories) {
  const TREE = ruleTree(categories);
  /**
   * @param {...string} rules
   * @returns {string}
   */
  const oxlint = (...rules) => oxlintConfig(categories, ...rules);

  /**
   * @param {Readonly<Record<string, string | null>>} [changes]
   * @returns {string[]} The findings of the tree with the changes, or none when the checker passes. A null change leaves
   *   that file out.
   */
  function findings(changes = {}) {
    /** @type {Record<string, string>} */
    const files = {};
    for (const [name, text] of Object.entries({ ...TREE, ...changes })) {
      if (text !== null) {
        files[name] = text;
      }
    }
    const result = run(files);
    const reported = result.stderr.split("\n").filter((line) => line !== "");
    assert.equal(result.status, reported.length === 0 ? 0 : 1, result.stderr);
    if (result.status === 0) {
      assert.match(result.stdout, /^js-toolchain: rules .* hold.*tracked files\n$/u);
    }
    return reported;
  }

  const WORKFLOW = ".github/workflows/ci.yml";

  /**
   * @param {readonly unknown[]} steps
   * @param {Readonly<Record<string, unknown>>} [job] - Other keys of the job.
   * @returns {Record<string, string>} A tree change holding one workflow with one job of these steps.
   */
  function workflow(steps, job = {}) {
    return { [WORKFLOW]: yaml({ jobs: { test: { ...job, steps } }, on: "push" }) };
  }

  const PROVISION = { uses: "jdx/mise-action@0000000000000000000000000000000000000000" };
  const RETIRE = { run: 'python3 -I -B scripts/retire_ci_node_npm.py "$(command -v mise)"', shell: "bash" };

  /**
   * @param {string} install - The run text of the step after the retirement step.
   * @returns {string[]} The findings of a job that provisions Node.js, retires npm, then runs the install text.
   */
  function provisioned(install) {
    return findings(workflow([PROVISION, RETIRE, { run: install }]));
  }

  const NO_FROZEN = `rule 4: ${WORKFLOW} job test does not run pnpm install --frozen-lockfile directly after the retirement step`;
  const VERDICTS = {
    form: [`rule 4: ${WORKFLOW} runs pnpm install --frozen-lockfile in a form other than one simple command`],
    npm: [`rule 4: ${WORKFLOW} runs npm or yarn`],
    ok: [],
    unfrozen: [`rule 4: ${WORKFLOW} installs without --frozen-lockfile`],
    unreadable: [`rule 4: ${WORKFLOW} runs a shell command string the checker cannot read`],
  };

  /**
   * One test per verdict: every command of the list earns that verdict as the run text of a workflow step.
   * @param {keyof typeof VERDICTS} verdict
   * @param {string} about
   * @param {readonly string[]} runs
   */
  async function commands(verdict, about, runs) {
    await test(`${about}: ${verdict}`, () => {
      for (const command of runs) {
        assert.deepEqual(findings(workflow([{ run: command }])), VERDICTS[verdict], JSON.stringify(command));
      }
    });
  }

  await test("the minimal tree holds every rule", () => {
    assert.deepEqual(findings(), []);
  });

  await test("the package pins and the lint script are required", () => {
    assert.deepEqual(findings({ "package.json": "{}" }), [
      "rule 1: package.json packageManager must name one exact pnpm version",
      "rule 7: the lint script must pass --type-aware and --deny-warnings",
      "rule 15: devDependencies must pin typescript to one exact version for the type-check gate",
      "rule 6: .mise.toml pins pnpm to a version other than packageManager in package.json",
    ]);
  });

  await test("retired version files, lockfiles, formatters, and volta are refused", () => {
    const pkg = { ...PACKAGE, devDependencies: { prettier: "3.0.0", typescript: "7.0.2" }, volta: { node: NODE } };
    assert.deepEqual(
      findings({
        ".node-version": NODE,
        ".nvmrc": NODE,
        ".prettierrc": "{}",
        "npm-shrinkwrap.json": "{}",
        "package-lock.json": "{}",
        "package.json": JSON.stringify(pkg),
        "yarn.lock": "",
      }),
      [
        "rule 2: package-lock.json is tracked",
        "rule 2: yarn.lock is tracked",
        "rule 2: npm-shrinkwrap.json is tracked",
        "rule 6: package.json has a volta field",
        "rule 6: .nvmrc is tracked",
        "rule 6: .node-version is tracked",
        "rule 9: devDependencies names prettier, a formatter or linter the convention retires",
        "rule 9: .prettierrc configures a formatter or linter the convention retires",
      ],
    );
  });

  await test("the lockfile and the release age setting are required", () => {
    assert.deepEqual(findings({ "pnpm-lock.yaml": null, "pnpm-workspace.yaml": null }), [
      "rule 2: pnpm-lock.yaml is not tracked",
      "rule 3: pnpm-workspace.yaml must set minimumReleaseAge to 10080",
    ]);
  });

  await test("the mise pins are required, exact, and within 120 columns", () => {
    assert.deepEqual(findings({ ".mise.toml": null }), ["rule 6: .mise.toml is not tracked"]);
    assert.deepEqual(findings({ ".mise.toml": '[tools]\nnode = "24"\n' }), [
      "rule 6: .mise.toml must pin node to one exact version",
    ]);
    const long = `#${"x".repeat(LONG_LINE - 1)}`;
    assert.deepEqual(findings({ ".mise.toml": `[tools]\nnode = "${NODE}"\npnpm = "1.0.0"\n${long}\n` }), [
      "rule 6: .mise.toml pins pnpm to a version other than packageManager in package.json",
      "rule 6: .mise.toml:4 runs past 120 columns",
    ]);
  });

  await test("the type-check configuration and its gate are required", () => {
    assert.deepEqual(findings({ "tsconfig.json": null }), ["rule 15: tsconfig.json is not tracked"]);
    assert.deepEqual(findings({ "repo-config.yml": "gates: {}\n", "tsconfig.json": "{}" }), [
      "rule 15: tsconfig.json must set compilerOptions.allowJs to true",
      "rule 15: tsconfig.json must set compilerOptions.checkJs to true",
      "rule 15: tsconfig.json must set compilerOptions.strict to true",
      "rule 15: tsconfig.json must set compilerOptions.noUncheckedIndexedAccess to true",
      "rule 15: repo-config.yml has no js-typecheck gate entry",
    ]);
  });

  await test("the oxlint configuration is required with every category at error", () => {
    assert.deepEqual(findings({ ".oxlintrc.json": null }), ["rule 7: .oxlintrc.json is not tracked"]);
    assert.deepEqual(
      findings({ ".oxlintrc.json": "{}\n" }),
      categories.map((category) => `rule 7: the oxlint category ${category} is not error`),
    );
    assert.deepEqual(findings({ ".oxlintrc.json": oxlint().replace('"perf": "error"', '"perf": "warn"') }), [
      "rule 7: the oxlint category perf is not error",
    ]);
  });

  /**
   * @param {readonly string[]} rules - The lines of the rules block.
   * @param {string} problem - The finding on the line of the rule that is off, without its place.
   * @returns {void}
   */
  function assertOffRule(rules, problem) {
    const config = oxlint(...rules);
    const line = config.split("\n").findIndex((text) => text.includes('"off"')) + 1;
    assert.deepEqual(findings({ ".oxlintrc.json": config }), [`rule 13: .oxlintrc.json:${line} ${problem}`], config);
  }

  await test("an off rule needs a class heading that reaches it", () => {
    const rule = '    "no-ternary": "off"';
    const none = "turns a rule off with no class heading above it";
    assertOffRule(["", rule], none);
    assertOffRule(['    "eqeqeq": "error",', rule], none);
    assert.deepEqual(
      findings({ ".oxlintrc.json": `// why\n{ "no-ternary": "off" }\n` }).at(-1),
      `rule 13: .oxlintrc.json:2 ${none}`,
    );
  });

  await test("a heading that names no class governs nothing", () => {
    const config = oxlint("    // (z) no such class", "    // why", '    "no-ternary": "off"');
    const lines = config.split("\n");
    const heading = lines.indexOf("    // (z) no such class") + 1;
    const off = lines.indexOf('    "no-ternary": "off"') + 1;
    assert.deepEqual(findings({ ".oxlintrc.json": config }), [
      `rule 13: .oxlintrc.json:${heading} opens a heading that is not one of the classes (a) to (e)`,
      `rule 13: .oxlintrc.json:${off} turns a rule off with no class heading above it`,
    ]);
  });

  await test("an off rule needs one reason line directly above it", () => {
    assertOffRule(["    // (a) heading", '    "no-ternary": "off"'], "has no one-line reason directly above it");
    assertOffRule(
      ["    // (a) heading", "    // why", "    // and more", '    "no-ternary": "off"'],
      "has a reason that runs past one line",
    );
    const grouped = oxlint("    // (a) heading", "    // why", '    "a": "off",', "    // why not", '    "b": "off"');
    assert.deepEqual(findings({ ".oxlintrc.json": grouped }), []);
  });

  await test("a class (c) rule is allowed only in a scoped override", () => {
    assertOffRule(
      ["    // (c) heading", "    // why", '    "no-ternary": "off"'],
      "is a class (c) rule outside a scoped override",
    );
    const scoped = oxlint().replace(
      '"overrides": []',
      [
        '"overrides": [',
        "    {",
        '      "files": ["scripts/**"],',
        '      "rules": {',
        "        // (c) heading",
        "        // why",
        '        "no-ternary": "off"',
        "      }",
        "    }",
        "  ]",
      ].join("\n"),
    );
    assert.deepEqual(findings({ ".oxlintrc.json": scoped }), []);
  });

  await test("suppression files and bare disable directives are refused", () => {
    assert.deepEqual(
      findings({
        "bare.js": `// ${DISABLE}\n`,
        "eslint-suppressions.json": "{}",
        "reasoned.ts": `// ${DISABLE}-next-line no-console -- the reason\n`,
      }),
      [
        "rule 8: bare.js:1 is a disable directive without one rule and a reason",
        "rule 8: eslint-suppressions.json is a bulk suppression or baseline file",
      ],
    );
  });

  await test("a Dockerfile names the pinned official Node image with a valid digest", () => {
    const digest = `sha256:${"a".repeat(DIGEST_LENGTH)}`;
    assert.deepEqual(findings({ Dockerfile: `FROM node:${NODE}-slim@${digest} AS build\nFROM build\n` }), []);
    assert.deepEqual(findings({ Dockerfile: `FROM node\nFROM docker.io/library/node:${NODE}@sha256:short\n` }), [
      "rule 14: Dockerfile:1 names node, not the .mise.toml node version",
      "rule 14: Dockerfile:2 has an invalid Node image SHA-256 digest",
    ]);
    assert.deepEqual(findings({ ".mise.toml": null, Dockerfile: `FROM node:${NODE}\n` }), [
      "rule 6: .mise.toml is not tracked",
      `rule 14: Dockerfile:1 names node:${NODE}, not the .mise.toml node version`,
    ]);
  });

  await commands("unreadable", "a quote, substitution, or expansion that never closes", [
    "echo `date",
    "echo $(date",
    "echo $(echo 'a",
    "echo ${HOME",
    "echo $'open",
    "echo 'open",
    'echo "open',
    'echo "${"',
    "cat <<EOF\n$(pnpm install\nEOF",
    "((a + '1",
    '(( "1 ',
    '(( "$(" ))',
  ]);

  await commands("unreadable", "shell strings nested past the depth bound", [
    `${"eval ".repeat(TOO_DEEP)}pnpm install`,
  ]);

  await commands("unreadable", "a shell or substitution that reads commands the checker cannot see", [
    "curl example.test | sh",
    'sh -c "$SCRIPT" && echo done; $PM install | bash -s',
  ]);

  await commands("unfrozen", "an install the parser must find past quoting", [
    "echo `echo \\`; pnpm install`",
    String.raw`echo $'it\'s' && pnpm install`,
    "echo cost$; pnpm install",
    "cat <<EOF\n$(pnpm install)\nEOF",
    "cat <<-EOF\n\tdata\n\tEOF\npnpm install",
    "echo x &> log; pnpm install",
    "echo x &>> log; pnpm install",
    "((pnpm install",
    "((pnpm install) )",
    "echo $((1 + 2)) && (( x = '2' )) && pnpm install",
    '(( x = "\\"1" + \\2 ))\npnpm install',
    'echo "a \\\nb" && pnpm install',
  ]);

  await commands("ok", "text that only looks like an install", [
    "cat <<EOF\n\\$(pnpm install)\nEOF",
    "cat <<'EOF'\npnpm install\nEOF",
    "cat <<EOF\npnpm install",
    "echo a#b # pnpm install",
  ]);

  await commands("unfrozen", "an install behind a wrapper", [
    "timeout -- 5 pnpm install",
    "timeout -v -k 1 5m pnpm install",
    "nice -n 5 pnpm install",
    "nice -- pnpm install",
    "flock lock.file pnpm install",
    "flock -n -w 5 lock.file pnpm install",
    "flock -- lock.file pnpm install",
    "flock -w 5 -c 'pnpm install' lock.file",
    "watch -n 5 pnpm install",
    "watch -- pnpm install",
    "env --split-string='pnpm install'",
    "env -S'pnpm install'",
    "env -i -S 'pnpm install'",
    "npx -y -p tool pnpm install",
    "npx -- pnpm install",
    "npx --yes -c 'pnpm install'",
    "npx --call='pnpm install'",
    "mise x python --command='pnpm install'",
    "pnpm -C app exec -r pnpm install",
    "corepack -q pnpm@12 install",
  ]);

  await commands("ok", "a wrapper or launcher with no command to run", [
    "timeout -k",
    "nohup",
    "flock -n",
    "watch -d",
    "env -i -u HOME",
    "npx -y",
    "mise -q",
    "mise exec python -- echo",
    "pnpm",
    "pnpm exec",
    "pnpm -r",
    "corepack",
    "corepack enable",
  ]);

  await commands("npm", "an npm install", ["npm ci", "true && npm --prefix app i"]);

  await commands("unfrozen", "a pnpm install whose flags do not keep the lockfile frozen", [
    "pnpm with current install",
    "pnpm --hoist=maybe install",
    "pnpm it --hoist=deep --frozen-lockfile",
    "pnpm it --link-workspace-packages=rolling --frozen-lockfile",
    "pnpm it --save-workspace-protocol=rolling --frozen-lockfile",
    "pnpm it '-r\nx' --frozen-lockfile",
    "pnpm i --config.frozen-lockfile=false --frozen-lockfile=false",
  ]);

  await commands("ok", "a pnpm install whose options are all known and keep the lockfile frozen", [
    "pnpm it --link-workspace-packages=deep --frozen-lockfile",
    "pnpm it --config.save-workspace-protocol=rolling --frozen-lockfile",
    "pnpm it --save-workspace-protocol=true --frozen-lockfile",
    "pnpm it --hoist false --frozen-lockfile",
    "pnpm it --hoist --frozen-lockfile",
    "pnpm with next install",
  ]);

  await test("the frozen install after a retirement is one canonical command", () => {
    for (const install of [
      "pnpm install --frozen-lockfile",
      "CI=1 corepack pnpm install --frozen-lockfile",
      "bash -c 'pnpm install --frozen-lockfile'",
    ]) {
      assert.deepEqual(provisioned(install), [], install);
    }
    for (const install of ["CI=1", '"$PM" install --frozen-lockfile', "echo 'open"]) {
      assert.ok(provisioned(install).includes(NO_FROZEN), install);
    }
  });

  await test("a frozen install nested past the depth bound is not canonical", () => {
    let nested = "pnpm install --frozen-lockfile";
    for (let depth = 0; depth < TOO_DEEP; depth += 1) {
      nested = `sh -c "${nested.replaceAll(/[\\"$`]/gu, String.raw`\$&`)}"`;
    }
    assert.deepEqual(provisioned(nested), [NO_FROZEN, ...VERDICTS.unreadable]);
  });

  await test("a mise exec of Node.js provisions it, and its shell string is read", () => {
    assert.deepEqual(findings(workflow([{ run: "mise -q exec node@24 -c 'pnpm install'" }])), [
      `rule 4: ${WORKFLOW} job test provisions Node.js without the npm and npx retirement step directly after it`,
      NO_FROZEN,
      ...VERDICTS.unfrozen,
    ]);
  });

  /**
   * @param {string} step - One step in YAML flow style, which may merge the anchors below.
   * @returns {string[]} The findings of a workflow holding that step.
   */
  function merged(step) {
    return findings({
      [WORKFLOW]: [
        "x-unfrozen: &unfrozen { run: pnpm install }",
        "x-frozen: &frozen { run: pnpm install --frozen-lockfile }",
        "on: push",
        "jobs:",
        "  test:",
        "    steps:",
        `      - ${step}`,
        "",
      ].join("\n"),
    });
  }

  await test("merge keys are resolved, and an earlier merged mapping wins", () => {
    assert.deepEqual(merged("{ <<: *unfrozen }"), VERDICTS.unfrozen);
    assert.deepEqual(merged("{ <<: [*frozen, *unfrozen] }"), []);
    assert.deepEqual(merged("{ <<: *unfrozen, run: echo }"), []);
  });

  await test("a composite action that a workflow or the actions folder names must have runs steps", () => {
    const empty = "name: x\n";
    assert.deepEqual(findings({ ".github/actions/bad/action.yml": empty }), [
      "rule 4: .github/actions/bad/action.yml is not a composite action with a runs mapping",
    ]);
    const uses = workflow([{ uses: "./tools/setup/" }, { uses: "./tools/one.yaml" }]);
    assert.deepEqual(findings({ ...uses, "tools/one.yaml": empty, "tools/setup/action.yml": empty }), [
      "rule 4: tools/setup/action.yml is not a composite action with a runs mapping",
    ]);
    assert.deepEqual(findings({ "vendor/action.yml": empty }), []);
  });
}
