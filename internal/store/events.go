package store

import (
	"context"
	"sync"

	"github.com/annguyen0511/social/internal/realtime"
)

// Pending collects the people who should be nudged, so that nothing is sent
// until the work it describes has actually committed.
//
// This exists because of an ordering problem that is easy to get wrong.
// notify() decides who to tell while it is inside a transaction, but it must
// not send anything there: the transaction can still roll back, and a client
// told to go and refetch would find nothing, or worse would be told about a
// comment that never existed.
//
// So the decision is recorded here and the sending happens afterwards, from
// the HTTP layer, once the store call has returned without an error.
//
// Pending gom lại những người cần được huých, để không gửi đi gì trước khi
// việc mà nó mô tả thật sự được commit.
//
// Nó tồn tại vì một vấn đề thứ tự rất dễ làm sai. notify() quyết định báo
// cho ai khi còn đang ở trong transaction, nhưng không được gửi ngay tại đó:
// transaction vẫn có thể rollback, và một client được bảo đi lấy lại dữ liệu
// sẽ không thấy gì, tệ hơn là được báo về một bình luận chưa từng tồn tại.
//
// Nên quyết định được ghi lại ở đây còn việc gửi diễn ra sau, từ tầng HTTP,
// khi lời gọi store đã trả về không lỗi.
type Pending struct {
	mu     sync.Mutex
	events []pendingEvent
}

type pendingEvent struct {
	userID int64
	event  realtime.Event
}

type pendingKey struct{}

// WithPending attaches a fresh collector to a request's context. One per
// request: two requests running at once must not see each other's events.
//
// WithPending gắn một bộ gom mới vào context của một request. Mỗi request
// một cái: hai request chạy cùng lúc không được thấy sự kiện của nhau.
func WithPending(ctx context.Context) (context.Context, *Pending) {
	p := &Pending{}
	return context.WithValue(ctx, pendingKey{}, p), p
}

func pendingFrom(ctx context.Context) *Pending {
	p, _ := ctx.Value(pendingKey{}).(*Pending)
	return p
}

// Drain returns everything collected and empties the collector, so a second
// call cannot send the same nudge twice.
//
// Drain trả về mọi thứ đã gom và làm rỗng bộ gom, nên lần gọi thứ hai không
// thể gửi lại cùng một cú huých.
func (p *Pending) Drain() []realtime.Delivery {
	p.mu.Lock()
	defer p.mu.Unlock()

	out := make([]realtime.Delivery, len(p.events))
	for i, e := range p.events {
		out[i] = realtime.Delivery{UserID: e.userID, Event: e.event}
	}
	p.events = nil
	return out
}

func (p *Pending) add(userID int64, e realtime.Event) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.events = append(p.events, pendingEvent{userID: userID, event: e})
}

func (p *Pending) mark() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.events)
}

// truncate throws away everything collected since mark. withTx calls it when
// a transaction does not make it, so a rolled-back change cannot leave a
// nudge about itself behind.
//
// truncate vứt bỏ mọi thứ đã gom kể từ mark. withTx gọi nó khi một
// transaction không đi tới đích, để một thay đổi đã bị rollback không để lại
// cú huých nào về chính nó.
func (p *Pending) truncate(mark int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if mark <= len(p.events) {
		p.events = p.events[:mark]
	}
}

// collectEvent records a nudge if the caller set a collector up. Without one
// it does nothing, which is what lets the seeder and the tests call straight
// into the store with a plain context.
//
// collectEvent ghi lại một cú huých nếu nơi gọi đã dựng sẵn bộ gom. Không có
// thì nó không làm gì, và đó là thứ cho phép trình seed và các bài test gọi
// thẳng vào store với một context trần.
func collectEvent(ctx context.Context, userID int64, kind string) {
	collect(ctx, userID, realtime.Event{Kind: kind})
}

// collect is collectEvent for an event that carries more than its kind.
// collect là collectEvent cho sự kiện mang nhiều hơn loại của nó.
func collect(ctx context.Context, userID int64, e realtime.Event) {
	if p := pendingFrom(ctx); p != nil {
		p.add(userID, e)
	}
}
