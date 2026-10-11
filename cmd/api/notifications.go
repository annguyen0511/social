package main

import (
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"
)

// listNotificationsHandler godoc
//
//	@Summary		List my notifications
//	@Description	Returns the signed-in user's notifications, newest first. Each one carries the person who caused it and enough of the post or comment to say what it was about, so the list needs no follow-up requests. Nothing is marked read by reading it.
//	@Tags			Notification
//	@Produce		json
//	@Param			page		query		int	false	"Page number, starting at 1"	default(1)	minimum(1)
//	@Param			page_size	query		int	false	"Items per page"				default(20)	minimum(1)	maximum(100)
//	@Success		200			{object}	NotificationViewModelPaginationResponse
//	@Failure		400			{object}	JSONError
//	@Failure		401			{object}	JSONError
//	@Failure		500			{object}	JSONError
//	@Router			/notifications [get]
func (app *application) listNotificationsHandler(w http.ResponseWriter, r *http.Request) {
	page, err := readPagination(r)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}

	items, total, err := app.store.Notification.List(r.Context(), authUser(r).ID, page)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	app.jsonResponse(w, r, http.StatusOK, newPagination(items, page, total), "notifications retrieved successfully")
}

type unreadCount struct {
	Count int64 `json:"count" example:"3"`
} //@name UnreadCountViewModel

// unreadNotificationsHandler godoc
//
//	@Summary		How many notifications I have not read
//	@Description	The number on the bell. Kept apart from the list because it is asked for on every page load by every open tab, and it answers from an index holding only unread rows.
//	@Tags			Notification
//	@Produce		json
//	@Success		200	{object}	UnreadCountViewModelResponse
//	@Failure		401	{object}	JSONError
//	@Failure		500	{object}	JSONError
//	@Router			/notifications/unread-count [get]
func (app *application) unreadNotificationsHandler(w http.ResponseWriter, r *http.Request) {
	count, err := app.store.Notification.UnreadCount(r.Context(), authUser(r).ID)
	if err != nil {
		app.internalServerError(w, r, err)
		return
	}

	app.jsonResponse(w, r, http.StatusOK, unreadCount{Count: count}, "unread count retrieved successfully")
}

// readAllNotificationsHandler godoc
//
//	@Summary		Mark every notification read
//	@Description	Clears the bell. Rows already read keep the moment they were first seen, so opening the list twice does not rewrite when it happened.
//	@Tags			Notification
//	@Produce		json
//	@Success		200	{object}	MessageResponse
//	@Failure		401	{object}	JSONError
//	@Failure		500	{object}	JSONError
//	@Router			/notifications/read [put]
func (app *application) readAllNotificationsHandler(w http.ResponseWriter, r *http.Request) {
	app.markRead(w, r, 0)
}

// readNotificationHandler godoc
//
//	@Summary		Mark one notification read
//	@Description	Marks a single notification read, for when somebody opens one without clearing the rest. An id belonging to somebody else simply matches nothing, so it cannot be used to discover whether a notification exists.
//	@Tags			Notification
//	@Produce		json
//	@Param			notificationID	path		int	true	"Notification ID"
//	@Success		200				{object}	MessageResponse
//	@Failure		400				{object}	JSONError
//	@Failure		401				{object}	JSONError
//	@Failure		500				{object}	JSONError
//	@Router			/notifications/{notificationID}/read [put]
func (app *application) readNotificationHandler(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(chi.URLParam(r, "notificationID"), 10, 64)
	if err != nil {
		app.badRequestResponse(w, r, err)
		return
	}
	app.markRead(w, r, id)
}

// markRead is the body both handlers share. id of 0 means every one of them.
//
// No 404 when nothing matched. The update is scoped to the caller's own
// rows, so an id that hits nothing is either already read or somebody
// else's — and answering differently for the second case would turn this
// into a way to probe whether a given notification exists.
//
// markRead là phần thân mà cả hai handler dùng chung. id bằng 0 nghĩa là tất
// cả.
//
// Không trả 404 khi không khớp dòng nào. Lệnh cập nhật chỉ chạm tới các dòng
// của chính người gọi, nên một id không khớp gì thì hoặc là đã đọc rồi, hoặc
// là của người khác — mà trả lời khác đi cho trường hợp thứ hai sẽ biến chỗ
// này thành đường dò xem một thông báo có tồn tại hay không.
func (app *application) markRead(w http.ResponseWriter, r *http.Request, id int64) {
	if err := app.store.Notification.MarkRead(r.Context(), authUser(r).ID, id); err != nil {
		app.internalServerError(w, r, err)
		return
	}
	app.jsonResponse(w, r, http.StatusOK, nil, "notifications marked as read")
}
