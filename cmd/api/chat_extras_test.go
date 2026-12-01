package main

import (
	"strings"
	"testing"

	"github.com/annguyen0511/social/internal/model"
)

// Thông báo nói đúng ai gửi và gửi gì: chat 1-1 lấy tên người gửi làm tiêu
// đề, nhóm lấy tên nhóm và ghi tên người gửi trước nội dung; ảnh có nhãn, và
// tin dài bị cắt.
//
// A notification says who sent what: a direct chat is titled with the
// sender, a group with its name and the sender ahead of the text; a picture
// is labelled, and a long message is cut.
func TestNotificationFor(t *testing.T) {
	sender := &model.User{FirstName: "An", LastName: "Nguyen"}

	direct := notificationFor(&model.Conversation{ID: 3, Type: "direct"}, &model.Message{Content: "chào"}, sender)
	if direct.Title != "An Nguyen" || direct.Body != "chào" || direct.URL != "/messages/3" || direct.Tag != "conversation-3" {
		t.Fatalf("chat 1-1 sai: %+v", direct)
	}

	group := notificationFor(&model.Conversation{ID: 5, Type: "group", Name: "Đi Đà Lạt"},
		&model.Message{Image: &model.MessageImage{Name: "x.jpg"}}, sender)
	if group.Title != "Đi Đà Lạt" || group.Body != "An: 📷 Ảnh" {
		t.Fatalf("nhóm sai: %+v", group)
	}

	long := notificationFor(&model.Conversation{ID: 1, Type: "direct"}, &model.Message{Content: strings.Repeat("ố", 300)}, sender)
	if got := len([]rune(long.Body)); got != 121 || !strings.HasSuffix(long.Body, "…") {
		t.Fatalf("tin dài phải cắt còn 120 ký tự và dấu …, được %d", got)
	}
}
