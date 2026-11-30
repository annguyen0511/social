package mailer

import (
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/hex"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strings"
	"time"
)

const (
	smtpDialTimeout = 10 * time.Second

	// The whole conversation, not just the connect. net/smtp sets no deadline
	// of its own, so a server that accepts the connection and then goes quiet
	// would hold the registration request open forever.
	//
	// Cả cuộc hội thoại chứ không riêng bước kết nối. net/smtp không tự đặt
	// hạn chờ nào, nên một server nhận kết nối rồi im lặng sẽ giữ request đăng
	// ký mở mãi mãi.
	smtpSessionTimeout = 30 * time.Second
)

// SMTPClient sends mail through any SMTP server that offers TLS — Gmail with
// an app password being the one this is set up for.
//
// With Gmail the from address must be the account itself (or an alias added
// to it). Anything else is quietly rewritten to the account address, so the
// configuration should say so rather than appear to work.
//
// SMTPClient gửi mail qua bất kỳ server SMTP nào có TLS — Gmail với app
// password là trường hợp được dựng cho.
//
// Với Gmail, địa chỉ gửi phải chính là tài khoản đó (hoặc một alias đã thêm
// vào). Địa chỉ khác sẽ bị âm thầm viết lại thành địa chỉ tài khoản, nên cấu
// hình nên ghi đúng như vậy thay vì trông như vẫn chạy.
type SMTPClient struct {
	host      string
	port      int
	username  string
	password  string
	fromEmail string
	fromName  string
}

func NewSMTP(host string, port int, username, password, fromEmail, fromName string) *SMTPClient {
	return &SMTPClient{
		host:      host,
		port:      port,
		username:  username,
		password:  password,
		fromEmail: fromEmail,
		fromName:  fromName,
	}
}

func (c *SMTPClient) SendActivation(to, username, activationURL string) error {
	return c.send(invitationTemplate, to, username, activationURL)
}

func (c *SMTPClient) SendPasswordReset(to, username, resetURL string) error {
	return c.send(passwordResetTemplate, to, username, resetURL)
}

func (c *SMTPClient) send(path, to, username, actionURL string) error {
	subject, plain, html, err := render(path, username, actionURL)
	if err != nil {
		return err
	}

	msg, err := buildMessage(c.fromName, c.fromEmail, username, to, subject, plain, html, time.Now())
	if err != nil {
		return err
	}

	// Same policy as the SendGrid client: a temporary refusal (4xx) or a
	// dropped connection is worth another try, a permanent one (5xx — bad
	// address, wrong password) fails identically every time.
	//
	// Cùng chính sách với client SendGrid: một lần từ chối tạm thời (4xx) hay
	// một kết nối bị rớt thì đáng thử lại, còn từ chối hẳn (5xx — sai địa chỉ,
	// sai mật khẩu) thì lần nào cũng hỏng y như nhau.
	var lastErr error
	for attempt := 1; attempt <= maxSendRetries; attempt++ {
		lastErr = c.deliver(to, msg)
		if lastErr == nil {
			return nil
		}
		if permanent(lastErr) {
			return fmt.Errorf("send mail to %s: %w", to, lastErr)
		}
		if attempt < maxSendRetries {
			time.Sleep(retryBackoff * time.Duration(attempt))
		}
	}
	return fmt.Errorf("send mail to %s after %d attempts: %w", to, maxSendRetries, lastErr)
}

func permanent(err error) bool {
	var protoErr *textproto.Error
	return errors.As(err, &protoErr) && protoErr.Code >= 500
}

