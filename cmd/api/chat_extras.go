package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SherClockHolmes/webpush-go"
	"github.com/annguyen0511/social/internal/model"
	"github.com/annguyen0511/social/internal/realtime"
	"github.com/annguyen0511/social/internal/store"
	"github.com/annguyen0511/social/internal/upload"
)

// withPresence fills in whether a direct chat's other person is on the site.
// Only the hub knows, so it cannot come from the same query as the rest.
//
// withPresence điền xem người còn lại trong chat 1-1 có đang mở trang không.
// Chỉ hub biết điều đó, nên nó không thể lấy từ cùng truy vấn với phần còn
// lại.
func (app *application) withPresence(c *model.Conversation) {
	if c != nil && c.Peer != nil {
		c.PeerOnline = app.hub.IsOnline(c.Peer.ID)
	}
}

func (app *application) membersPresence(members []model.Member) {
	for i := range members {
		members[i].Online = app.hub.IsOnline(members[i].ID)
	}
}

// typingHandler godoc
//
//	@Summary		Say that you are typing
//	@Description	Tells everyone else in the conversation, over the event stream, that you are typing. Nothing is stored. Clients send this at most every few seconds while typing and show the indicator for a few seconds after the last one.
//	@Tags			Conversation
//	@Param			conversationID	path	int	true	"Conversation ID"
//	@Success		204
//	@Failure		401	{object}	JSONError
//	@Failure		404	{object}	JSONError
//	@Router			/conversations/{conversationID}/typing [post]
func (app *application) typingHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	// Someone who may not write here has nothing to be typing. Answered as
	// success all the same: the client has no use for the difference.
	//
	// Người không được viết ở đây thì chẳng có gì để gõ. Vẫn trả lời là thành
	// công: client không cần biết sự khác biệt đó.
	if !conversation.CanMessage {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	me := authUser(r).ID
	ids, err := app.store.Conversation.MemberIDs(r.Context(), conversation.ID)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	// Straight to the hub, not through the per-request collector: there is
	// no transaction here whose outcome the nudge has to wait for.
	//
	// Gửi thẳng vào hub, không qua bộ gom của request: ở đây không có
	// transaction nào mà cú huých phải chờ kết quả.
	for _, id := range ids {
		if id != me {
			app.hub.Publish(id, realtime.Event{
				Kind: realtime.KindTyping, ConversationID: conversation.ID, UserID: me,
			})
		}
	}
	w.WriteHeader(http.StatusNoContent)
}

