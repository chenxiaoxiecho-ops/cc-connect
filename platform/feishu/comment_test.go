package feishu

import (
	"testing"

	larkevent "github.com/larksuite/oapi-sdk-go/v3/event"
)

func TestDriveCommentSessionKeyIsDocumentScoped(t *testing.T) {
	p := &Platform{platformName: "feishu"}
	ev := driveCommentEvent{
		FileType:  "docx",
		FileToken: "doc_token_123",
		CommentID: "comment_a",
	}

	got := p.driveCommentSessionKey(ev)
	want := "feishu:doc-comment:docx:doc_token_123"
	if got != want {
		t.Fatalf("session key = %q, want %q", got, want)
	}

	ev.CommentID = "comment_b"
	if got2 := p.driveCommentSessionKey(ev); got2 != want {
		t.Fatalf("session key changed with comment id: %q, want %q", got2, want)
	}
}

func TestParseDriveCommentEventNoticeMeta(t *testing.T) {
	body := []byte(`{
		"schema": "2.0",
		"header": {
			"event_id": "event_1",
			"event_type": "drive.notice.comment_add_v1",
			"app_id": "cli_xxx"
		},
		"event": {
			"notice_type": "add_comment",
			"notice_meta": {
				"file_token": "doc_token_123",
				"file_type": "docx",
				"from_user_id": {"open_id": "ou_user"},
				"to_user_id": {"open_id": "ou_bot"}
			},
			"comment_id": "comment_1",
			"reply_id": "reply_1"
		}
	}`)

	ev, err := parseDriveCommentEvent(&larkevent.EventReq{Body: body})
	if err != nil {
		t.Fatalf("parseDriveCommentEvent returned error: %v", err)
	}

	if ev.EventID != "event_1" ||
		ev.FileToken != "doc_token_123" ||
		ev.FileType != "docx" ||
		ev.CommentID != "comment_1" ||
		ev.ReplyID != "reply_1" ||
		ev.UserID != "ou_user" ||
		ev.ToOpenID != "ou_bot" ||
		ev.Notice != "add_comment" {
		t.Fatalf("unexpected event: %+v", ev)
	}
	if !ev.addressesBot("ou_bot") {
		t.Fatalf("event should address bot")
	}
	if ev.addressesBot("ou_other") {
		t.Fatalf("event should not address another bot")
	}
}
