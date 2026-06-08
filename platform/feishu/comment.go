package feishu

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/url"
	"strings"

	"github.com/chenhg5/cc-connect/core"

	lark "github.com/larksuite/oapi-sdk-go/v3"
	larkcore "github.com/larksuite/oapi-sdk-go/v3/core"
	larkevent "github.com/larksuite/oapi-sdk-go/v3/event"
	larkdocx "github.com/larksuite/oapi-sdk-go/v3/service/docx/v1"
	larkdrive "github.com/larksuite/oapi-sdk-go/v3/service/drive/v1"
)

const feishuDriveCommentAddEvent = "drive.notice.comment_add_v1"

type driveCommentEnvelope struct {
	Schema string `json:"schema"`
	Header struct {
		EventID    string `json:"event_id"`
		EventType  string `json:"event_type"`
		AppID      string `json:"app_id"`
		CreateTime string `json:"create_time"`
	} `json:"header"`
	Event map[string]any `json:"event"`
}

type driveCommentEvent struct {
	EventID   string
	FileToken string
	FileType  string
	CommentID string
	ReplyID   string
	UserID    string
	ToOpenID  string
	Notice    string
	Mentioned bool
	Text      string
	Raw       map[string]any
}

func (p *Platform) onDriveComment(ctx context.Context, req *larkevent.EventReq) error {
	ev, err := parseDriveCommentEvent(req)
	if err != nil {
		slog.Warn(p.tag()+": parse drive comment event failed", "err", err)
		return nil
	}
	slog.Info(p.tag()+": drive comment event received",
		"event_id", ev.EventID,
		"file_type", ev.FileType,
		"file_token", ev.FileToken,
		"comment_id", ev.CommentID,
		"reply_id", ev.ReplyID,
		"user", ev.UserID,
		"to_open_id", ev.ToOpenID,
		"mentioned", ev.Mentioned,
		"notice", ev.Notice,
	)
	if ev.FileToken == "" || ev.CommentID == "" {
		slog.Debug(p.tag()+": ignoring drive comment event without file/comment id", "event_id", ev.EventID)
		return nil
	}
	if ev.UserID != "" && ev.UserID == p.getBotOpenID() {
		slog.Debug(p.tag()+": ignoring drive comment event from self", "event_id", ev.EventID)
		return nil
	}
	if ev.Notice != "" && ev.Notice != "add_comment" && ev.Notice != "add_reply" {
		slog.Debug(p.tag()+": ignoring unsupported drive comment notice", "event_id", ev.EventID, "notice", ev.Notice)
		return nil
	}
	if botID := p.getBotOpenID(); botID != "" && !ev.addressesBot(botID) {
		slog.Debug(p.tag()+": ignoring drive comment without bot mention", "event_id", ev.EventID, "comment_id", ev.CommentID)
		return nil
	}
	if !core.AllowList(p.allowFrom, ev.UserID) {
		slog.Debug(p.tag()+": drive comment from unauthorized user", "user", ev.UserID, "comment_id", ev.CommentID)
		_ = p.replyFileComment(ctx, commentReplyContext{
			fileToken: ev.FileToken,
			fileType:  ev.FileType,
			commentID: ev.CommentID,
		}, "未授权访问。")
		return nil
	}

	rc := commentReplyContext{
		fileToken:  ev.FileToken,
		fileType:   ev.FileType,
		commentID:  ev.CommentID,
		sessionKey: p.driveCommentSessionKey(ev),
	}
	msg := &core.Message{
		SessionKey: rc.sessionKey,
		Platform:   p.platformName,
		MessageID:  "drive-comment:" + firstNonEmpty(ev.EventID, ev.CommentID, ev.ReplyID),
		ChannelID:  ev.FileToken,
		ChannelKey: "feishu-doc:" + ev.FileType + ":" + ev.FileToken,
		UserID:     ev.UserID,
		UserName:   p.resolveUserName(ev.UserID),
		ChatName:   "Feishu document comment",
		Content:    p.buildDriveCommentPrompt(ctx, ev),
		ReplyCtx:   rc,
	}
	slog.Info(p.tag()+": dispatching drive comment to agent",
		"event_id", ev.EventID,
		"session", rc.sessionKey,
		"user", ev.UserID,
		"comment_id", ev.CommentID,
	)
	p.dispatchCoreMessage(msg)
	return nil
}

