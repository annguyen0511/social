package main

import (
	"errors"
	"net/http"
	"strconv"

	"github.com/annguyen0511/social/internal/model"
	"github.com/annguyen0511/social/internal/store"
	"github.com/go-chi/chi/v5"
)

type createCommentRequest struct {
	Content string `json:"content" validate:"required,max=1000" example:"Clean write-up, easy to follow."`
	// ParentID turns this into a reply. Replies are one level deep: pointing
	// it at a reply attaches to that reply's own parent instead, so the
	// client cannot create a third level even by asking for one.
	//
	// ParentID biến cái này thành một trả lời. Trả lời chỉ sâu một cấp: trỏ
	// nó vào một trả lời thì nó sẽ gắn vào parent của chính trả lời đó, nên
	// client không tạo được cấp thứ ba kể cả khi cố xin.
	ParentID *int64 `json:"parent_id" example:"12"`
} //@name CommentCreateModel

// createCommentHandler godoc
//
//	@Summary		Comment on a post
//	@Description	Adds a comment to a post, or a reply when parent_id is given. Names written as @username are linked when they belong to someone the author follows and who follows back; any other name stays plain text. Unlike most endpoints this one returns the comment itself, not the Response envelope.
//	@Tags			Comment
//	@Accept			json
//	@Produce		json
//	@Param			postID	path		int						true	"Post ID"
//	@Param			payload	body		createCommentRequest	true	"Comment to create"
//	@Success		201		{object}	model.Comment
//	@Failure		400		{object}	JSONError
//	@Failure		404		{object}	JSONError	"The post, or the comment being replied to, does not exist"
//	@Failure		500		{object}	JSONError
//	@Router			/posts/{postID}/comment [post]
func (app *application) createCommentHandler(w http.ResponseWriter, r *http.Request) {
	var req createCommentRequest
	postIdStr := chi.URLParam(r, "postID")
	postId, err := strconv.ParseInt(postIdStr, 10, 64)

	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	if err := readJSON(w, r, &req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	if err := Validate.Struct(req); err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	comment := model.Comment{
		PostID:   postId,
		UserID:   authUser(r).ID,
		ParentID: req.ParentID,
		Content:  req.Content,
	}

	if err := app.store.Comment.Create(r.Context(), &comment); err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			// Only reachable with a parent_id: the post itself was checked
			// by the middleware before this ran.
			//
			// Chỉ tới được khi có parent_id: bản thân bài viết đã được
			// middleware kiểm trước khi hàm này chạy.
			app.notFoundResponse(w, r, errors.New("the comment being replied to does not exist on this post"))
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	if err := writeJSON(w, http.StatusCreated, comment); err != nil {
		app.internalServerError(w, r, err)
		return
	}
}

// listRepliesHandler godoc
//
//	@Summary		List every reply in a thread
//	@Description	Returns all replies to one top-level comment, oldest first, for the "see all N replies" line. Replies by anyone the reader has blocked, or who has blocked them, are left out — so the count shown on the comment and the list returned here agree.
//	@Tags			Comment
//	@Produce		json
//	@Param			postID		path		int	true	"Post ID"
//	@Param			commentID	path		int	true	"Top-level comment ID"
//	@Success		200			{array}		model.Comment
//	@Failure		400			{object}	JSONError
//	@Failure		404			{object}	JSONError	"No such top-level comment on this post"
//	@Failure		500			{object}	JSONError
//	@Router			/posts/{postID}/comments/{commentID}/replies [get]
func (app *application) listRepliesHandler(w http.ResponseWriter, r *http.Request) {
	post, ok := getPostFromContext(r)
	if !ok {
		app.internalServerError(w, r, errPostMissing)
		return
	}

	commentID, err := strconv.ParseInt(chi.URLParam(r, "commentID"), 10, 64)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	replies, err := app.store.Comment.GetReplies(r.Context(), post.ID, commentID, authUser(r).ID)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrNotFound):
			app.notFoundResponse(w, r, err)
		default:
			app.internalServerError(w, r, err)
		}
		return
	}

	if err := writeJSON(w, http.StatusOK, replies); err != nil {
		app.internalServerError(w, r, err)
	}
}
