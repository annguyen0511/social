package model

type Comment struct {
	ID     int64 `json:"id" db:"id"`
	PostID int64 `json:"post_id" db:"post_id"`
	UserID int64 `json:"user_id" db:"user_id"`
	// ParentID is the top-level comment this one replies to, or null when it
	// is itself top-level. Replies go exactly one level deep: a reply to a
	// reply is stored against the same parent, so this never points at
	// another reply.
	//
	// ParentID là bình luận gốc mà bình luận này trả lời, hoặc null khi
	// chính nó là bình luận gốc. Trả lời chỉ sâu đúng một cấp: trả lời cho
	// một trả lời được lưu dưới cùng một parent, nên trường này không bao
	// giờ trỏ tới một trả lời khác.
	ParentID  *int64 `json:"parent_id"`
	Content   string `json:"content" db:"content"`
	CreatedAt string `json:"created_at" db:"created_at"`
	UpdatedAt string `json:"updated_at" db:"updated_at"`

	// Edited says the text is not what was first posted.
	//
	// Computed in SQL rather than left to the client to work out by
	// comparing two timestamps: they are formatted strings here, and an
	// equality test on those is the kind of thing that silently stops
	// working when a driver or a column type changes.
	//
	// It matters because a comment can be replied to. Rewriting one after
	// somebody answered it, with nothing on screen to say so, turns their
	// reply into an answer to a question that was never asked.
	//
	// Edited cho biết nội dung không còn là thứ đã đăng lúc đầu.
	//
	// Tính bằng SQL chứ không để client tự suy ra bằng cách so hai mốc thời
	// gian: ở đây chúng là chuỗi đã định dạng, mà một phép so bằng trên đó
	// là loại thứ lặng lẽ thôi hoạt động khi đổi driver hay đổi kiểu cột.
	//
	// Nó quan trọng vì một bình luận có thể bị trả lời. Viết lại nó sau khi
	// có người đáp, mà không có gì trên màn hình nói ra, sẽ biến câu trả lời
	// của họ thành lời đáp cho một câu hỏi chưa từng được hỏi.
	Edited bool `json:"edited"`

	User User `json:"user"`

	// ReplyCount is how many replies this comment has in total, which is not
	// the same as len(Replies): a list only carries the first few, and the
	// count is what the "see all N replies" line is drawn from.
	//
	// Both fields stay zero and empty on a reply, because a reply has none.
	//
	// ReplyCount là tổng số trả lời của bình luận này, không giống
	// len(Replies): danh sách chỉ mang theo vài cái đầu, còn con số là thứ để
	// vẽ dòng "xem tất cả N trả lời".
	//
	// Cả hai trường đều để 0 và rỗng trên một trả lời, vì trả lời không có
	// trả lời nào.
	ReplyCount int       `json:"reply_count"`
	Replies    []Comment `json:"replies"`

	// Mentions are the people named in Content, resolved at write time.
	//
	// The client matches each @token in the text against this list and links
	// the ones it finds. A name typed by hand that belongs to nobody the
	// author may mention is simply left as plain text — it never becomes a
	// link, and nothing is rejected over it.
	//
	// Mentions là những người được nhắc tên trong Content, đã tra ra từ lúc
	// ghi.
	//
	// Client đối chiếu từng @token trong nội dung với danh sách này rồi tạo
	// đường dẫn cho những cái khớp. Một cái tên gõ tay không thuộc về ai mà
	// tác giả được phép nhắc thì cứ để nguyên là chữ thường — nó không thành
	// đường dẫn, và cũng không có gì bị từ chối vì nó.
	Mentions []MentionedUser `json:"mentions"`
} //@name CommentViewModel

// MentionedUser is the little a client needs to draw a mention: the name to
// match the text against, and where the link goes. Deliberately not User,
// which carries an email address.
//
// MentionedUser là phần tối thiểu mà client cần để vẽ một lần nhắc tên: cái
// tên để đối chiếu với nội dung, và chỗ mà đường dẫn trỏ tới. Cố tình không
// dùng User, vì User mang theo địa chỉ email.
type MentionedUser struct {
	ID       int64  `json:"id"`
	UserName string `json:"username"`
	// The name and picture are filled in by the typeahead, which has to draw
	// a row a person can recognise, and left empty on a stored mention,
	// where the client already has the comment author's details and only
	// needs to know which @tokens are real.
	//
	// Tên và ảnh được điền ở ô gợi ý, nơi phải vẽ ra một dòng mà người dùng
	// nhận ra được, và để rỗng ở một lần nhắc đã lưu, nơi client vốn đã có
	// thông tin người viết và chỉ cần biết @token nào là thật.
	FirstName string `json:"first_name,omitempty"`
	LastName  string `json:"last_name,omitempty"`
	AvatarURL string `json:"avatar_url,omitempty"`
} //@name MentionedUserViewModel
