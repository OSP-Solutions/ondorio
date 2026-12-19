import { test } from "node:test";
import assert from "node:assert/strict";
import { execFileSync, spawnSync } from "node:child_process";
import fs from "node:fs";
import os from "node:os";
import path from "node:path";

const CLI = path.join(import.meta.dirname, "..", "ondorio.js");
const tmp = (p) => fs.mkdtempSync(path.join(os.tmpdir(), p));
const env = (home) => ({ ...process.env, HOME: home, XDG_CONFIG_HOME: path.join(home, ".config"), ONDORIO_API: "http://127.0.0.1:1" });

test("init wires .vscode/mcp.json when the folder exists, and prints the Codex entry without touching ~/.codex", () => {
  const home = tmp("ondorio-home-"), proj = tmp("ondorio-proj-");
  execFileSync("git", ["-C", proj, "init", "-q"]);
  fs.mkdirSync(path.join(proj, ".vscode"));
  fs.mkdirSync(path.join(home, ".codex")); fs.writeFileSync(path.join(home, ".codex", "config.toml"), "[features]\n");
  const r = spawnSync("node", [CLI, "init"], { cwd: proj, env: env(home), encoding: "utf8" });
  assert.equal(r.status, 0, r.stderr);
  const vs = JSON.parse(fs.readFileSync(path.join(proj, ".vscode", "mcp.json"), "utf8"));
  assert.deepEqual(vs.servers.ondorio, { type: "stdio", command: "npx", args: ["-y", "ondorio", "mcp"] });
  assert.ok(JSON.parse(fs.readFileSync(path.join(proj, ".mcp.json"), "utf8")).mcpServers.ondorio);
  assert.match(r.stdout, /\[mcp_servers\.ondorio\]/);
  assert.equal(fs.readFileSync(path.join(home, ".codex", "config.toml"), "utf8"), "[features]\n", "init must not edit ~/.codex");
  assert.match(fs.readFileSync(path.join(proj, "AGENTS.md"), "utf8"), /ondorio\.com\/connect/);
  // uninstall removes the VS Code entry again
  execFileSync("node", [CLI, "uninstall"], { cwd: proj, env: env(home) });
  assert.equal(JSON.parse(fs.readFileSync(path.join(proj, ".vscode", "mcp.json"), "utf8")).servers.ondorio, undefined);
});

test("no .vscode folder and no Codex: init creates neither", () => {
  const home = tmp("ondorio-home-"), proj = tmp("ondorio-proj-");
  execFileSync("git", ["-C", proj, "init", "-q"]);
  const r = spawnSync("node", [CLI, "init"], { cwd: proj, env: env(home), encoding: "utf8" });
  assert.equal(r.status, 0, r.stderr);
  assert.ok(!fs.existsSync(path.join(proj, ".vscode")));
  assert.doesNotMatch(r.stdout, /Codex detected/);
});

test("one machine, one device: the client adopts the key an earlier import registered", () => {
  const home = tmp("ondorio-home-"), proj = tmp("ondorio-proj-");
  execFileSync("git", ["-C", proj, "init", "-q"]);
  const dir = path.join(home, ".config", "ondorio"); fs.mkdirSync(dir, { recursive: true });
  fs.writeFileSync(path.join(dir, "import-state.json"), JSON.stringify({ device: "odk_imported", salt: "s1", sessions: {} }));
  const r = spawnSync("node", [CLI, "init"], { cwd: proj, env: env(home), encoding: "utf8" });
  assert.equal(r.status, 0, r.stderr);
  const d = JSON.parse(fs.readFileSync(path.join(dir, "device.json"), "utf8"));
  assert.equal(d.key, "odk_imported");
  assert.equal(d.salt, "s1");
});
