# ddk

**Find, organize, and resume your Codex CLI and Claude Code sessions.**

[中文文档](README.zh-CN.md) · [CLI guide](指南.md) · [Desktop observer](cmd/ddk-desktop/README.md) · [MIT license](LICENSE)

When agent work spans many terminals and projects, session IDs are hard to remember. ddk adds names, tags, priorities, project grouping, and search so you can pick work back up.

## Start with the CLI

Requires Go 1.23.7 or newer and the `codex` or `claude` CLI you want to use.

```sh
git clone https://github.com/qdxiao/ddk.git
cd ddk
go build -o ddk .
./ddk --help
```

After publication:

```sh
go install github.com/qdxiao/ddk@latest
ddk sync
ddk list
ddk last
```

`sync` imports session metadata from your installed tools. `list` searches and selects sessions; `last` resumes recent work. See the [full command guide](README.zh-CN.md) for favorites, workflow status, project grouping, archive, and metadata export/import.

## Experimental Session Mesh

The bundled Codex plugin lets sessions in the same partition publish expertise profiles, delegate bounded tasks, submit results, and request review. Codex App sidebar sections define partition membership; sessions outside a custom section remain private. Capability checks and partition checks guard discovery and task operations.

```sh
ddk install codex
```

Installation registers a local plugin and, on macOS, a background LaunchAgent. Review the plugin hooks in Codex before use. See [installation and lifecycle details](README.zh-CN.md#session-mesh实验性).

The optional Wails desktop app observes task topology and events. It is not a task coordinator. Desktop builds need Node.js, npm, Wails v2, and platform build prerequisites; see its [README](cmd/ddk-desktop/README.md).

## Data and compatibility

Basic session management stores local metadata, rather than model login credentials or complete chat transcripts. Mesh task records can include the task input and result supplied by participating sessions. Treat your ddk data directory as private.

Codex App integration depends on evolving CLI/App interfaces. Session Mesh is experimental; report your tool versions and a minimal reproducer when filing an issue.

## Development

```sh
go test ./...
go vet ./...
```

The desktop frontend and desktop Go module have separate build/test requirements. Root module tests do not validate desktop packaging.