func parseDriveCommentEvent(req *larkevent.EventReq) (driveCommentEvent, error) {
	var env driveCommentEnvelope
	if req == nil || len(req.Body) == 0 {
		return driveCommentEvent{}, fmt.Errorf("empty event body")
	}
	if err := json.Unmarshal(req.Body, &env); err != nil {
		return driveCommentEvent{}, err
	}
	raw := env.Event
	if raw == nil {
		raw = map[string]any{}
	}
	fileType := firstNonEmpty(
		stringAt(raw, "file_type"),
		stringAt(raw, "notice_meta", "file_type"),
		stringAt(raw, "document", "file_type"),
		stringAt(raw, "file", "file_type"),
		stringAt(raw, "obj_type"),
	)
	if fileType == "" {
		fileType = larkdrive.FileTypeCreateFileCommentDocx
	}
	ev := driveCommentEvent{
		EventID: env.Header.EventID,
		FileToken: firstNonEmpty(
			stringAt(raw, "file_token"),
			stringAt(raw, "notice_meta", "file_token"),
			stringAt(raw, "document", "file_token"),
			stringAt(raw, "file", "file_token"),
			stringAt(raw, "token"),
			stringAt(raw, "document_token"),
		),
		FileType: fileType,
		CommentID: firstNonEmpty(
			stringAt(raw, "comment_id"),
			stringAt(raw, "comment", "comment_id"),
			stringAt(raw, "comment", "id"),
		),
		ReplyID: firstNonEmpty(
			stringAt(raw, "reply_id"),
			stringAt(raw, "reply", "reply_id"),
			stringAt(raw, "reply", "id"),
		),
		UserID: firstNonEmpty(
			stringAt(raw, "notice_meta", "from_user_id", "open_id"),
			stringAt(raw, "from_user_id", "open_id"),
			stringAt(raw, "user", "from_user", "open_id"),
			stringAt(raw, "operator_id", "open_id"),
			stringAt(raw, "operator", "open_id"),
			stringAt(raw, "user_id", "open_id"),
			stringAt(raw, "sender_id", "open_id"),
			stringAt(raw, "user", "open_id"),
			stringAt(raw, "comment", "user_id"),
			stringAt(raw, "user_id"),
			stringAt(raw, "open_id"),
		),
		ToOpenID: firstNonEmpty(
			stringAt(raw, "notice_meta", "to_user_id", "open_id"),
			stringAt(raw, "to_user_id", "open_id"),
			stringAt(raw, "user", "to_user", "open_id"),
			stringAt(raw, "to_user", "open_id"),
			stringAt(raw, "to_open_id"),
		),
		Notice: firstNonEmpty(
			stringAt(raw, "notice_type"),
			stringAt(raw, "notice_meta", "notice_type"),
			stringAt(raw, "type"),
		),
		Mentioned: boolAt(raw, "is_mentioned"),
		Text: firstNonEmpty(
			stringAt(raw, "comment", "content"),
			stringAt(raw, "comment", "text"),
			stringAt(raw, "content"),
			stringAt(raw, "text"),
		),
		Raw: raw,
	}
	return ev, nil
}

func (ev driveCommentEvent) addressesBot(botOpenID string) bool {
	if botOpenID == "" {
		return false
	}
	if ev.ToOpenID != "" {
		return ev.ToOpenID == botOpenID
	}
	if ev.Mentioned {
		return true
	}
	return driveCommentMentionsBot(ev.Raw, botOpenID)
}

func (p *Platform) driveCommentSessionKey(ev driveCommentEvent) string {
	return strings.Join([]string{
		p.platformName,
		"doc-comment",
		ev.FileType,
		ev.FileToken,
	}, ":")
}

func (p *Platform) buildDriveCommentPrompt(ctx context.Context, ev driveCommentEvent) string {
	var sb strings.Builder
	sb.WriteString("你正在处理一条飞书云文档评论。请基于评论线程和文档上下文回答，并只输出要写回评论线程的回复正文。\n\n")
	sb.WriteString("文件类型: ")
	sb.WriteString(ev.FileType)
	sb.WriteString("\n文件 Token: ")
	sb.WriteString(ev.FileToken)
	sb.WriteString("\n评论 ID: ")
	sb.WriteString(ev.CommentID)
	if ev.Text != "" {
		sb.WriteString("\n\n触发评论:\n")
		sb.WriteString(ev.Text)
	}

	thread, err := p.fetchDriveCommentThread(ctx, ev)
	if err != nil {
		slog.Warn(p.tag()+": fetch drive comment thread failed", "comment_id", ev.CommentID, "err", err)
	} else if strings.TrimSpace(thread) != "" {
		sb.WriteString("\n\n评论线程:\n")
		sb.WriteString(thread)
	}

	doc, err := p.fetchDriveDocumentContext(ctx, ev)
	if err != nil {
		slog.Warn(p.tag()+": fetch drive document context failed", "file_token", ev.FileToken, "file_type", ev.FileType, "err", err)
	} else if strings.TrimSpace(doc) != "" {
		sb.WriteString("\n\n文档正文节选:\n")
		sb.WriteString(truncateRunes(doc, 6000))
	}
	return sb.String()
}

