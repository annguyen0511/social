package main

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/annguyen0511/social/internal/model"
	"github.com/annguyen0511/social/internal/store"
	"github.com/go-chi/chi/v5"
)

// groupError answers for the errors the group and reaction store calls share.
// groupError trả lời cho những lỗi mà các lời gọi store về nhóm và reaction
// dùng chung.
func (app *application) groupError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, store.ErrBlocked):
		app.notFoundResponse(w, r, err)
	case errors.Is(err, store.ErrCannotMessage), errors.Is(err, store.ErrNotOwner):
		app.forbiddenResponse(w, r, err)
	case errors.Is(err, store.ErrNotGroup), errors.Is(err, store.ErrGroupFull), errors.Is(err, store.ErrGroupEmpty):
		app.badRequestResponse(w, r, err)
	default:
		app.internalServerError(w, r, err)
	}
}

type createGroupRequest struct {
	Name string `json:"name" validate:"required,max=100" example:"Nhóm đi Đà Lạt"`

	// Everyone to add besides yourself. Each of them must follow you back.
	// Những người cần thêm ngoài chính bạn. Từng người phải theo dõi lại bạn.
	MemberIDs []int64 `json:"member_ids" validate:"required,min=1,max=19,dive,gt=0" example:"12,34"`
} //@name CreateGroupModel

// createGroupHandler godoc
//
//	@Summary		Start a group chat
//	@Description	Creates a group with you as its owner. Everyone added must follow you back, and a group holds at most 20 people counting you. A system line records who started it.
//	@Tags			Conversation
//	@Accept			json
//	@Produce		json
//	@Param			payload	body		createGroupRequest	true	"Name and members"
//	@Success		201		{object}	ConversationViewModelResponse
//	@Failure		400		{object}	JSONError
//	@Failure		401		{object}	JSONError
//	@Failure		403		{object}	JSONError	"Someone in the list does not follow you back"
//	@Failure		500		{object}	JSONError
//	@Router			/conversations/group [post]
func (app *application) createGroupHandler(w http.ResponseWriter, r *http.Request) {
	var req createGroupRequest
	if err := readJSON(w, r, &req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if err := Validate.Struct(req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	me := authUser(r).ID
	id, err := app.store.Conversation.CreateGroup(r.Context(), me, req.Name, req.MemberIDs)
	if err != nil {
		app.groupError(w, r, err)
		return
	}

	conversation, err := app.store.Conversation.Get(r.Context(), me, id)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}
	app.withPresence(conversation)
	app.jsonResponse(w, r, http.StatusCreated, conversation, "group created")
}

type renameRequest struct {
	Name string `json:"name" validate:"required,max=100" example:"Nhóm đi Đà Lạt"`
} //@name RenameConversationModel

// renameConversationHandler godoc
//
//	@Summary		Rename a group
//	@Description	Any member may rename a group; a system line records who did and to what. A direct chat has no name of its own and answers 400.
//	@Tags			Conversation
//	@Accept			json
//	@Produce		json
//	@Param			conversationID	path		int				true	"Conversation ID"
//	@Param			payload			body		renameRequest	true	"The new name"
//	@Success		200				{object}	ConversationViewModelResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID} [patch]
func (app *application) renameConversationHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	var req renameRequest
	if err := readJSON(w, r, &req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	req.Name = strings.TrimSpace(req.Name)
	if err := Validate.Struct(req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	me := authUser(r).ID
	if err := app.store.Conversation.Rename(r.Context(), me, conversation.ID, req.Name); err != nil {
		app.groupError(w, r, err)
		return
	}

	updated, err := app.store.Conversation.Get(r.Context(), me, conversation.ID)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}
	app.withPresence(updated)
	app.jsonResponse(w, r, http.StatusOK, updated, "group renamed")
}

// listMembersHandler godoc
//
//	@Summary		List who is in a conversation
//	@Description	Everyone still in it, the owner first and then in the order they joined. People who have left are not listed.
//	@Tags			Conversation
//	@Produce		json
//	@Param			conversationID	path		int	true	"Conversation ID"
//	@Success		200				{object}	MemberViewModelListResponse
//	@Failure		401				{object}	JSONError
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/members [get]
func (app *application) listMembersHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	members, err := app.store.Conversation.Members(r.Context(), conversation.ID)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}
	app.membersPresence(members)
	app.jsonResponse(w, r, http.StatusOK, members, "members retrieved successfully")
}

type addMembersRequest struct {
	UserIDs []int64 `json:"user_ids" validate:"required,min=1,max=19,dive,gt=0" example:"56"`
} //@name AddMembersModel

type addMembersResult struct {
	Added   int            `json:"added" example:"1"`
	Members []model.Member `json:"members"`
} //@name AddMembersViewModel

// addMembersHandler godoc
//
//	@Summary		Add people to a group
//	@Description	Any member may add people they follow mutually. Someone already in the group is skipped, not refused. Someone who left and is added back can read the history again. The group holds at most 20 people.
//	@Tags			Conversation
//	@Accept			json
//	@Produce		json
//	@Param			conversationID	path		int					true	"Conversation ID"
//	@Param			payload			body		addMembersRequest	true	"Who to add"
//	@Success		200				{object}	AddMembersViewModelResponse
//	@Failure		400				{object}	JSONError	"Not a group, or it would pass 20 people"
//	@Failure		401				{object}	JSONError
//	@Failure		403				{object}	JSONError	"Someone in the list does not follow you back"
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/members [post]
func (app *application) addMembersHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	var req addMembersRequest
	if err := readJSON(w, r, &req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	if err := Validate.Struct(req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	added, err := app.store.Conversation.AddMembers(r.Context(), authUser(r).ID, conversation.ID, req.UserIDs)
	if err != nil {
		app.groupError(w, r, err)
		return
	}

	members, err := app.store.Conversation.Members(r.Context(), conversation.ID)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}
	app.membersPresence(members)
	app.jsonResponse(w, r, http.StatusOK, addMembersResult{Added: added, Members: members}, "members added")
}

