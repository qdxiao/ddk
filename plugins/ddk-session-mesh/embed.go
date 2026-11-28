package ddkplugin

import "embed"

// Files is the complete plugin payload installed by `ddk install codex`.
//
//go:embed .codex-plugin/plugin.json .mcp.json hooks/hooks.json skills/ddk-session-collaboration/SKILL.md
var Files embed.FS
