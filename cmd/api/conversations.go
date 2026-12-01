package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/annguyen0511/social/internal/model"
	"github.com/annguyen0511/social/internal/store"
	"github.com/go-chi/chi/v5"
)

const conversationContextKey contextKey = "conversation"

const (
	defaultMessagePage = 30
	maxMessagePage     = 100
)

// conversationContextMiddleware loads the conversation in the URL as the
// signed-in user sees it, and stops anyone who is not a member.
//
// Somebody outside the conversation gets 404, not 403: "forbidden" would
// confirm that a chat with that id exists and that they are being kept out
// of it. A member who has left a group is outside it too.
//
// conversationContextMiddleware nạp cuộc trò chuyện ghi trên URL theo góc
// nhìn của người đang đăng nhập, và chặn bất kỳ ai không phải thành viên.
//
// Người ngoài nhận 404 chứ không phải 403: "không được phép" sẽ xác nhận rằng
// có một cuộc chat mang id đó và họ đang bị gạt ra ngoài. Thành viên đã rời
// nhóm cũng là người ngoài.
func (app *application) conversationContextMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id, err := strconv.ParseInt(chi.URLParam(r, "conversationID"), 10, 64)
		if err != nil {
			app.badRequestResponse(w, r, err)
			return
		}

		conversation, err := app.store.Conversation.Get(r.Context(), authUser(r).ID, id)
		if err != nil {
			switch {
			case errors.Is(err, store.ErrNotFound):
				app.notFoundResponse(w, r, err)
			default:
				app.internalServerError(w, r, err)
			}
			return
		}

		ctx := context.WithValue(r.Context(), conversationContextKey, conversation)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func getConversationFromContext(r *http.Request) (*model.Conversation, bool) {
	c, ok := r.Context().Value(conversationContextKey).(*model.Conversation)
	return c, ok
}

var errConversationMissing = errors.New("conversation missing from request context")

// listConversationsHandler godoc
//
//	@Summary		List my conversations
//	@Description	The inbox: every conversation you are still in, the most recently active first. Each one carries its last message, how many messages you have not read (capped at 100) and whether you can still write to it.
//	@Tags			Conversation
//	@Produce		json
//	@Param			page		query		int	false	"Page number, starting at 1"	default(1)	minimum(1)
//	@Param			page_size	query		int	false	"Items per page"				default(20)	minimum(1)	maximum(100)
//	@Success		200			{object}	ConversationViewModelPaginationResponse
//	@Failure		400			{object}	JSONError
//	@Failure		401			{object}	JSONError
//	@Failure		500			{object}	JSONError
//	@Router			/conversations [get]
func (app *application) listConversationsHandler(w http.ResponseWriter, r *http.Request) {
	page, err := readPagination(r)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	items, total, err := app.store.Conversation.List(r.Context(), authUser(r).ID, page)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	for i := range items {
		app.withPresence(&items[i])
	}
	app.jsonResponse(w, r, http.StatusOK, newPagination(items, page, total), "conversations retrieved successfully")
}

// unreadConversationsHandler godoc
//
//	@Summary		How many conversations have something I have not read
//	@Description	The number on the messages icon. It counts conversations, not messages, so one busy group cannot fill the badge on its own.
//	@Tags			Conversation
//	@Produce		json
//	@Success		200	{object}	UnreadCountViewModelResponse
//	@Failure		401	{object}	JSONError
//	@Failure		500	{object}	JSONError
//	@Router			/conversations/unread-count [get]
func (app *application) unreadConversationsHandler(w http.ResponseWriter, r *http.Request) {
	count, err := app.store.Conversation.UnreadCount(r.Context(), authUser(r).ID)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	app.jsonResponse(w, r, http.StatusOK, unreadCount{Count: count}, "unread count retrieved successfully")
}

type openDirectRequest struct {
	UserID int64 `json:"user_id" validate:"required,gt=0" example:"42"`
} //@name OpenDirectConversationModel

