# Windows Agent Handoff

This guide is for moving a working cc-connect setup from macOS to a Windows
agent node through GitHub without copying secrets or machine-local state.

## What Goes To GitHub

Commit and push:

- cc-connect source changes.
- docs and skills that explain the workflow.
- config examples with placeholders only.
- project context packs and validation reports.

Do not commit:

- `~/.cc-connect/config.toml`.
- Feishu/Lark `app_secret`.
- API keys for Codex, Claude Code, Kimi, or relay providers.
- macOS LaunchAgent files.
- macOS Full Disk Access or TCC state.
- session storage under `~/.cc-connect/data/sessions`.

## Windows Pull

```powershell
git clone https://github.com/chenhg5/cc-connect.git C:\Nexors\cc-connect
cd C:\Nexors\cc-connect
git switch <branch>
go test ./platform/feishu ./cmd/cc-connect
go build -o cc-connect.exe ./cmd/cc-connect
```

Replace `<branch>` with the branch that contains the Feishu document comment
adapter and relay fixes.

## Windows Local Config

Create a private config at:

```text
C:\Users\<you>\.cc-connect\config.toml
```

Use docs and examples from the repo, then fill secrets locally. The important
parts are:

- `data_dir` points to a Windows-writable folder.
- each project has a real `work_dir`.
- Feishu `app_id` / `app_secret` are local only.
- `allow_from` contains the authorized human open IDs and trusted bot open IDs.
- bot-to-bot commands use `cc-connect relay send`, not plain `@bot` text.

## Doctor Commands

```powershell
.\cc-connect.exe doctor
.\cc-connect.exe --config "$env:USERPROFILE\.cc-connect\config.toml" relay send --help
```

After the service is running, test a Feishu document comment by mentioning the
bot in a document comment thread. Then inspect:

```powershell
Select-String -Path "$env:USERPROFILE\.cc-connect\logs\cc-connect.log" -Pattern "drive comment|doc-comment|turn complete"
```

Expected session shape:

```text
feishu:doc-comment:docx:<file_token>
```

The key should not include `comment_id`.

## Operating Boundary

Windows is an execution node. It should verify, run, and produce reports, but it
should not become the source of truth for private credentials, company policy,
or customer-facing commitments.

