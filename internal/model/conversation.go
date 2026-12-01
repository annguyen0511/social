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

	// Members still in the conversation. Always 2 for a direct chat while
	// both accounts exist.
	//
	// Số thành viên còn trong cuộc trò chuyện. Luôn là 2 với chat 1-1 chừng
	// nào cả hai tài khoản còn tồn tại.
	MemberCount int `json:"member_count"`

	// Whether the other person in a direct chat has the site open right now.
	// Filled in by the HTTP layer from the realtime hub, which is the only
	// thing that knows; always false for a group.
	//
	// Người còn lại trong chat 1-1 có đang mở trang không. Tầng HTTP điền từ
	// hub realtime, thứ duy nhất biết điều này; với nhóm thì luôn là false.
	PeerOnline bool `json:"peer_online"`

	// The reader's own role: "owner" or "member". Only a group's owner may
	// remove people from it.
	//
	// Vai trò của chính người đọc: "owner" hoặc "member". Chỉ trưởng nhóm mới
	// được xoá người khác khỏi nhóm.
	MyRole string `json:"my_role" enums:"owner,member"`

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

	// One entry per emoji used, in the order each first appeared, so the row
	// under a message does not reshuffle as people react.
	//
	// Mỗi emoji đã dùng một mục, theo thứ tự lần đầu xuất hiện, để hàng
	// reaction dưới tin nhắn không bị xáo lại mỗi khi có người bấm.
	Reactions []Reaction `json:"reactions"`

	// The message this one answers, cut short to what a quote needs. Null
	// for an ordinary message, and also when the original is gone.
	//
	// Tin mà tin này trả lời, cắt gọn vừa đủ cho một đoạn trích. Null với tin
	// thường, và cả khi tin gốc không còn.
	ReplyTo *ReplyPreview `json:"reply_to"`

	// A picture sent with the message. Null when there is none.
	// Ảnh gửi kèm tin. Null khi không có.
	Image *MessageImage `json:"image"`
} //@name MessageViewModel

type ReplyPreview struct {
	ID       int64  `json:"id"`
	Sender   *User  `json:"sender"`
	Type     string `json:"type"`
	Content  string `json:"content"`
	HasImage bool   `json:"has_image"`
} //@name ReplyPreviewViewModel

type MessageImage struct {
	// Served through the conversation, so only its members can load it.
	// Được phục vụ qua cuộc trò chuyện, nên chỉ thành viên mới tải được.
	URL    string `json:"url" example:"/v1/conversations/5/messages/42/image"`
	Width  int    `json:"width"`
	Height int    `json:"height"`

	Name string `json:"-"`
} //@name MessageImageViewModel

type Reaction struct {
	Emoji string `json:"emoji" example:"👍"`
	Count int    `json:"count" example:"2"`

	// Who reacted, oldest first. A group holds at most 20 people, so the list
	// stays short enough to send whole, and the client already has the
	// members' names to say who they were.
	//
	// Những ai đã react, người đầu tiên trước. Một nhóm tối đa 20 người nên
	// danh sách đủ ngắn để gửi nguyên, và client vốn đã có tên các thành viên
	// để nói đó là ai.
	UserIDs []int64 `json:"user_ids"`
} //@name ReactionViewModel

// Member is one person in a conversation, as its member list shows them.
// Member là một người trong cuộc trò chuyện, như danh sách thành viên hiển thị.
type Member struct {
	User
	Role     string `json:"role" enums:"owner,member"`
	JoinedAt string `json:"joined_at"`

	// How far this member has read, which is what "seen" is drawn from.
	// Thành viên này đã đọc tới đâu, thứ mà dấu "đã xem" được vẽ ra từ đó.
	LastReadMessageID int64 `json:"last_read_message_id"`

	Online bool `json:"online"`
} //@name MemberViewModel