// deliver runs one SMTP conversation.
//
// Port 465 speaks TLS from the first byte; anything else (587 in practice)
// starts in plain text and is upgraded with STARTTLS. The upgrade is
// required, not attempted: carrying on in plain text would send the password
// across the network as it is.
//
// deliver chạy một cuộc hội thoại SMTP.
//
// Cổng 465 nói TLS ngay từ byte đầu; mọi cổng khác (thực tế là 587) bắt đầu
// bằng chữ thường rồi nâng lên bằng STARTTLS. Việc nâng cấp là bắt buộc chứ
// không phải thử: tiếp tục bằng chữ thường sẽ gửi nguyên mật khẩu qua mạng.
func (c *SMTPClient) deliver(to string, msg []byte) error {
	addr := net.JoinHostPort(c.host, fmt.Sprint(c.port))
	tlsConfig := &tls.Config{ServerName: c.host, MinVersion: tls.VersionTLS12}

	dialer := &net.Dialer{Timeout: smtpDialTimeout}
	var (
		conn net.Conn
		err  error
	)
	if c.port == 465 {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsConfig)
	} else {
		conn, err = dialer.Dial("tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()

	if err := conn.SetDeadline(time.Now().Add(smtpSessionTimeout)); err != nil {
		return err
	}

	client, err := smtp.NewClient(conn, c.host)
	if err != nil {
		return err
	}
	defer client.Close()

	if c.port != 465 {
		if ok, _ := client.Extension("STARTTLS"); !ok {
			return errors.New("smtp server does not offer STARTTLS")
		}
		if err := client.StartTLS(tlsConfig); err != nil {
			return err
		}
	}

	if err := client.Auth(smtp.PlainAuth("", c.username, c.password, c.host)); err != nil {
		return err
	}
	if err := client.Mail(c.fromEmail); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}

	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// buildMessage writes a multipart/alternative mail: the plain part first and
// the HTML part last, since a client shows the last part it understands.
//
// Names and the subject are encoded as RFC 2047 words, and both bodies as
// quoted-printable. Raw UTF-8 in a header is what turns "Kích hoạt tài khoản"
// into mojibake in older clients, and lines past 998 bytes — easy to reach
// with an HTML template — are rejected outright by some servers.
//
// buildMessage viết một thư multipart/alternative: phần chữ thuần trước,
// phần HTML sau cùng, vì trình đọc mail hiện phần cuối cùng mà nó hiểu được.
//
// Tên và tiêu đề được mã hoá thành các từ RFC 2047, còn cả hai phần thân thì
// dùng quoted-printable. UTF-8 thô trong header là thứ biến "Kích hoạt tài
// khoản" thành chữ vỡ ở các trình đọc cũ, và những dòng dài quá 998 byte — rất
// dễ gặp với template HTML — bị một số server từ chối thẳng.
func buildMessage(fromName, fromEmail, toName, toEmail, subject, plain, html string, now time.Time) ([]byte, error) {
	var body bytes.Buffer
	parts := multipart.NewWriter(&body)

	for _, part := range []struct{ contentType, content string }{
		{"text/plain; charset=UTF-8", plain},
		{"text/html; charset=UTF-8", html},
	} {
		w, err := parts.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part.contentType},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		qp := quotedprintable.NewWriter(w)
		if _, err := qp.Write([]byte(part.content)); err != nil {
			return nil, err
		}
		if err := qp.Close(); err != nil {
			return nil, err
		}
	}
	if err := parts.Close(); err != nil {
		return nil, err
	}

	from := mail.Address{Name: fromName, Address: fromEmail}
	to := mail.Address{Name: toName, Address: toEmail}

	var msg bytes.Buffer
	headers := [][2]string{
		{"From", from.String()},
		{"To", to.String()},
		{"Subject", mime.QEncoding.Encode("UTF-8", strings.TrimSpace(subject))},
		{"Date", now.Format(time.RFC1123Z)},
		{"Message-ID", messageID(fromEmail)},
		{"MIME-Version", "1.0"},
		{"Content-Type", `multipart/alternative; boundary="` + parts.Boundary() + `"`},
	}
	for _, h := range headers {
		fmt.Fprintf(&msg, "%s: %s\r\n", h[0], h[1])
	}
	msg.WriteString("\r\n")
	msg.Write(body.Bytes())
	return msg.Bytes(), nil
}

// messageID gives the mail an id under the sender's own domain. Gmail adds
// one when it is missing, but some spam filters score a message that arrives
// without one.
//
// messageID gắn cho thư một id dưới tên miền của chính người gửi. Gmail tự
// thêm nếu thiếu, nhưng một số bộ lọc spam trừ điểm thư tới nơi mà không có.
func messageID(fromEmail string) string {
	domain := "localhost"
	if at := strings.LastIndex(fromEmail, "@"); at >= 0 {
		domain = fromEmail[at+1:]
	}
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return "<" + hex.EncodeToString(b) + "@" + domain + ">"
}
