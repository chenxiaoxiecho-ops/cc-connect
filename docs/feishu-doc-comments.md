# Feishu Document Comment Adapter

cc-connect can receive Feishu/Lark cloud document comment notifications, route
the comment thread to a local agent, and write the agent reply back into the
same comment thread.

This is useful when a document itself is the work surface: review a paragraph,
ask an agent to expand a section, or let several bots collaborate from document
comments without copying context into a chat.

## What It Does

- Subscribes to the Feishu event `drive.notice.comment_add_v1`.
- Handles `add_comment` and `add_reply` notices.
- Requires the triggering comment or reply to address the bot.
- Checks the sender against the project `allow_from` list.
- Fetches the comment thread and a document text excerpt.
- Sends a single agent message whose `SessionKey` is scoped by document:

```text
feishu:doc-comment:<file_type>:<file_token>
```

- Replies through the Drive comment reply endpoint, so the answer appears in
  the same local comment thread rather than as a whole-document comment.

## Feishu Open Platform Setup

In your Feishu/Lark custom app:

1. Enable the bot capability.
2. Enable event subscription through long connection mode.
3. Subscribe to:

```text
im.message.receive_v1
card.action.trigger
drive.notice.comment_add_v1
```

4. Add the Drive/Docs permissions needed to read document content, read comment
   threads, and create comment replies.
5. Publish the app version after changing permissions or events.

The exact permission names can vary in Feishu Open Platform UI versions. When in
doubt, use the API Explorer for these APIs and add the scopes it requests:

- `drive.v1.file_comment.batch_query`
- `drive.v1.file_comment_reply.list`
- `POST /open-apis/drive/v1/files/:file_token/comments/:comment_id/replies`
- `docx.v1.document.raw_content`

## Minimal Config Pattern

Keep real credentials in the local `config.toml`; never commit them.

```toml
[[projects]]
name = "workspace-codex"

[projects.agent]
type = "codex"

[projects.agent.options]
work_dir = "C:\\Nexors\\projects\\your-project" # Windows example
mode = "auto-edit"

[[projects.platforms]]
type = "feishu"

[projects.platforms.options]
app_id = "cli_xxxxxxxxxxxx"
app_secret = "local-secret-only"
allow_from = [
  "ou_echo_open_id",
  "ou_peer_bot_open_id",
]
resolve_mentions = true
```

For macOS unattended local automation you may choose a more permissive agent
mode. On Windows, start conservative and raise permissions only for trusted
private workspaces.

## Bot-To-Bot Relay Pattern

Use `cc-connect relay send` or a slash command wrapper instead of sending plain
text such as `@other-bot`.

```bash
cc-connect --config ~/.cc-connect/config.toml relay send \
  --to workspace-cici \
  --message "请基于当前飞书文档评论继续处理：..."
```

The relay command now supports global `--config` before `relay`, and it derives
`data_dir` from that config when `--data-dir` is omitted.

## Session Behavior

Document comments intentionally share one session per document:

```text
feishu:doc-comment:docx:<file_token>
```

This prevents a new local agent window for every paragraph comment. Historical
sessions created by older comment-scoped keys may remain in local session
storage, but new comments should reuse the document-level session.

## Troubleshooting

- `未授权访问。`: the sender's Feishu open ID is not in `allow_from`.
- The bot receives nothing: check that `drive.notice.comment_add_v1` is
  subscribed and the app version is published.
- Reply appears as a whole-document comment: ensure you are running a build with
  the Drive comment reply endpoint support, not the older `FileComment.Create`
  fallback.
- A new window appears per comment: verify logs show a session key without
  `comment_id`.

```bash
rg "dispatching drive comment|session spawned|turn complete" ~/.cc-connect/logs/cc-connect.log
```