// openDirectConversationHandler godoc
//
//	@Summary		Open a direct chat with somebody
//	@Description	Returns the one direct conversation between you and that person, starting it if there is none yet. Starting one needs the two of you to follow each other; a chat that already exists is returned either way, with can_message saying whether you can still write to it.
//	@Tags			Conversation
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		openDirectRequest				true	"Who to talk to"
//	@Success		200		{object}	ConversationViewModelResponse	"The chat already existed"
//	@Success		201		{object}	ConversationViewModelResponse	"A new chat was started"
//	@Failure		400		{object}	JSONError
//	@Failure		401		{object}	JSONError
//	@Failure		403		{object}	JSONError	"The two of you do not follow each other"
//	@Failure		404		{object}	JSONError
//	@Failure		500		{object}	JSONError
//	@Router			/conversations/direct [post]
func (app *application) openDirectConversationHandler(w http.ResponseWriter, r *http.Request) {
	var req openDirectRequest
	if err := readJSON(w, r, &req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	if err := Validate.Struct(req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	me := authUser(r).ID
	if req.UserID == me {
		app.badRequestResponse(w, r, errors.New("you cannot open a chat with yourself"))
		return
	}

	id, created, err := app.store.Conversation.OpenDirect(r.Context(), me, req.UserID)
	if err != nil {
		switch {
		// A block reads as the person not being there, the same as on their
		// profile.
		//
		// Bị chặn thì trông như người đó không tồn tại, giống trên trang cá
		// nhân của họ.
		case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrBlocked):
			app.notFoundResponse(w, r, err)
		case errors.Is(err, store.ErrCannotMessage):
			app.forbiddenResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	conversation, err := app.store.Conversation.Get(r.Context(), me, id)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	status := http.StatusOK
	if created {
		status = http.StatusCreated
	}
	app.withPresence(conversation)
	app.jsonResponse(w, r, status, conversation, "conversation opened")
}

// getConversationHandler godoc
//
//	@Summary		Get one conversation
//	@Description	The header of an open chat: who it is with, what you last read and whether you can write to it.
//	@Tags			Conversation
//	@Produce		json
//	@Param			conversationID	path		int	true	"Conversation ID"
//	@Success		200				{object}	ConversationViewModelResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		404				{object}	JSONError	"No such conversation, or you are not in it"
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID} [get]
func (app *application) getConversationHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}
	app.withPresence(conversation)
	app.jsonResponse(w, r, http.StatusOK, conversation, "conversation retrieved successfully")
}

type messagePage struct {
	Items []model.Message `json:"items"`
	// Whether there is more in the direction asked for: older messages for
	// before, newer ones for after.
	//
	// Còn nữa theo hướng đã hỏi hay không: tin cũ hơn với before, tin mới hơn
	// với after.
	HasMore bool `json:"has_more" example:"true"`
} //@name MessagePageViewModel

// listMessagesHandler godoc
//
//	@Summary		Read the messages of a conversation
//	@Description	Pages through by message id rather than page number, since new messages keep arriving at one end. With neither cursor you get the newest messages. before=<id> goes back through history; after=<id> catches up from the last message you have, which is what to ask for when the event stream says this conversation moved. Every page comes back oldest first.
//	@Tags			Conversation
//	@Produce		json
//	@Param			conversationID	path		int	true	"Conversation ID"
//	@Param			before			query		int	false	"Messages older than this id"
//	@Param			after			query		int	false	"Messages newer than this id"
//	@Param			limit			query		int	false	"How many"	default(30)	minimum(1)	maximum(100)
//	@Success		200				{object}	MessagePageViewModelResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/messages [get]
func (app *application) listMessagesHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	query := r.URL.Query()
	before, err := readCursor(query.Get("before"), "before")
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	after, err := readCursor(query.Get("after"), "after")
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	if before > 0 && after > 0 {
		app.badRequestResponse(w, r, errors.New("use before or after, not both"))
		return
	}

	limit, err := readPositiveInt(query, "limit", defaultMessagePage)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	if limit > maxMessagePage {
		app.badRequestResponse(w, r, fmt.Errorf("limit must be at most %d", maxMessagePage))
		return
	}

	items, more, err := app.store.Conversation.Messages(r.Context(), conversation.ID, before, after, limit)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	app.jsonResponse(w, r, http.StatusOK, messagePage{Items: items, HasMore: more}, "messages retrieved successfully")
}

func readCursor(raw, name string) (int64, error) {
	if raw == "" {
		return 0, nil
	}
	n, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || n < 1 {
		return 0, fmt.Errorf("%s must be a positive message id", name)
	}
	return n, nil
}

