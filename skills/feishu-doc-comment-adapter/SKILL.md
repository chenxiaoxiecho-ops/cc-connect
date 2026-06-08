# Feishu Document Comment Adapter

Use this skill when a user wants cc-connect to receive Feishu/Lark cloud
document comments, route them to a local coding agent, and reply back in the
same comment thread.

## Read First

- `docs/feishu-doc-comments.md`
- `docs/feishu.md`
- `docs/windows-agent-handoff.md` when preparing a Windows node

## Rules

- Never commit Feishu app secrets or local `config.toml`.
- Subscribe the Feishu app to `drive.notice.comment_add_v1`.
- Only treat a comment as actionable when the event addresses the bot and the
  sender is allowed by `allow_from`.
- Replies must use the file comment reply endpoint so the answer lands in the
  local comment thread.
- Session keys for document comments are document-scoped:

```text
feishu:doc-comment:<file_type>:<file_token>
```

Do not include `comment_id` in the session key unless the user explicitly wants
one agent window per comment thread.

## Verification

Run:

```bash
go test ./platform/feishu ./cmd/cc-connect
rg "drive comment|doc-comment|turn complete" ~/.cc-connect/logs/cc-connect.log
```

Expected:

- `dispatching drive comment to agent` shows a `doc-comment` session key.
- `processing message` reuses the same cc-connect session for later comments in
  the same document.
- `turn complete` keeps the same agent session ID.

