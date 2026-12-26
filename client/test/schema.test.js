// The client's tools and the server's (testdata/tools-list.golden.json) must accept the same arguments, apart from the listed ones.
import test from "node:test";
import assert from "node:assert";
import { spawn } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

// filled in by the client itself, so not offered to the agent
const SERVER_ONLY = { ondorio_outcome: ["device_key", "source"] };

test("ondorio_outcome takes what the server takes", async () => {
  const cfg = fs.mkdtempSync(path.join(os.tmpdir(), "ondorio-schema-"));
  const child = spawn(process.execPath, [new URL("../ondorio.js", import.meta.url).pathname, "mcp"], { env: { ...process.env, XDG_CONFIG_HOME: cfg }, stdio: ["pipe", "pipe", "ignore"] });
  child.stdin.end(JSON.stringify({ jsonrpc: "2.0", id: 1, method: "tools/list" }) + "\n");
  let text = "";
  for await (const chunk of child.stdout) text += chunk;
  const mine = JSON.parse(text).result.tools;
  const server = JSON.parse(fs.readFileSync(new URL("../../testdata/tools-list.golden.json", import.meta.url), "utf8"));
  for (const [name, hidden] of Object.entries(SERVER_ONLY)) {
    const args = (list) => Object.keys(list.find((t) => t.name === name).inputSchema.properties);
    assert.deepStrictEqual(args(mine).sort(), args(server).filter((a) => !hidden.includes(a)).sort(), name);
  }
});