func (p *Platform) fetchDriveCommentThread(ctx context.Context, ev driveCommentEvent) (string, error) {
	req := larkdrive.NewBatchQueryFileCommentReqBuilder().
		FileToken(ev.FileToken).
		FileType(ev.FileType).
		UserIdType(larkdrive.UserIdTypeBatchQueryFileCommentOpenId).
		Body(larkdrive.NewBatchQueryFileCommentReqBodyBuilder().
			CommentIds([]string{ev.CommentID}).
			Build()).
		Build()

	var comments []*larkdrive.FileComment
	err := p.withTransientRetry(ctx, "batch query file comment", func() error {
		return p.withFreshTenantAccessTokenRetry(ctx, "batch query file comment", func(client *lark.Client, options ...larkcore.RequestOptionFunc) error {
			resp, err := client.Drive.V1.FileComment.BatchQuery(ctx, req, options...)
			if err != nil {
				return err
			}
			if !resp.Success() {
				return fmt.Errorf("batch query file comment failed code=%d msg=%s", resp.Code, resp.Msg)
			}
			if resp.Data != nil {
				comments = resp.Data.Items
			}
			return nil
		})
	})
	if err != nil {
		return "", err
	}

	var lines []string
	for _, c := range comments {
		lines = append(lines, formatFileComment(c))
	}
	replies, err := p.fetchDriveCommentReplies(ctx, ev)
	if err == nil && len(replies) > 0 {
		for _, r := range replies {
			lines = append(lines, formatFileCommentReply(r))
		}
	}
	return strings.TrimSpace(strings.Join(lines, "\n")), nil
}

func (p *Platform) fetchDriveCommentReplies(ctx context.Context, ev driveCommentEvent) ([]*larkdrive.FileCommentReply, error) {
	req := larkdrive.NewListFileCommentReplyReqBuilder().
		FileToken(ev.FileToken).
		CommentId(ev.CommentID).
		FileType(ev.FileType).
		PageSize(20).
		UserIdType(larkdrive.UserIdTypeListFileCommentReplyOpenId).
		Build()
	var replies []*larkdrive.FileCommentReply
	err := p.withTransientRetry(ctx, "list file comment replies", func() error {
		return p.withFreshTenantAccessTokenRetry(ctx, "list file comment replies", func(client *lark.Client, options ...larkcore.RequestOptionFunc) error {
			resp, err := client.Drive.V1.FileCommentReply.List(ctx, req, options...)
			if err != nil {
				return err
			}
			if !resp.Success() {
				return fmt.Errorf("list file comment replies failed code=%d msg=%s", resp.Code, resp.Msg)
			}
			if resp.Data != nil {
				replies = resp.Data.Items
			}
			return nil
		})
	})
	return replies, err
}

func (p *Platform) fetchDriveDocumentContext(ctx context.Context, ev driveCommentEvent) (string, error) {
	if ev.FileType != larkdrive.FileTypeCreateFileCommentDocx {
		return "", nil
	}
	req := larkdocx.NewRawContentDocumentReqBuilder().
		DocumentId(ev.FileToken).
		Lang(0).
		Build()
	var content string
	err := p.withTransientRetry(ctx, "docx raw content", func() error {
		return p.withFreshTenantAccessTokenRetry(ctx, "docx raw content", func(client *lark.Client, options ...larkcore.RequestOptionFunc) error {
			resp, err := client.Docx.V1.Document.RawContent(ctx, req, options...)
			if err != nil {
				return err
			}
			if !resp.Success() {
				return fmt.Errorf("docx raw content failed code=%d msg=%s", resp.Code, resp.Msg)
			}
			if resp.Data != nil && resp.Data.Content != nil {
				content = *resp.Data.Content
			}
			return nil
		})
	})
	return content, err
}

func (p *Platform) replyFileComment(ctx context.Context, rc commentReplyContext, content string) error {
	content = strings.TrimSpace(content)
	if content == "" {
		return nil
	}
	if rc.fileToken == "" || rc.commentID == "" {
		return fmt.Errorf("%s: invalid comment reply context", p.tag())
	}
	fileType := rc.fileType
	if fileType == "" {
		fileType = larkdrive.FileTypeCreateFileCommentDocx
	}
	for _, chunk := range splitRunes(content, 3500) {
		apiPath := fmt.Sprintf(
			"/open-apis/drive/v1/files/%s/comments/%s/replies?file_type=%s&user_id_type=open_id",
			url.PathEscape(rc.fileToken),
			url.PathEscape(rc.commentID),
			url.QueryEscape(fileType),
		)
		body := map[string]any{
			"content": driveReplyContent(chunk),
		}
		if err := p.withTransientRetry(ctx, "reply file comment", func() error {
			return p.withFreshTenantAccessTokenRetry(ctx, "reply file comment", func(client *lark.Client, options ...larkcore.RequestOptionFunc) error {
				resp, err := client.Post(ctx, apiPath, body, larkcore.AccessTokenTypeTenant, options...)
				if err != nil {
					return err
				}
				var codeErr larkcore.CodeError
				if err := json.Unmarshal(resp.RawBody, &codeErr); err != nil {
					return err
				}
				if codeErr.Code != 0 {
					msg := codeErr.Msg
					if msg == "" {
						msg = string(resp.RawBody)
					}
					return fmt.Errorf("reply file comment failed code=%d msg=%s", codeErr.Code, msg)
				}
				return nil
			})
		}); err != nil {
			return err
		}
		slog.Info(p.tag()+": replied to drive comment",
			"file_type", fileType,
			"file_token", rc.fileToken,
			"comment_id", rc.commentID,
			"chunk_len", len([]rune(chunk)),
		)
	}
	return nil
}