// removeMemberHandler godoc
//
//	@Summary		Remove someone from a group
//	@Description	Only the owner may, and not themselves: to go, leave. The person removed can no longer read the group.
//	@Tags			Conversation
//	@Produce		json
//	@Param			conversationID	path		int	true	"Conversation ID"
//	@Param			userID			path		int	true	"Who to remove"
//	@Success		200				{object}	MessageResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		403				{object}	JSONError	"You are not the owner"
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/members/{userID} [delete]
func (app *application) removeMemberHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	userID, err := strconv.ParseInt(chi.URLParam(r, "userID"), 10, 64)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	me := authUser(r).ID
	if userID == me {
		app.badRequestResponse(w, r, errors.New("to leave a group, use /leave"))
		return
	}

	if err := app.store.Conversation.RemoveMember(r.Context(), me, conversation.ID, userID); err != nil {
		app.groupError(w, r, err)
		return
	}
	app.jsonResponse(w, r, http.StatusOK, nil, "member removed")
}

// leaveConversationHandler godoc
//
//	@Summary		Leave a group
//	@Description	Takes you out of the group. From then on you cannot read it, older messages included. If you were the owner, whoever has been in the group longest takes over. A direct chat cannot be left.
//	@Tags			Conversation
//	@Produce		json
//	@Param			conversationID	path		int	true	"Conversation ID"
//	@Success		200				{object}	MessageResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/leave [post]
func (app *application) leaveConversationHandler(w http.ResponseWriter, r *http.Request) {
	conversation, ok := getConversationFromContext(r)
	if !ok {
		app.internalServerError(w, r, errConversationMissing)
		return
	}

	if err := app.store.Conversation.Leave(r.Context(), authUser(r).ID, conversation.ID); err != nil {
		app.groupError(w, r, err)
		return
	}
	app.jsonResponse(w, r, http.StatusOK, nil, "left the group")
}

func readMessageID(r *http.Request) (int64, error) {
	return strconv.ParseInt(chi.URLParam(r, "messageID"), 10, 64)
}

// getMessageHandler godoc
//
//	@Summary		Get one message
//	@Description	One message with its reactions, for refreshing a single bubble when the event stream says its reactions changed.
//	@Tags			Conversation
//	@Produce		json
//	@Param			conversationID	path		int	true	"Conversation ID"
//	@Param			messageID		path		int	true	"Message ID"
//	@Success		200				{object}	MessageViewModelResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/messages/{messageID} [get]
func (app *application) getMessageHandler(w http.ResponseWriter, r *http.Request) {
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
	app.jsonResponse(w, r, http.StatusOK, message, "message retrieved successfully")
}

type reactRequest struct {
	Emoji string `json:"emoji" validate:"required" example:"👍"`
} //@name ReactModel

// reactHandler godoc
//
//	@Summary		React to a message
//	@Description	Sets your reaction, replacing any you had on that message. Any single emoji is accepted, skin tones and flags included; text is not. System lines cannot be reacted to. Everyone in the conversation is told over the event stream.
//	@Tags			Conversation
//	@Accept			json
//	@Produce		json
//	@Param			conversationID	path		int				true	"Conversation ID"
//	@Param			messageID		path		int				true	"Message ID"
//	@Param			payload			body		reactRequest	true	"Which emoji"
//	@Success		200				{object}	MessageViewModelResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/messages/{messageID}/reaction [put]
func (app *application) reactHandler(w http.ResponseWriter, r *http.Request) {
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

	var req reactRequest
	if err := readJSON(w, r, &req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	if !store.ValidReaction(req.Emoji) {
		app.badRequestResponse(w, r, errors.New("emoji must be exactly one emoji"))
		return
	}

	if err := app.store.Conversation.React(r.Context(), authUser(r).ID, conversation.ID, messageID, req.Emoji); err != nil {
		app.groupError(w, r, err)
		return
	}
	app.respondWithMessage(w, r, conversation.ID, messageID)
}

// unreactHandler godoc
//
//	@Summary		Take back a reaction
//	@Description	Removes your reaction from a message. Having none already is not an error.
//	@Tags			Conversation
//	@Produce		json
//	@Param			conversationID	path		int	true	"Conversation ID"
//	@Param			messageID		path		int	true	"Message ID"
//	@Success		200				{object}	MessageViewModelResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		404				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/conversations/{conversationID}/messages/{messageID}/reaction [delete]
func (app *application) unreactHandler(w http.ResponseWriter, r *http.Request) {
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

	if err := app.store.Conversation.Unreact(r.Context(), authUser(r).ID, conversation.ID, messageID); err != nil {
		app.groupError(w, r, err)
		return
	}
	app.respondWithMessage(w, r, conversation.ID, messageID)
}

// respondWithMessage answers a reaction change with the message as it now
// stands, so the client that made the change can draw it without waiting for
// the event stream.
//
// respondWithMessage trả lời một lần đổi reaction bằng chính tin nhắn ở trạng
// thái mới, để client vừa thao tác vẽ được ngay mà không phải đợi luồng sự
// kiện.
func (app *application) respondWithMessage(w http.ResponseWriter, r *http.Request, conversationID, messageID int64) {
	message, err := app.store.Conversation.GetMessage(r.Context(), conversationID, messageID)
	if err != nil {
		app.groupError(w, r, err)
		return
	}
	app.jsonResponse(w, r, http.StatusOK, message, "reaction saved")
}