// sendImageHandler godoc
//
//	@Summary		Send a picture
//	@Description	A multipart form with one file field named "image", and optionally "content" for a caption, "client_message_id" and "reply_to_id" as for a text message. The picture is re-encoded as JPEG at most 1080px on its long side, which also drops the location a phone camera stores in it.
//	@Tags			Conversation
//	@Accept			multipart/form-data
//	@Produce		json
//	@Param			conversationID		path		int		true	"Conversation ID"
//	@Param			image				formData	file	true	"The picture"
//	@Param			content				formData	string	false	"Caption"
//	@Param			client_message_id	formData	string	false	"Idempotency key"
//	@Param			reply_to_id			formData	int		false	"The message this answers"
//	@Success		201					{object}	MessageViewModelResponse
//	@Failure		400					{object}	JSONError
//	@Failure		401					{object}	JSONError
//	@Failure		403					{object}	JSONError
//	@Failure		404					{object}	JSONError
//	@Failure		500					{object}	JSONError
//	@Router			/conversations/{conversationID}/messages/image [post]
func (app *application) sendImageHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, upload.MaxBytes+1<<20)
	if err := r.ParseMultipartForm(1 << 20); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	content := strings.TrimSpace(r.FormValue("content"))
	if utf8.RuneCountInString(content) > 4000 {
		app.badRequestResponse(w, r, errors.New("content must be at most 4000 characters"))
		return
	}
	clientID := r.FormValue("client_message_id")
	if clientID != "" {
		if err := Validate.Var(clientID, "uuid"); err != nil {
			app.badRequestResponse(w, r, errors.New("client_message_id must be a uuid"))
			return
		}
	}
	var replyTo int64
	if raw := r.FormValue("reply_to_id"); raw != "" {
		n, err := strconv.ParseInt(raw, 10, 64)
		if err != nil || n < 1 {
			app.badRequestResponse(w, r, errors.New("reply_to_id must be a positive message id"))
			return
		}
		replyTo = n
	}

	file, _, err := r.FormFile("image")
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	defer file.Close()

	data, width, height, err := upload.PostImage(file, nil)
	if err != nil {
		switch {
		case errors.Is(err, upload.ErrTooLarge), errors.Is(err, upload.ErrNotAnImage):
			app.badRequestResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	name, err := app.chatImages.Save(data)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	message := model.Message{
		ConversationID: conversation.ID,
		Content:        content,
		Image:          &model.MessageImage{Name: name, Width: width, Height: height},
	}
	if clientID != "" {
		message.ClientMessageID = &clientID
	}
	if replyTo > 0 {
		message.ReplyTo = &model.ReplyPreview{ID: replyTo}
	}

	// The file is written before the message, so it has to be taken back
	// whenever the message does not end up pointing at it: the send failed,
	// or it was a retry that returned the copy stored the first time.
	//
	// File được ghi trước tin nhắn, nên phải dọn đi mỗi khi tin nhắn rốt cuộc
	// không trỏ tới nó: gửi hỏng, hoặc đó là lần thử lại trả về bản đã lưu từ
	// lần đầu.
	sent := app.send(w, r, conversation, &message)
	if !sent || message.Image == nil || message.Image.Name != name {
		if err := app.chatImages.Remove(name); err != nil {
			app.logger.Warnw("could not remove an unused chat picture", "name", name, "error", err)
		}
	}
}

// serveMessageImageHandler godoc
//
//	@Summary		Load a picture sent in a conversation
//	@Description	Served through the conversation so that only its members can load it, which a static file could not check.
//	@Tags			Conversation
//	@Produce		jpeg
//	@Param			conversationID	path	int	true	"Conversation ID"
//	@Param			messageID		path	int	true	"Message ID"
//	@Success		200
//	@Failure		401	{object}	JSONError
//	@Failure		404	{object}	JSONError
//	@Router			/conversations/{conversationID}/messages/{messageID}/image [get]
func (app *application) serveMessageImageHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}
	messageID, err := readMessageID(r)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	message, err := app.store.Conversation.GetMessage(r.Context(), conversation.ID, messageID)
	if err != nil {
		app.groupError(w, r, err)
		return
	}
	if message.Image == nil {
		app.notFoundResponse(w, r, errors.New("this message has no picture"))
		return
	}
	file, ok := app.chatImages.Path(message.Image.Name)
	if !ok {
		app.notFoundResponse(w, r, errors.New("no such picture"))
		return
	}

	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	// private for the same reason as post pictures: no shared cache may keep
	// a copy to hand to someone outside the conversation.
	//
	// private vì cùng lý do với ảnh bài viết: không cache dùng chung nào được
	// giữ bản sao để đưa cho người ngoài cuộc trò chuyện.
	w.Header().Set("Cache-Control", "private, max-age=31536000, immutable")
	http.ServeFile(w, r, file)
}

type pushKey struct {
	// Empty when push is not set up on this server; the client then offers
	// nothing to switch on.
	//
	// Rỗng khi server này chưa cấu hình push; client khi đó không đề nghị bật.
	PublicKey string `json:"public_key"`
} //@name PushKeyViewModel

// pushKeyHandler godoc
//
//	@Summary		The key a browser subscribes to push with
//	@Description	The VAPID public key, which the browser needs to create a push subscription. Empty when push notifications are not configured on this server.
//	@Tags			Push
//	@Produce		json
//	@Success		200	{object}	PushKeyViewModelResponse
//	@Failure		401	{object}	JSONError
//	@Router			/push/public-key [get]
func (app *application) pushKeyHandler(w http.ResponseWriter, r *http.Request) {
	app.jsonResponse(w, r, http.StatusOK, pushKey{PublicKey: app.config.push.publicKey}, "push key")
}

