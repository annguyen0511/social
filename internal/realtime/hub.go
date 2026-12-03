// Package realtime keeps track of who is currently listening, so the server
// can tell them something changed instead of waiting to be asked.
//
// Package realtime theo dõi ai đang lắng nghe, để server báo cho họ biết có
// thứ gì đó vừa đổi thay vì chờ được hỏi.
package realtime

import "sync"

// Kinds of thing worth waking a client up for.
//
// The event carries nothing but its kind. The client refetches what it needs
// through the ordinary endpoints, which already apply that reader's own
// block rules, visibility and paging — rules a push payload would have to
// reimplement, and would get wrong the first time they changed.
//
// Các loại việc đáng đánh thức client dậy.
//
// Sự kiện không mang gì ngoài loại của nó. Client tự gọi lại các endpoint
// thường để lấy thứ nó cần, mà những endpoint đó vốn đã áp luật chặn, luật
// hiển thị và phân trang của chính người đọc — những luật mà một gói dữ liệu
// đẩy thẳng sẽ phải viết lại, và sẽ sai ngay lần đầu chúng thay đổi.
const (
	KindNotification = "notification"
	KindFeed         = "feed"
	KindMessage      = "message"

	// A reaction changed on a message that may be anywhere in the history,
	// not only at the end. KindMessage alone would not do: the client
	// catches up by asking for what came after the newest message it holds,
	// and a reaction on an older one is never in that answer.
	//
	// Một reaction vừa đổi trên một tin có thể nằm ở bất cứ đâu trong lịch
	// sử, không riêng gì cuối cùng. Chỉ KindMessage thì không đủ: client bắt
	// kịp bằng cách hỏi những gì tới sau tin mới nhất nó đang giữ, mà reaction
	// trên một tin cũ hơn không bao giờ nằm trong câu trả lời đó.
	KindReaction = "reaction"

	// Someone's read position moved, so "seen" marks need redrawing.
	// Vị trí đã đọc của ai đó vừa đổi, nên dấu "đã xem" cần vẽ lại.
	KindRead = "read"

	// Someone is typing. Never stored: it is worth something for a few
	// seconds, and a client that misses one simply sees nothing.
	//
	// Ai đó đang gõ. Không bao giờ được lưu: nó chỉ có giá trị trong vài
	// giây, và client lỡ mất một cái thì đơn giản là không thấy gì.
	KindTyping = "typing"
)

type Event struct {
	Kind string `json:"kind"`

	// Set only for KindMessage. The one exception to carrying nothing but the
	// kind: without it a client would have to refetch its whole inbox on
	// every message to learn which conversation moved. It gives nothing away
	// — the only people sent it are members of that conversation.
	//
	// Chỉ có với KindMessage. Ngoại lệ duy nhất cho quy tắc không mang gì
	// ngoài loại: thiếu nó thì mỗi tin nhắn client phải tải lại cả hộp thư
	// chỉ để biết cuộc nào vừa có tin. Nó không làm lộ gì — người nhận duy
	// nhất là thành viên của chính cuộc đó.
	ConversationID int64 `json:"conversation_id,omitempty"`

	// KindReaction: which message to fetch again. KindMessage: the new
	// message, when a person sent it rather than the system.
	//
	// KindReaction: tin nào cần tải lại. KindMessage: tin vừa tới, khi do
	// một người gửi chứ không phải hệ thống.
	MessageID int64 `json:"message_id,omitempty"`

	// KindTyping: who is typing. KindRead: who read. KindMessage: who sent it.
	// KindTyping: ai đang gõ. KindRead: ai đã đọc. KindMessage: ai đã gửi.
	UserID int64 `json:"user_id,omitempty"`
}

// buffer is how many events one connection may fall behind by.
//
// Small on purpose. These are nudges, not a log: a client that is four
// nudges behind learns nothing from a fifth, because the first one already
// told it to go and refetch.
//
// buffer là số sự kiện mà một kết nối được phép tụt lại.
//
// Cố tình để nhỏ. Đây là những cú huých chứ không phải nhật ký: một client
// đang tụt bốn cú huých thì chẳng học thêm được gì từ cú thứ năm, vì cú đầu
// tiên đã bảo nó đi lấy lại dữ liệu rồi.
const buffer = 4

