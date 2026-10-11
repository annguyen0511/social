package model

// Notification is something somebody else did that concerns you.
//
// Actor, and the thing it happened to, travel resolved: a list of twenty
// notifications is read in one query, and looking each one up separately
// would be twenty more.
//
// Notification là việc người khác làm mà có liên quan tới bạn.
//
// Người gây ra, và thứ mà việc đó xảy ra lên, đều được tra sẵn: một danh
// sách hai mươi thông báo được đọc bằng một truy vấn, mà tra lại từng dòng
// sẽ thành hai mươi truy vấn nữa.
type Notification struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind" enums:"follow,like,comment,reply,mention,repost"`
	Actor User   `json:"actor"`

	// PostID is where the notification leads. null only for a follow, which
	// leads to the actor's profile instead.
	//
	// PostID là nơi thông báo dẫn tới. Chỉ null với một lượt follow, vì cái
	// đó dẫn tới trang cá nhân của người follow.
	PostID *int64 `json:"post_id"`

	// PostTitle and CommentText are what the row says, beyond the verb.
	// Without them every like reads "somebody liked a post of yours" with no
	// way to tell which.
	//
	// PostTitle và CommentText là phần nội dung của dòng thông báo, ngoài
	// động từ. Thiếu chúng thì mọi lượt thích đều đọc ra "ai đó đã thích một
	// bài của bạn" mà không biết bài nào.
	PostTitle   string `json:"post_title,omitempty"`
	CommentID   *int64 `json:"comment_id"`
	CommentText string `json:"comment_text,omitempty"`

	// ReadAt is null while the notification is still unread. A timestamp
	// rather than a boolean, because "when did they see it" is the question
	// anyone debugging this will ask, and a boolean cannot answer it.
	//
	// ReadAt là null khi thông báo còn chưa đọc. Dùng mốc thời gian chứ
	// không dùng boolean, vì "họ thấy nó lúc nào" là câu hỏi mà bất kỳ ai dò
	// lỗi cũng sẽ hỏi, mà một boolean thì không trả lời được.
	ReadAt    *string `json:"read_at"`
	CreatedAt string  `json:"created_at"`
} //@name NotificationViewModel