type pushSubscriptionRequest struct {
	Endpoint string `json:"endpoint" validate:"required,url,max=2048"`
	Keys     struct {
		P256dh string `json:"p256dh" validate:"required,max=256"`
		Auth   string `json:"auth" validate:"required,max=256"`
	} `json:"keys"`
} //@name PushSubscriptionModel

// subscribePushHandler godoc
//
//	@Summary		Receive push notifications in this browser
//	@Description	Stores the subscription a browser created with PushManager.subscribe. From then on a message sent while you have no tab open arrives as a system notification. A browser already subscribed for someone else moves to you.
//	@Tags			Push
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		pushSubscriptionRequest	true	"PushSubscription.toJSON()"
//	@Success		200		{object}	MessageResponse
//	@Failure		400		{object}	JSONError
//	@Failure		401		{object}	JSONError
//	@Failure		500		{object}	JSONError
//	@Router			/push/subscriptions [post]
func (app *application) subscribePushHandler(w http.ResponseWriter, r *http.Request) {
	var req pushSubscriptionRequest
	if err := readJSONLenient(w, r, &req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	if err := Validate.Struct(req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	// Push services are always https. Anything else would have the server
	// make requests to wherever a client pointed it.
	//
	// Dịch vụ push luôn là https. Chấp nhận thứ khác là để server gửi request
	// tới bất cứ đâu client chỉ định.
	if u, err := url.Parse(req.Endpoint); err != nil || u.Scheme != "https" {
		app.badRequestResponse(w, r, errors.New("endpoint must be an https url"))
		return
	}

	err := app.store.Push.Save(r.Context(), store.PushSubscription{
		UserID: authUser(r).ID, Endpoint: req.Endpoint, P256dh: req.Keys.P256dh, Auth: req.Keys.Auth,
	})
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}
	app.jsonResponse(w, r, http.StatusOK, nil, "subscribed")
}

// unsubscribePushHandler godoc
//
//	@Summary		Stop push notifications in this browser
//	@Description	Removes one of your subscriptions, for example before signing out so the next person on this browser does not receive your messages. The endpoint goes in the query string, since a DELETE body is something many clients and proxies drop.
//	@Tags			Push
//	@Produce		json
//	@Param			endpoint	query		string	true	"The subscription's endpoint"
//	@Success		200			{object}	MessageResponse
//	@Failure		400			{object}	JSONError
//	@Failure		401			{object}	JSONError
//	@Failure		500			{object}	JSONError
//	@Router			/push/subscriptions [delete]
func (app *application) unsubscribePushHandler(w http.ResponseWriter, r *http.Request) {
	endpoint := r.URL.Query().Get("endpoint")
	if endpoint == "" || len(endpoint) > 2048 {
		app.badRequestResponse(w, r, errors.New("endpoint is required"))
		return
	}
	if err := app.store.Push.Delete(r.Context(), authUser(r).ID, endpoint); err != nil {
		app.internalServerError(w, r, err)
		return
	}
	app.jsonResponse(w, r, http.StatusOK, nil, "unsubscribed")
}

// readJSONLenient is readJSON without DisallowUnknownFields, for bodies the
// browser builds — PushSubscription.toJSON() includes expirationTime, and
// may grow more fields that this server has no use for.
//
// readJSONLenient là readJSON nhưng không DisallowUnknownFields, dành cho
// những body do trình duyệt dựng — PushSubscription.toJSON() có thêm
// expirationTime, và có thể có thêm trường khác mà server này không cần.
func readJSONLenient(w http.ResponseWriter, r *http.Request, data any) error {
	r.Body = http.MaxBytesReader(w, r.Body, 1<<16)
	return json.NewDecoder(r.Body).Decode(data)
}

type pushPayload struct {
	Title string `json:"title"`
	Body  string `json:"body"`
	URL   string `json:"url"`
	Tag   string `json:"tag"`
}

// pushMessage tells members who have no tab open that a message arrived.
//
// Only those not connected: anyone with the site open already sees the
// message, and a system notification on top of it would be the same news
// twice.
//
// It runs after the response, on its own goroutine and context. A push
// service can take seconds to answer, and the sender should not wait on
// strangers' browsers to see their own message go out.
//
// pushMessage báo cho những thành viên không mở tab nào rằng có tin mới.
//
// Chỉ những người không kết nối: ai đang mở trang thì đã thấy tin rồi, thêm
// một thông báo hệ thống nữa là cùng một tin hai lần.
//
// Nó chạy sau khi trả lời, trên goroutine và context riêng. Dịch vụ push có
// thể mất vài giây mới trả lời, và người gửi không nên phải chờ trình duyệt
// của người khác thì mới thấy tin của chính mình đi.
func (app *application) pushMessage(conversation *model.Conversation, message *model.Message, sender *model.User) {
	if app.config.push.privateKey == "" {
		return
	}

	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()

		ids, err := app.store.Conversation.MemberIDs(ctx, conversation.ID)
		if err != nil {
			app.logger.Warnw("push: could not list members", "conversation_id", conversation.ID, "error", err)
			return
		}
		var offline []int64
		for _, id := range ids {
			if id != sender.ID && !app.hub.IsOnline(id) {
				offline = append(offline, id)
			}
		}
		subs, err := app.store.Push.ForUsers(ctx, offline)
		if err != nil || len(subs) == 0 {
			if err != nil {
				app.logger.Warnw("push: could not load subscriptions", "error", err)
			}
			return
		}

		payload, err := json.Marshal(notificationFor(conversation, message, sender))
		if err != nil {
			return
		}

		for _, sub := range subs {
			resp, err := webpush.SendNotificationWithContext(ctx, payload, &webpush.Subscription{
				Endpoint: sub.Endpoint,
				Keys:     webpush.Keys{P256dh: sub.P256dh, Auth: sub.Auth},
			}, &webpush.Options{
				Subscriber:      app.config.push.subject,
				VAPIDPublicKey:  app.config.push.publicKey,
				VAPIDPrivateKey: app.config.push.privateKey,
				TTL:             24 * 60 * 60,
				Urgency:         webpush.UrgencyHigh,
				// One pending notification per conversation: someone who
				// comes back online after twenty messages gets one, not
				// twenty.
				//
				// Mỗi cuộc trò chuyện một thông báo đang chờ: ai đó online
				// lại sau hai mươi tin thì nhận một cái chứ không phải hai
				// mươi.
				Topic: fmt.Sprintf("c%d", conversation.ID),
			})
			if err != nil {
				app.logger.Warnw("push: send failed", "error", err)
				continue
			}
			resp.Body.Close()

			// 404 and 410 mean the browser threw the subscription away —
			// uninstalled, cleared, permission revoked. Keeping it would
			// only fail the same way on every message from now on.
			//
			// 404 và 410 nghĩa là trình duyệt đã bỏ đăng ký — gỡ cài đặt, xoá
			// dữ liệu, thu hồi quyền. Giữ lại chỉ để lần nào cũng hỏng y như
			// vậy với mọi tin nhắn từ giờ.
			if resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone {
				if err := app.store.Push.Forget(ctx, sub.Endpoint); err != nil {
					app.logger.Warnw("push: could not forget a dead subscription", "error", err)
				}
			} else if resp.StatusCode >= 400 {
				app.logger.Warnw("push: service refused", "status", resp.StatusCode)
			}
		}
	}()
}

// notificationFor words a message the way the system notification shows it:
// who it is from as the title, then the text, cut short.
//
// notificationFor viết một tin nhắn theo cách thông báo hệ thống hiển thị:
// tiêu đề là người gửi, rồi tới nội dung, cắt ngắn lại.
func notificationFor(conversation *model.Conversation, message *model.Message, sender *model.User) pushPayload {
	name := strings.TrimSpace(sender.FirstName + " " + sender.LastName)

	text := message.Content
	if message.Image != nil {
		text = strings.TrimSpace("📷 Ảnh " + text)
	}
	if utf8.RuneCountInString(text) > 120 {
		text = string([]rune(text)[:120]) + "…"
	}

	title := name
	if conversation.Type == store.ConversationGroup {
		title = conversation.Name
		text = sender.FirstName + ": " + text
	}

	return pushPayload{
		Title: title,
		Body:  text,
		URL:   fmt.Sprintf("/messages/%d", conversation.ID),
		Tag:   fmt.Sprintf("conversation-%d", conversation.ID),
	}
}