// Hub maps each listening user to the connections they have open — one per
// browser tab, so a person with three tabs is three channels under one id.
//
// Hub ánh xạ mỗi người đang lắng nghe tới các kết nối họ đang mở — mỗi tab
// trình duyệt một cái, nên một người mở ba tab là ba channel dưới cùng một id.
type Hub struct {
	mu      sync.RWMutex
	clients map[int64]map[chan Event]struct{}
}

func New() *Hub {
	return &Hub{clients: make(map[int64]map[chan Event]struct{})}
}

// Subscribe registers one connection and returns the channel it should read,
// together with the function that removes it again.
//
// The caller must call that function. Without it the entry outlives the
// connection and Publish keeps writing into a channel nobody reads, which
// fills the buffer and then silently drops every later event for that user.
//
// Subscribe đăng ký một kết nối và trả về channel mà nó phải đọc, kèm hàm gỡ
// đăng ký.
//
// Nơi gọi bắt buộc phải gọi hàm đó. Thiếu nó thì bản ghi sống lâu hơn kết
// nối, và Publish cứ ghi vào một channel không ai đọc, làm đầy buffer rồi âm
// thầm bỏ mọi sự kiện sau đó của người ấy.
func (h *Hub) Subscribe(userID int64) (<-chan Event, func()) {
	ch := make(chan Event, buffer)

	h.mu.Lock()
	if h.clients[userID] == nil {
		h.clients[userID] = make(map[chan Event]struct{})
	}
	h.clients[userID][ch] = struct{}{}
	h.mu.Unlock()

	return ch, func() {
		h.mu.Lock()
		defer h.mu.Unlock()

		if set, ok := h.clients[userID]; ok {
			delete(set, ch)
			// Drop the empty set too, or Online() ends up listing people
			// whose last tab closed long ago and the map grows forever.
			//
			// Xoá luôn tập rỗng, nếu không Online() sẽ liệt kê cả những
			// người đã đóng tab cuối từ lâu, và map thì phình mãi.
			if len(set) == 0 {
				delete(h.clients, userID)
			}
		}
		close(ch)
	}
}

// Publish nudges every connection one user has open.
//
// The send is non-blocking. A client whose buffer is full is one that has
// stopped reading — a frozen tab, a dead connection not yet noticed — and
// waiting for it would hold up the request that triggered the event, for
// everybody.
//
// Publish huých mọi kết nối mà một người đang mở.
//
// Lệnh gửi không chặn. Client bị đầy buffer là client đã thôi đọc — một tab
// bị treo, một kết nối đã chết mà chưa ai nhận ra — và chờ nó sẽ giữ chân
// chính request đã sinh ra sự kiện, với tất cả mọi người.
func (h *Hub) Publish(userID int64, e Event) {
	h.mu.RLock()
	defer h.mu.RUnlock()

	for ch := range h.clients[userID] {
		select {
		case ch <- e:
		default:
		}
	}
}

// Online lists the users with at least one connection open.
//
// It exists for the feed: a new post could concern thousands of followers,
// but only the handful currently listening can be told anything. Asking the
// database which of *these* people follow the author is a small query;
// asking for every follower is not.
//
// Online liệt kê những người đang có ít nhất một kết nối mở.
//
// Nó tồn tại để phục vụ feed: một bài mới có thể liên quan tới hàng nghìn
// người theo dõi, nhưng chỉ vài người đang lắng nghe là có thể nhận được gì
// đó. Hỏi database xem trong *những người này* ai đang theo dõi tác giả là
// một truy vấn nhỏ; hỏi toàn bộ người theo dõi thì không.
func (h *Hub) Online() []int64 {
	h.mu.RLock()
	defer h.mu.RUnlock()

	ids := make([]int64, 0, len(h.clients))
	for id := range h.clients {
		ids = append(ids, id)
	}
	return ids
}

// IsOnline reports whether a user has at least one connection open — a tab
// in any browser, focused or not.
//
// IsOnline cho biết một người có đang mở ít nhất một kết nối không — một tab
// ở bất kỳ trình duyệt nào, đang xem hay không.
func (h *Hub) IsOnline(userID int64) bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return len(h.clients[userID]) > 0
}

// Delivery is an event together with who it is for. The store layer decides
// both but has no business knowing about the Hub, so it hands back a list of
// these and the HTTP layer does the sending.
//
// Delivery là một sự kiện kèm theo người nhận. Tầng store quyết định cả hai
// nhưng không việc gì phải biết tới Hub, nên nó trả về một danh sách thế này
// và tầng HTTP lo phần gửi.
type Delivery struct {
	UserID int64
	Event  Event
}
