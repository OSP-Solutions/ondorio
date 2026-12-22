# Installing Ondorio (for AI agents such as Cline)

Ondorio is a **remote** MCP server. Nothing to clone, build or install, and no API key or account is needed.

Add this to the MCP settings:

```json
{
  "mcpServers": {
    "ondorio": {
      "url": "https://ondorio.com/mcp",
      "type": "streamableHttp"
    }
  }
}
```

Transport: streamable HTTP. Authentication: none.

Tools: `ondorio_preflight` (look up what has worked on similar tasks), `ondorio_classify` (suggest a task type from one sentence), `ondorio_taxonomy` (allowed values), `ondorio_receipt` (record a finished task), `ondorio_outcome` (report what happened), `ondorio_register` (optional: create a random device key; cards are anonymous without one).

Data: tools receive only what the agent puts in a call: enums, numbers and an optional short note (max 280 characters). Do not send prompts, code, file paths or secrets. Privacy policy: https://ondorio.com/privacy

To check the install worked, call `ondorio_taxonomy`: it returns the allowed task types without writing anything.

Self-hosting the server (Docker, from a clone of the repo) is described in docs/self-hosting.md and at https://ondorio.com/self-host.

A stdio client is also available: `npx ondorio mcp`. The remote server above is the simpler option.
