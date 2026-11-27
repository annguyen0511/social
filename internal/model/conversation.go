package model

// Conversation is one row of the inbox, and the header of a chat once it is
// open: enough to draw both without a second request.
//
// Conversation là một dòng trong hộp thư, và cũng là phần đầu của khung chat
// khi mở ra: đủ để vẽ cả hai mà không cần request thứ hai.
type Conversation struct {
	ID   int64  `json:"id"`
	Type string `json:"type" enums:"direct,group"`
	Name string `json:"name"`

	// The other person in a direct chat. Null for a group, and null too when
	// that person's account has been deleted — the client shows "deleted
	// user" in that case rather than guessing.
	//
	// Người còn lại trong chat 1-1. Null với nhóm, và cũng null khi tài khoản
	// người đó đã bị xoá — client hiện "người dùng đã bị xoá" trong trường
	// hợp ấy chứ không đoán.
	Peer *User `json:"peer"`

	LastMessage *Message `json:"last_message"`

	LastReadMessageID int64 `json:"last_read_message_id"`

	// Capped at 100. The badge only ever says "99+" past that, and counting a
	// conversation left alone for a year would walk every message in it.
	//
	// Giới hạn ở 100. Quá mức đó huy hiệu chỉ ghi "99+", mà đếm một cuộc bị
	// bỏ quên cả năm sẽ phải đi qua mọi tin nhắn trong đó.
	UnreadCount int64 `json:"unread_count"`

	// Whether a message sent now would be accepted: in a direct chat, the two
	// must still follow each other and have no block between them. Worked
	// out by the same SQL the send path checks, so the composer is never
	// open for a message the server would refuse.
	//
	// Một tin gửi ngay lúc này có được nhận không: với chat 1-1, hai người
	// phải vẫn theo dõi nhau và không chặn nhau. Tính bằng chính câu SQL mà
	// đường gửi tin kiểm, nên ô soạn tin không bao giờ mở cho một tin mà
	// server sẽ từ chối.
	CanMessage bool `json:"can_message"`

	// The newest message's time, or when the conversation was opened if it
	// has none yet. What the inbox sorts by.
	//
	// Thời điểm tin mới nhất, hoặc lúc mở cuộc trò chuyện nếu chưa có tin
	// nào. Hộp thư sắp xếp theo trường này.
	ActivityAt string `json:"activity_at"`
	CreatedAt  string `json:"created_at"`
} //@name ConversationViewModel

type Message struct {
	ID             int64 `json:"id"`
	ConversationID int64 `json:"conversation_id"`

	// Null once the sender's account is deleted; the message itself stays.
	// Null khi tài khoản người gửi đã bị xoá; bản thân tin nhắn vẫn còn.
	Sender *User `json:"sender"`

	Type            string  `json:"type" enums:"text,system"`
	Content         string  `json:"content"`
	ClientMessageID *string `json:"client_message_id"`
	CreatedAt       string  `json:"created_at"`
} //@name MessageViewModel
