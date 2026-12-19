# Listing Ondorio on the official MCP Registry

**Status (2026-12-19): published.** `com.ondorio/ondorio` 0.3.3 is active in the registry with icon and repository link, and `ondorio@0.3.3` is on npm. To change anything, bump the version in `registry/server.json` and `client/package.json`, publish npm first, then run login and publish together (the registry token expires quickly, and a new npm version can take a few minutes to become visible, which the publisher retries).

Prepared 2026-12-19 from https://modelcontextprotocol.io/registry (preview; check the quickstart if a command fails).

What is ready:
- `registry/server.json`: name `com.ondorio/ondorio`, remote `https://ondorio.com/mcp` (streamable HTTP) and the npm package `ondorio` 0.3.3 (stdio). Description is 91 characters (limit 100).
- `client/package.json`: version 0.3.3 and `"mcpName": "com.ondorio/ondorio"` (the registry checks the published npm package for this).
- Namespace proof for `com.ondorio` by the HTTP method: https://ondorio.com/.well-known/mcp-registry-auth is live (200, no redirect) and holds the public key.
- The matching private key is at `~/.config/ondorio-registry/private-key.hex` (mode 600, outside the repo). Never commit or share it.

## Steps (the user runs these; they were completed for 0.3.3)
1. Publish the npm package that carries `mcpName` (approve 2FA in the browser):
   ```bash
   cd <repo>/client && npm publish --access public
   ```
2. Install the publisher:
   ```bash
   brew install mcp-publisher
   ```
3. Validate the file:
   ```bash
   cd <repo>/registry && mcp-publisher validate
   ```
4. Log in with the domain key (HTTP method):
   ```bash
   mcp-publisher login http --domain ondorio.com --private-key "$(cat ~/.config/ondorio-registry/private-key.hex)"
   ```
5. Publish:
   ```bash
   mcp-publisher publish
   ```
6. Check: https://registry.modelcontextprotocol.io/v0/servers?search=ondorio

## Notes
- Versions are immutable once published; to change anything later, bump the version in `server.json` (and the npm version) and publish again.
- If step 4 fails with `token exchange failed with status 401`, the registry could not fetch the proof file: confirm `curl -i https://ondorio.com/.well-known/mcp-registry-auth` returns 200 with one line.
- Remote-only fallback: delete the `packages` block from `server.json` to skip step 1 (no npm republish needed).
- The registry verifies you control the `com.ondorio` namespace, not what the remote does. Keep `/trust` honest.
