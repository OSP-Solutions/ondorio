import { test } from "node:test";
import assert from "node:assert/strict";
import { readFileSync } from "node:fs";
import { classifyPrompt, classifyNormal } from "../import.js";

// testdata/classify-parity.json is shared with the server's Go test. The importer's keyword rules are coarser than the server's lexicon,
// so "unclassified" is allowed; contradicting the server is not.
const cases = JSON.parse(readFileSync(new URL("../../testdata/classify-parity.json", import.meta.url), "utf8"));

test("importer rules never contradict the server on the shared sentences", () => {
  const wrong = [];
  let agree = 0;
  for (const c of cases) {
    const got = c.variant === "code" ? classifyPrompt(c.text) : classifyNormal(c.text);
    if (got === c.task) agree++;
    else if (got && got !== "other") wrong.push(`${c.text} -> ${got} (server: ${c.task})`);
  }
  assert.deepEqual(wrong, []);
  assert.ok(agree >= Math.ceil(cases.length * 0.8), `importer agrees on ${agree} of ${cases.length}`);
});
