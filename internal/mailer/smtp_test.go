package mailer

import (
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/mail"
	"strings"
	"testing"
	"time"
)

// Thư phải đọc ngược lại được bằng chính thư viện chuẩn: tiêu đề tiếng Việt
// giải mã ra đúng chữ, và có đủ hai phần chữ thuần lẫn HTML. Một thư sai định
// dạng không báo lỗi lúc gửi — nó chỉ tới nơi thành chữ vỡ.
//
// The mail has to parse back with the standard library itself: a Vietnamese
// subject decodes to the right text, and both the plain and HTML parts are
// there. A malformed mail raises no error when sent — it just arrives as
// garbage.
func TestBuildMessageRoundTrips(t *testing.T) {
	subject := "Kích hoạt tài khoản của bạn"
	plain := "Xin chào an.nguyen, bấm vào đây: https://example.com/confirm/abc"
	html := "<p>Xin chào <b>an.nguyen</b></p>" + strings.Repeat("<span>dài</span>", 200)

	raw, err := buildMessage("Mạng xã hội", "sender@gmail.com", "an.nguyen", "an@example.com",
		subject, plain, html, time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}

	msg, err := mail.ReadMessage(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatalf("thư không đọc lại được: %v", err)
	}

	dec := new(mime.WordDecoder)
	gotSubject, err := dec.DecodeHeader(msg.Header.Get("Subject"))
	if err != nil || gotSubject != subject {
		t.Fatalf("tiêu đề sai: %q (%v)", gotSubject, err)
	}

	from, err := msg.Header.AddressList("From")
	if err != nil || from[0].Name != "Mạng xã hội" || from[0].Address != "sender@gmail.com" {
		t.Fatalf("From sai: %v (%v)", from, err)
	}
	if !strings.HasSuffix(msg.Header.Get("Message-ID"), "@gmail.com>") {
		t.Fatalf("Message-ID phải nằm dưới tên miền người gửi: %q", msg.Header.Get("Message-ID"))
	}

	_, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil {
		t.Fatal(err)
	}
	reader := multipart.NewReader(msg.Body, params["boundary"])

	want := []struct{ contentType, body string }{
		{"text/plain; charset=UTF-8", plain},
		{"text/html; charset=UTF-8", html},
	}
	for i, w := range want {
		part, err := reader.NextRawPart()
		if err != nil {
			t.Fatalf("thiếu phần %d: %v", i, err)
		}
		if got := part.Header.Get("Content-Type"); got != w.contentType {
			t.Fatalf("phần %d sai kiểu: %q", i, got)
		}
		body, err := io.ReadAll(quotedprintable.NewReader(part))
		if err != nil || string(body) != w.body {
			t.Fatalf("phần %d sai nội dung (%v)", i, err)
		}
	}

	// Không dòng nào được dài quá 998 byte, giới hạn cứng của RFC 5322.
	// No line may run past 998 bytes, RFC 5322's hard limit.
	for _, line := range strings.Split(string(raw), "\r\n") {
		if len(line) > 998 {
			t.Fatalf("có dòng dài %d byte", len(line))
		}
	}
}