type sendMessageRequest struct {
	Content string `json:"content" validate:"required,max=4000" example:"Tối nay đi ăn không?"`

	// Optional, but a client that retries should send one: the same id twice
	// returns the message already stored rather than posting it again.
	//
	// Không bắt buộc, nhưng client có thử lại thì nên gửi: cùng một id hai
	// lần sẽ trả về tin đã lưu chứ không đăng thêm lần nữa.
	ClientMessageID string `json:"client_message_id" validate:"omitempty,uuid" example:"7d444840-9dc0-11d1-b245-5ffdce74fad2"`

	// The message this one answers, if any. It must be in the same
	// conversation.
	//
	// Tin mà tin này trả lời, nếu có. Phải nằm trong cùng cuộc trò chuyện.
	ReplyToID int64 `json:"reply_to_id" validate:"omitempty,gt=0" example:"41"`
} //@name SendMessageModel

// sendMessageHandler godoc
//
//	@Summary		Send a message
//	@Description	Posts a message and nudges every member over the event stream. In a direct chat the two of you must still follow each other. Sending the same client_message_id again returns the message already stored instead of a second copy.
//	@Tags			Conversation
//	@Accept			json
//	@Produce		json
//	@Param			conversationID	path		int					true	"Conversation ID"
//	@Param			payload			body		sendMessageRequest	true	"The message"
//	@Success		201				{object}	MessageViewModelResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		403				{object}	JSONError	"The two of you no longer follow each other"
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/messages [post]
func (app *application) sendMessageHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	var req sendMessageRequest
	if err := readJSON(w, r, &req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	// Trimmed before validating, so a message of nothing but spaces fails
	// "required" rather than being stored as a blank bubble.
	//
	// Cắt khoảng trắng trước khi kiểm, để một tin chỉ toàn dấu cách trượt
	// "required" chứ không thành một bong bóng trống.
	req.Content = strings.TrimSpace(req.Content)
	if err := Validate.Struct(req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	message := model.Message{ConversationID: conversation.ID, Content: req.Content}
	if req.ClientMessageID != "" {
		message.ClientMessageID = &req.ClientMessageID
	}
	if req.ReplyToID > 0 {
		message.ReplyTo = &model.ReplyPreview{ID: req.ReplyToID}
	}

	app.send(w, r, conversation, &message)
}

// send stores a message and answers with it, then pushes a notification to
// members who are not on the site. Shared by text and picture messages.
//
// send lưu một tin và trả lời bằng chính tin đó, rồi gửi thông báo đẩy cho
// những thành viên không đang mở trang. Dùng chung cho tin chữ và tin ảnh.
func (app *application) send(w http.ResponseWriter, r *http.Request, conversation *model.Conversation, message *model.Message) bool {
	sender := authUser(r)
	if err := app.store.Conversation.Send(r.Context(), sender.ID, message); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			app.notFoundResponse(w, r, err)
		case errors.Is(err, store.ErrCannotMessage):
			app.forbiddenResponse(w, r, err)
		case errors.Is(err, store.ErrReplyNotFound):
			app.badRequestResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return false
	}

	app.pushMessage(conversation, message, sender)
	app.jsonResponse(w, r, http.StatusCreated, message, "message sent")
	return true
}

type readConversationRequest struct {
	MessageID int64 `json:"message_id" validate:"required,gt=0" example:"1024"`
} //@name ReadConversationModel

// readConversationHandler godoc
//
//	@Summary		Mark a conversation read up to a message
//	@Description	Moves your read position forward to that message. It never moves backwards, so an older tab reporting an earlier message changes nothing. An id that is not in this conversation changes nothing either.
//	@Tags			Conversation
//	@Accept			json
//	@Produce		json
//	@Param			conversationID	path		int						true	"Conversation ID"
//	@Param			payload			body		readConversationRequest	true	"The last message you have seen"
//	@Success		200				{object}	MessageResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/read [put]
func (app *application) readConversationHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	var req readConversationRequest
	if err := readJSON(w, r, &req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	if err := Validate.Struct(req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := app.store.Conversation.MarkRead(r.Context(), authUser(r).ID, conversation.ID, req.MessageID); err != nil {
		app.internalServerError(w, r, err)
		return
	}
	app.jsonResponse(w, r, http.StatusOK, nil, "conversation marked as read")
}
