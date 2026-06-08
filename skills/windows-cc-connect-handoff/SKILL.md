# Windows cc-connect Handoff

Use this skill when moving a cc-connect capability from macOS to a Windows agent
node through GitHub.

## Read First

- `docs/windows-agent-handoff.md`
- `INSTALL.md`
- feature-specific docs, such as `docs/feishu-doc-comments.md`

## Handoff Checklist

1. Push code and docs to a GitHub branch.
2. Confirm no secrets or session files are staged.
3. Tell the Windows agent the repo URL, branch, and expected build command.
4. Windows creates its own local `config.toml`.
5. Windows runs:

```powershell
go test ./...
go build -o cc-connect.exe ./cmd/cc-connect
.\cc-connect.exe doctor
```

6. Windows reports logs and validation evidence back, not local secrets.

## Forbidden

- Do not copy macOS `~/.cc-connect/config.toml` to Windows.
- Do not copy `.cc-connect/data/sessions`.
- Do not ask Windows to clone the whole operations hub unless a project protocol
  explicitly requires it.
- Do not treat Windows verification as final customer release approval.