func driveReplyContent(text string) map[string]any {
	return map[string]any{
		"elements": []map[string]any{
			{
				"type": "text_run",
				"text_run": map[string]any{
					"text": text,
				},
			},
		},
	}
}

func driveCommentMentionsBot(raw map[string]any, botOpenID string) bool {
	if botOpenID == "" {
		return false
	}
	for _, s := range collectStrings(raw) {
		if s == botOpenID {
			return true
		}
	}
	return false
}

func formatFileComment(c *larkdrive.FileComment) string {
	if c == nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString("- comment")
	if c.UserId != nil && *c.UserId != "" {
		sb.WriteString(" by ")
		sb.WriteString(*c.UserId)
	}
	if c.Quote != nil && *c.Quote != "" {
		sb.WriteString(": quote=")
		sb.WriteString(*c.Quote)
	}
	if c.ReplyList != nil {
		for _, r := range c.ReplyList.Replies {
			if line := formatFileCommentReply(r); line != "" {
				sb.WriteString("\n")
				sb.WriteString(line)
			}
		}
	}
	return strings.TrimSpace(sb.String())
}

func formatFileCommentReply(r *larkdrive.FileCommentReply) string {
	if r == nil {
		return ""
	}
	user := ""
	if r.UserId != nil {
		user = *r.UserId
	}
	text := replyContentText(r.Content)
	if user == "" && text == "" {
		return ""
	}
	if user == "" {
		return "- " + text
	}
	return "- " + user + ": " + text
}

func replyContentText(content *larkdrive.ReplyContent) string {
	if content == nil {
		return ""
	}
	var parts []string
	for _, el := range content.Elements {
		if el == nil {
			continue
		}
		if el.TextRun != nil && el.TextRun.Text != nil {
			parts = append(parts, *el.TextRun.Text)
		} else if el.Person != nil && el.Person.UserId != nil {
			parts = append(parts, "@"+*el.Person.UserId)
		} else if el.DocsLink != nil && el.DocsLink.Url != nil {
			parts = append(parts, *el.DocsLink.Url)
		}
	}
	return strings.Join(parts, "")
}

func stringAt(m map[string]any, path ...string) string {
	var cur any = m
	for _, key := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return ""
		}
		cur = obj[key]
	}
	switch v := cur.(type) {
	case string:
		return strings.TrimSpace(v)
	case json.Number:
		return strings.TrimSpace(v.String())
	default:
		return ""
	}
}

func boolAt(m map[string]any, path ...string) bool {
	var cur any = m
	for _, key := range path {
		obj, ok := cur.(map[string]any)
		if !ok {
			return false
		}
		cur = obj[key]
	}
	switch v := cur.(type) {
	case bool:
		return v
	case string:
		v = strings.ToLower(strings.TrimSpace(v))
		return v == "true" || v == "1" || v == "yes"
	default:
		return false
	}
}

func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
	}
	return ""
}

func collectStrings(v any) []string {
	var out []string
	var walk func(any)
	walk = func(x any) {
		switch t := x.(type) {
		case string:
			if strings.TrimSpace(t) != "" {
				out = append(out, strings.TrimSpace(t))
			}
		case []any:
			for _, item := range t {
				walk(item)
			}
		case map[string]any:
			for _, item := range t {
				walk(item)
			}
		}
	}
	walk(v)
	return out
}

func truncateRunes(s string, max int) string {
	rs := []rune(s)
	if len(rs) <= max {
		return s
	}
	return string(rs[:max]) + "\n...[truncated]"
}

func splitRunes(s string, size int) []string {
	rs := []rune(s)
	if len(rs) <= size {
		return []string{s}
	}
	var chunks []string
	for len(rs) > 0 {
		n := size
		if len(rs) < n {
			n = len(rs)
		}
		chunks = append(chunks, string(rs[:n]))
		rs = rs[n:]
	}
	return chunks
}
