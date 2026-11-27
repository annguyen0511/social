package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/annguyen0511/social/internal/model"
	"github.com/annguyen0511/social/internal/realtime"
	"github.com/annguyen0511/social/internal/store"
)

// heartbeat keeps the connection from being mistaken for a dead one.
//
// A stream can sit silent for hours, and anything between the browser and
// here — cloudflared, a load balancer, a phone's carrier NAT — will close an
// idle connection without telling either side. A comment line every 25
// seconds is below every common idle limit and costs two bytes.
//
// heartbeat giữ cho kết nối không bị nhầm là đã chết.
//
// Một stream có thể im lặng hàng giờ, mà bất cứ thứ gì nằm giữa trình duyệt
// và đây — cloudflared, một bộ cân bằng tải, NAT của nhà mạng — đều sẽ đóng
// một kết nối nhàn rỗi mà không báo cho bên nào cả. Một dòng chú thích mỗi
// 25 giây thì thấp hơn mọi ngưỡng nhàn rỗi thường gặp và tốn hai byte.
const heartbeat = 25 * time.Second

// eventsHandler godoc
//
//	@Summary		Stream of things that changed
//	@Description	A Server-Sent Events stream. Each message names what changed — "notification", "feed" or "message" — and carries nothing else except, for "message", the conversation_id it happened in; the client refetches through the ordinary endpoints, which already apply its reader's own block rules and visibility. The connection stays open and sends a comment line every 25 seconds so that proxies do not close it.
//	@Tags			Notification
//	@Produce		text/event-stream
//	@Success		200
//	@Failure		401	{object}	JSONError
//	@Router			/events [get]
func (app *application) eventsHandler(w http.ResponseWriter, r *http.Request) {
	// The server has WriteTimeout set to 30 seconds, which is right for
	// every other route and fatal here: it is measured from the end of the
	// request headers and applies to a streaming body too, so without this
	// the stream would be cut at 30 seconds. EventSource would reconnect
	// each time, leaving something that looks like it works while costing
	// more than the polling it replaced.
	//
	// Server đặt WriteTimeout 30 giây, đúng cho mọi route khác và chí mạng ở
	// đây: nó tính từ lúc đọc xong header và áp cả cho thân response dạng
	// dòng chảy, nên thiếu dòng này thì stream bị cắt ở giây thứ 30.
	// EventSource sẽ kết nối lại mỗi lần, để lại một thứ trông như đang chạy
	// mà tốn hơn chính cái polling nó thay thế.
	rc := http.NewResponseController(w)
	if err := rc.SetWriteDeadline(time.Time{}); err != nil {
		app.internalServerError(w, r, err)
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")

	// Tells nginx and cloudflared not to hold the body back waiting for
	// more. Without it they buffer, and events arrive in clumps minutes
	// late — which defeats the only reason this endpoint exists.
	//
	// Bảo nginx và cloudflared đừng giữ lại thân response để chờ thêm.
	// Thiếu nó thì chúng gom bộ đệm, và sự kiện tới thành từng cục chậm hàng
	// phút — đúng thứ phủ nhận lý do duy nhất endpoint này tồn tại.
	w.Header().Set("X-Accel-Buffering", "no")

	events, unsubscribe := app.hub.Subscribe(authUser(r).ID)
	defer unsubscribe()

	// An opening comment so the browser sees headers and a first byte at
	// once. EventSource does not fire onopen until something arrives, and a
	// proxy may not forward the headers alone.
	//
	// Một dòng chú thích mở đầu để trình duyệt nhận được header và byte đầu
	// tiên cùng lúc. EventSource không bắn onopen cho tới khi có gì đó tới
	// nơi, mà một proxy có thể không chuyển tiếp mỗi phần header.
	if _, err := fmt.Fprint(w, ": open\n\n"); err != nil {
		return
	}
	if err := rc.Flush(); err != nil {
		return
	}

	ticker := time.NewTicker(heartbeat)
	defer ticker.Stop()

	for {
		select {
		case <-r.Context().Done():
			// The reader closed the tab, or the connection died. Returning
			// runs the deferred unsubscribe, which is the only thing that
			// keeps the hub from filling with channels nobody reads.
			//
			// Người đọc đã đóng tab, hoặc kết nối đã chết. Trả về sẽ chạy
			// unsubscribe đã defer, và đó là thứ duy nhất giữ cho hub không
			// đầy những channel không ai đọc.
			return

		case e := <-events:
			data, err := json.Marshal(e)
			if err != nil {
				return
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", e.Kind, data); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}

		case <-ticker.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			if err := rc.Flush(); err != nil {
				return
			}
		}
	}
}

// withEvents gives each request a collector and sends whatever landed in it
// once the handler is done.
//
// Afterwards, not during: the store records who to nudge while still inside
// a transaction, and withTx discards those records if the transaction does
// not commit. By the time this runs, everything left is a change that
// really happened.
//
// withEvents cấp cho mỗi request một bộ gom và gửi đi những gì rơi vào đó
// sau khi handler chạy xong.
//
// Sau chứ không phải trong lúc: tầng store ghi lại cần huých ai khi còn ở
// trong transaction, và withTx vứt bỏ những bản ghi đó nếu transaction
// không commit. Tới lúc hàm này chạy thì mọi thứ còn lại đều là thay đổi đã
// thật sự xảy ra.
func (app *application) withEvents(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx, pending := store.WithPending(r.Context())
		next.ServeHTTP(w, r.WithContext(ctx))

		for _, d := range pending.Drain() {
			app.hub.Publish(d.UserID, d.Event)
		}
	})
}

// fanOutNewPost tells the people currently listening that a post has
// appeared in their feed.
//
// Unlike a notification this is not decided inside a transaction, so there
// is nothing to defer: the post has been written by the time this is
// called. It is also the one case where the recipients depend on who is
// connected, which only this layer knows.
//
// A failure here is logged and nothing more. Missing a nudge costs the
// reader a slightly stale feed until the next poll; failing the request
// would cost them the post they just wrote.
//
// fanOutNewPost báo cho những người đang lắng nghe rằng có một bài vừa xuất
// hiện trong feed của họ.
//
// Khác với thông báo, việc này không được quyết trong transaction nên không
// có gì phải hoãn: tới lúc hàm này được gọi thì bài đã ghi xong. Nó cũng là
// trường hợp duy nhất mà người nhận phụ thuộc vào ai đang kết nối, điều chỉ
// tầng này biết.
//
// Hỏng ở đây thì ghi log và dừng lại ở đó. Mất một cú huých chỉ khiến feed
// của người đọc cũ đi một chút cho tới lần hỏi kế tiếp; còn để request thất
// bại thì họ mất chính bài vừa viết.
func (app *application) fanOutNewPost(r *http.Request, post *model.Post) {
	online := app.hub.Online()
	if len(online) == 0 {
		return
	}

	ids, err := app.store.Post.FeedAudience(r.Context(), post.UserID, post.Visibility, online)
	if err != nil {
		app.logger.Errorw("could not work out the feed audience", "post_id", post.ID, "error", err)
		return
	}

	for _, id := range ids {
		// Not the author. The tab they posted from has already refetched its
		// feed, so a nudge would offer them "a new post" that is the one
		// already sitting at the top of their list.
		//
		// Trừ tác giả. Tab họ vừa đăng đã tự tải lại feed, nên một cú huých
		// sẽ mời họ xem "bài mới" chính là bài đang nằm trên đầu danh sách.
		if id == post.UserID {
			continue
		}
		app.hub.Publish(id, realtime.Event{Kind: realtime.KindFeed})
	}
}
