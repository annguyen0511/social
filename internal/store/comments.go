package store

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"strconv"
	"strings"

	"github.com/annguyen0511/social/internal/model"
	"github.com/lib/pq"
)

type CommentStore struct {
	db *sql.DB
}

// repliesShown is how many replies ride along with each top-level comment.
// Enough that a short exchange is read without a click, few enough that a
// post with a hundred-reply argument on it does not arrive in one response.
// The rest come from Replies.
//
// repliesShown là số trả lời đi kèm sẵn theo mỗi bình luận gốc. Đủ để một
// trao đổi ngắn đọc được mà không phải bấm, và ít đủ để một bài có cuộc cãi
// vã trăm câu không dồn hết vào một response. Phần còn lại lấy qua Replies.
const repliesShown = 3

// commentColumns is the select list every read here shares. The author's
// name and picture come along because a comment is never drawn without them;
// email is deliberately left out, since nothing on screen uses it and
// sending it would hand every reader the address of everyone who commented.
//
// commentColumns là danh sách cột mà mọi lệnh đọc ở đây dùng chung. Tên và
// ảnh của tác giả được lấy kèm vì một bình luận không bao giờ hiển thị mà
// thiếu chúng; email cố tình không lấy, vì không chỗ nào trên màn hình dùng
// tới mà gửi đi thì mọi người đọc đều có địa chỉ của tất cả những ai đã bình
// luận.
const commentColumns = `
	c.id, c.post_id, c.user_id, c.parent_id, c.content, c.created_at, c.updated_at,
	c.updated_at > c.created_at AS edited,
	u.id, u.username, u.first_name, u.last_name, COALESCE(u.avatar_url, '')`

// notBlockedCommenter hides comments by anyone the reader has a block with,
// in either direction.
//
// This has to live inside the query. The route-level gate only checks the
// post's author, but a post carries comments from many people, and a thread
// is exactly where someone you blocked would still be talking at you.
//
// notBlockedCommenter giấu bình luận của bất kỳ ai đang có lệnh chặn với
// người đọc, ở cả hai chiều.
//
// Mệnh đề này buộc phải nằm trong truy vấn. Cổng chặn ở tầng route chỉ kiểm
// tác giả của bài, nhưng một bài mang bình luận của nhiều người, mà một luồng
// bình luận đúng là nơi kẻ bạn đã chặn vẫn nói vào mặt bạn.
const notBlockedCommenter = `
	AND NOT EXISTS (
		SELECT 1 FROM blocks b
		WHERE (b.blocker_id = $2 AND b.blocked_id = c.user_id)
		   OR (b.blocker_id = c.user_id AND b.blocked_id = $2)
	)`

func scanComment(rows interface{ Scan(...any) error }) (model.Comment, error) {
	var c model.Comment
	err := rows.Scan(
		&c.ID, &c.PostID, &c.UserID, &c.ParentID, &c.Content, &c.CreatedAt, &c.UpdatedAt, &c.Edited,
		&c.User.ID, &c.User.UserName, &c.User.FirstName, &c.User.LastName, &c.User.AvatarURL,
	)
	return c, err
}

// Create stores a comment, or a reply when comment.ParentID is set, together
// with the people it mentions, in one transaction. A comment that exists
// without its mentions would quietly never notify anyone.
//
// Create lưu một bình luận, hoặc một trả lời khi comment.ParentID có giá trị,
// cùng với những người nó nhắc tên, trong một transaction. Một bình luận tồn
// tại mà thiếu phần nhắc tên sẽ lặng lẽ không báo cho ai cả.
func (s *CommentStore) Create(ctx context.Context, comment *model.Comment) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := s.insert(ctx, tx, comment); err != nil {
			return err
		}
		mentioned, err := s.saveMentions(ctx, tx, comment)
		if err != nil {
			return err
		}
		comment.Mentions = mentioned
		return s.notifyAbout(ctx, tx, comment)
	})
}

func (s *CommentStore) insert(ctx context.Context, tx *sql.Tx, c *model.Comment) error {
	if c.ParentID == nil {
		return tx.QueryRowContext(ctx, `
			INSERT INTO comments (post_id, user_id, content)
			VALUES ($1, $2, $3)
			RETURNING id, created_at, updated_at`,
			c.PostID, c.UserID, c.Content,
		).Scan(&c.ID, &c.CreatedAt, &c.UpdatedAt)
	}

	// One statement does three jobs that must not come apart.
	//
	// COALESCE(p.parent_id, p.id) is what keeps replies one level deep:
	// replying to a top-level comment uses it as the parent, replying to a
	// reply uses that reply's own parent, so a third level cannot be created
	// even by a client that asks for one.
	//
	// p.post_id = $1 is what stops a reply being attached to a comment on a
	// different post — a check in Go would be a second round trip and a race.
	//
	// No row back means the parent does not exist, or belongs elsewhere;
	// both are ErrNotFound, told apart by nobody.
	//
	// Một câu lệnh làm ba việc không được phép tách rời.
	//
	// COALESCE(p.parent_id, p.id) là thứ giữ cho trả lời chỉ sâu một cấp:
	// trả lời một bình luận gốc thì lấy chính nó làm parent, trả lời một trả
	// lời thì lấy parent của trả lời đó, nên không thể tạo ra cấp thứ ba kể
	// cả khi client cố tình xin.
	//
	// p.post_id = $1 là thứ chặn việc gắn một trả lời vào bình luận của bài
	// khác — kiểm ở Go sẽ thành một lượt gọi nữa và một chỗ chạy đua.
	//
	// Không có dòng nào trả về nghĩa là parent không tồn tại, hoặc thuộc về
	// nơi khác; cả hai đều là ErrNotFound, không ai phân biệt được.
	err := tx.QueryRowContext(ctx, `
		INSERT INTO comments (post_id, user_id, content, parent_id)
		SELECT $1, $2, $3, COALESCE(p.parent_id, p.id)
		FROM comments p
		WHERE p.id = $4 AND p.post_id = $1
		RETURNING id, parent_id, created_at, updated_at`,
		c.PostID, c.UserID, c.Content, *c.ParentID,
	).Scan(&c.ID, &c.ParentID, &c.CreatedAt, &c.UpdatedAt)

	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// GetByPostId returns the post's top-level comments, each with its reply
// count and the first few replies.
//
// viewerID is not decoration: comments by anyone the viewer has blocked, or
// who has blocked them, are left out of both lists.
//
// GetByPostId trả về các bình luận gốc của bài, mỗi cái kèm số trả lời và
// vài trả lời đầu tiên.
//
// viewerID không phải để trang trí: bình luận của bất kỳ ai mà người xem đã
// chặn, hoặc đã chặn người xem, đều bị loại khỏi cả hai danh sách.
func (s *CommentStore) GetByPostId(ctx context.Context, postID, viewerID int64) ([]model.Comment, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	// The reply count counts only replies the viewer may see, so it agrees
	// with the list underneath it. A count that included hidden replies
	// would offer "see all 5 replies" and then show three.
	//
	// Số trả lời chỉ đếm những trả lời mà người xem được thấy, để nó khớp với
	// danh sách ngay bên dưới. Một con số có tính cả trả lời bị giấu sẽ mời
	// "xem tất cả 5 trả lời" rồi hiện ra ba cái.
	query := `
	SELECT ` + commentColumns + `,
	       (
	         SELECT COUNT(*) FROM comments r
	         WHERE r.parent_id = c.id
	           AND NOT EXISTS (
	             SELECT 1 FROM blocks b
	             WHERE (b.blocker_id = $2 AND b.blocked_id = r.user_id)
	                OR (b.blocker_id = r.user_id AND b.blocked_id = $2)
	           )
	       ) AS reply_count
	FROM comments c
	JOIN users u ON u.id = c.user_id
	WHERE c.post_id = $1 AND c.parent_id IS NULL` + notBlockedCommenter + `
	ORDER BY c.created_at DESC, c.id DESC
	`

	rows, err := s.db.QueryContext(ctx, query, postID, viewerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	comments := []model.Comment{}
	ids := []int64{}
	for rows.Next() {
		var c model.Comment
		if err := rows.Scan(
			&c.ID, &c.PostID, &c.UserID, &c.ParentID, &c.Content, &c.CreatedAt, &c.UpdatedAt, &c.Edited,
			&c.User.ID, &c.User.UserName, &c.User.FirstName, &c.User.LastName, &c.User.AvatarURL,
			&c.ReplyCount,
		); err != nil {
			return nil, err
		}
		c.Replies = []model.Comment{}
		comments = append(comments, c)
		ids = append(ids, c.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(comments) == 0 {
		return comments, nil
	}

	replies, err := s.firstReplies(ctx, ids, viewerID)
	if err != nil {
		return nil, err
	}
	for i := range comments {
		if got, ok := replies[comments[i].ID]; ok {
			comments[i].Replies = got
		}
	}

	if err := s.attachMentions(ctx, comments); err != nil {
		return nil, err
	}
	return comments, nil
}

// firstReplies loads the opening replies for many threads in one query.
//
// ROW_NUMBER partitioned by parent is what makes that possible: a LIMIT
// applies to the whole result, not per group, so without the window this
// would be one query per comment on the page.
//
// firstReplies nạp những trả lời mở đầu của nhiều luồng bằng một truy vấn.
//
// ROW_NUMBER phân mảnh theo parent là thứ khiến việc đó khả thi: LIMIT áp cho
// cả kết quả chứ không áp theo từng nhóm, nên thiếu window function thì đây
// sẽ là một truy vấn cho mỗi bình luận trên trang.
func (s *CommentStore) firstReplies(ctx context.Context, parentIDs []int64, viewerID int64) (map[int64][]model.Comment, error) {
	// Oldest first inside a thread, the opposite of the list above. A
	// conversation is read downwards; newest-first would show the answer
	// before the question.
	//
	// Cũ nhất trước trong một luồng, ngược với danh sách phía trên. Một cuộc
	// đối thoại đọc từ trên xuống; mới nhất trước sẽ hiện câu trả lời trước
	// câu hỏi.
	query := `
	SELECT ` + commentColumns + `
	FROM (
		SELECT c.*, ROW_NUMBER() OVER (
			PARTITION BY c.parent_id ORDER BY c.created_at, c.id
		) AS rn
		FROM comments c
		WHERE c.parent_id = ANY($1)` + notBlockedCommenter + `
	) c
	JOIN users u ON u.id = c.user_id
	WHERE c.rn <= ` + strconv.Itoa(repliesShown) + `
	ORDER BY c.parent_id, c.created_at, c.id
	`

	rows, err := s.db.QueryContext(ctx, query, pq.Array(parentIDs), viewerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byParent := map[int64][]model.Comment{}
	var flat []model.Comment
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		c.Replies = []model.Comment{}
		flat = append(flat, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := s.attachMentions(ctx, flat); err != nil {
		return nil, err
	}
	for _, c := range flat {
		byParent[*c.ParentID] = append(byParent[*c.ParentID], c)
	}
	return byParent, nil
}

// GetReplies returns every reply in one thread, for the "see all N replies"
// line. commentID must be a top-level comment on postID; anything else is
// ErrNotFound, so a reply id or a comment from another post cannot be used
// to read a thread sideways.
//
// GetReplies trả về toàn bộ trả lời trong một luồng, phục vụ dòng "xem tất cả
// N trả lời". commentID phải là một bình luận gốc của postID; thứ gì khác đều
// là ErrNotFound, nên không thể dùng id của một trả lời hay một bình luận của
// bài khác để đọc vòng sang một luồng.
func (s *CommentStore) GetReplies(ctx context.Context, postID, commentID, viewerID int64) ([]model.Comment, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var exists bool
	err := s.db.QueryRowContext(ctx, `
		SELECT EXISTS (
			SELECT 1 FROM comments
			WHERE id = $1 AND post_id = $2 AND parent_id IS NULL
		)`, commentID, postID).Scan(&exists)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, ErrNotFound
	}

	query := `
	SELECT ` + commentColumns + `
	FROM comments c
	JOIN users u ON u.id = c.user_id
	WHERE c.parent_id = $1` + notBlockedCommenter + `
	ORDER BY c.created_at, c.id
	`

	rows, err := s.db.QueryContext(ctx, query, commentID, viewerID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	replies := []model.Comment{}
	for rows.Next() {
		c, err := scanComment(rows)
		if err != nil {
			return nil, err
		}
		c.Replies = []model.Comment{}
		replies = append(replies, c)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if err := s.attachMentions(ctx, replies); err != nil {
		return nil, err
	}
	return replies, nil
}

// mentionRe finds the @names in a body. The character class is
// model.UsernamePattern, not a copy of it: the set a username may use and
// the set this scans for are the same set by construction, so a name that
// can be registered can always be mentioned.
//
// (?:^|[^\w.]) keeps an address like a@b.com from reading as a mention of
// "b.com", and the trailing lookahead is replaced by trimming below, since
// Go's regexp has no lookahead.
//
// mentionRe tìm các @tên trong một đoạn nội dung. Lớp ký tự là
// model.UsernamePattern chứ không phải một bản sao của nó, nên tập ký tự mà
// username được dùng và tập mà hàm này quét tìm là cùng một tập theo cấu
// tạo: tên nào đăng ký được thì luôn nhắc được.
//
// (?:^|[^\w.]) giữ cho một địa chỉ kiểu a@b.com không bị đọc thành lần nhắc
// "b.com", còn phần nhìn-trước ở cuối được thay bằng phép cắt bên dưới, vì
// regexp của Go không có lookahead.
var mentionRe = regexp.MustCompile(`(?:^|[^\w.@])@(` + model.UsernamePattern + `)`)

// parseMentions pulls the distinct usernames out of a body, in the order
// they appear.
//
// parseMentions rút ra các username khác nhau trong một đoạn nội dung, theo
// thứ tự chúng xuất hiện.
func parseMentions(content string) []string {
	var names []string
	seen := map[string]bool{}

	for _, m := range mentionRe.FindAllStringSubmatch(content, -1) {
		// A name ending in a dot is the sentence's full stop, not part of
		// the handle — "cảm ơn @an.nguyen." mentions an.nguyen.
		//
		// Tên kết thúc bằng dấu chấm là dấu chấm câu chứ không thuộc về tên
		// — "cảm ơn @an.nguyen." là nhắc an.nguyen.
		name := strings.TrimRight(m[1], ".")
		if len(name) < 2 || seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names
}

// saveMentions resolves the @names in a comment to people its author is
// allowed to mention, and records them.
//
// Allowed means following each other. One-way is not enough: letting anyone
// pull a stranger into a thread by typing their name is how mentions become
// a harassment tool, and it is the rule this app was asked for.
//
// A name that resolves to nobody, or to somebody outside that circle, is
// silently left as plain text. Rejecting the whole comment over it would
// punish a typo with a lost comment, and telling the author "that person
// does not follow you" leaks a relationship they were not shown.
//
// saveMentions tra các @tên trong một bình luận ra những người mà tác giả
// được phép nhắc, rồi ghi lại.
//
// Được phép nghĩa là hai bên theo dõi nhau. Một chiều thì chưa đủ: cho phép
// bất kỳ ai kéo một người lạ vào luồng chỉ bằng cách gõ tên họ chính là cách
// tính năng nhắc tên biến thành công cụ quấy rối, và đây cũng là luật bạn đã
// yêu cầu.
//
// Một cái tên không tra ra ai, hoặc ra một người ngoài vòng đó, thì lặng lẽ
// để nguyên là chữ thường. Từ chối cả bình luận vì nó sẽ phạt một lỗi gõ
// nhầm bằng việc mất cả câu, mà báo cho tác giả "người này không theo dõi
// bạn" thì làm lộ một mối quan hệ họ chưa được cho xem.
func (s *CommentStore) saveMentions(ctx context.Context, tx *sql.Tx, c *model.Comment) ([]model.MentionedUser, error) {
	names := parseMentions(c.Content)
	if len(names) == 0 {
		return []model.MentionedUser{}, nil
	}

	// Mutual follow already rules out a block: Block deletes the follows in
	// both directions, and Follow refuses while a block stands. The check is
	// repeated here anyway, so this query stays correct on its own rather
	// than resting on an invariant kept in two other files.
	//
	// Việc theo dõi hai chiều vốn đã loại trừ lệnh chặn: Block xoá follow ở
	// cả hai chiều, còn Follow từ chối khi đang có lệnh chặn. Dù vậy phép
	// kiểm vẫn được lặp ở đây, để truy vấn này tự nó đúng chứ không dựa vào
	// một bất biến được giữ ở hai file khác.
	rows, err := tx.QueryContext(ctx, `
		SELECT u.id, u.username
		FROM users u
		WHERE u.username = ANY($1)
		  AND u.is_active
		  AND EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = $2 AND f.following_id = u.id)
		  AND EXISTS (SELECT 1 FROM follows f WHERE f.follower_id = u.id AND f.following_id = $2)
		  AND NOT EXISTS (
		        SELECT 1 FROM blocks b
		        WHERE (b.blocker_id = $2 AND b.blocked_id = u.id)
		           OR (b.blocker_id = u.id AND b.blocked_id = $2)
		      )`,
		pq.Array(names), c.UserID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	found := []model.MentionedUser{}
	for rows.Next() {
		var m model.MentionedUser
		if err := rows.Scan(&m.ID, &m.UserName); err != nil {
			return nil, err
		}
		found = append(found, m)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	if len(found) == 0 {
		return found, nil
	}

	ids := make([]int64, len(found))
	for i, m := range found {
		ids[i] = m.ID
	}
	_, err = tx.ExecContext(ctx, `
		INSERT INTO mentions (user_id, comment_id)
		SELECT unnest($1::bigint[]), $2`, pq.Array(ids), c.ID)
	if err != nil {
		return nil, err
	}
	return found, nil
}

// attachMentions fills Mentions on a batch of comments with one query, so a
// page of comments costs one round trip rather than one per comment.
//
// attachMentions điền Mentions cho một loạt bình luận bằng một truy vấn, để
// một trang bình luận tốn một lượt gọi chứ không phải mỗi bình luận một lượt.
func (s *CommentStore) attachMentions(ctx context.Context, comments []model.Comment) error {
	for i := range comments {
		comments[i].Mentions = []model.MentionedUser{}
	}
	if len(comments) == 0 {
		return nil
	}

	ids := make([]int64, len(comments))
	for i, c := range comments {
		ids[i] = c.ID
	}

	rows, err := s.db.QueryContext(ctx, `
		SELECT m.comment_id, u.id, u.username
		FROM mentions m
		JOIN users u ON u.id = m.user_id
		WHERE m.comment_id = ANY($1)`, pq.Array(ids))
	if err != nil {
		return err
	}
	defer rows.Close()

	byComment := map[int64][]model.MentionedUser{}
	for rows.Next() {
		var commentID int64
		var m model.MentionedUser
		if err := rows.Scan(&commentID, &m.ID, &m.UserName); err != nil {
			return err
		}
		byComment[commentID] = append(byComment[commentID], m)
	}
	if err := rows.Err(); err != nil {
		return err
	}

	for i := range comments {
		if got, ok := byComment[comments[i].ID]; ok {
			comments[i].Mentions = got
		}
	}
	return nil
}

// notifyAbout tells the people a new comment concerns.
//
// At most two kinds of person: whoever owns the thing being replied to, and
// anyone named in the text. Both are capped at one notification each by the
// unique index, so a comment that both replies to somebody and mentions them
// reaches them once — as the reply, which is the more specific of the two.
//
// notifyAbout báo cho những người mà một bình luận mới có liên quan.
//
// Nhiều nhất là hai nhóm: chủ của thứ đang được trả lời, và những ai được
// nhắc tên trong nội dung. Cả hai đều bị unique index giới hạn ở một thông
// báo mỗi người, nên một bình luận vừa trả lời vừa nhắc tên ai đó sẽ tới họ
// một lần — dưới dạng trả lời, vì đó là cái cụ thể hơn trong hai cái.
func (s *CommentStore) notifyAbout(ctx context.Context, tx *sql.Tx, c *model.Comment) error {
	// Everything here hangs off the post, so its author is needed either
	// way: for a top-level comment they are the one being told, and for a
	// reply they are the owner of the page it appears on.
	//
	// Mọi thứ ở đây đều treo vào bài viết, nên dù sao cũng cần tác giả của
	// nó: với một bình luận gốc thì họ là người được báo, còn với một trả
	// lời thì họ là chủ của trang mà nó xuất hiện trên đó.
	var postAuthor int64
	if err := tx.QueryRowContext(ctx,
		`SELECT user_id FROM posts WHERE id = $1`, c.PostID).Scan(&postAuthor); err != nil {
		return err
	}

	target := newNotification{
		UserID: postAuthor, ActorID: c.UserID, Kind: NotifyComment,
		PostID: c.PostID, CommentID: c.ID,
	}

	if c.ParentID != nil {
		// A reply goes to whoever wrote the comment being replied to, not to
		// the post's author. Telling the author about every reply in every
		// thread under their post is how a popular post becomes a reason to
		// turn notifications off.
		//
		// Một trả lời đi tới người đã viết bình luận được trả lời, không đi
		// tới tác giả bài. Báo cho tác giả về mọi trả lời trong mọi luồng
		// dưới bài của họ chính là cách một bài viết được nhiều người đọc
		// biến thành lý do để người ta tắt thông báo.
		var parentAuthor int64
		if err := tx.QueryRowContext(ctx,
			`SELECT user_id FROM comments WHERE id = $1`, *c.ParentID).Scan(&parentAuthor); err != nil {
			return err
		}
		target = newNotification{
			UserID: parentAuthor, ActorID: c.UserID, Kind: NotifyReply,
			PostID: c.PostID, CommentID: c.ID,
		}
	}

	if err := notify(ctx, tx, target); err != nil {
		return err
	}

	// The mention list is already filtered to people who follow each other
	// with the author, so there is nobody here who should not be reached.
	//
	// Danh sách nhắc tên vốn đã lọc còn những người theo dõi lẫn nhau với
	// tác giả, nên ở đây không có ai là người không nên chạm tới.
	for _, m := range c.Mentions {
		// Skip the person already told about the comment itself. Without
		// this they get the same comment twice, once as a reply and once as
		// a mention, because the two are different rows in the unique index.
		//
		// Bỏ qua người vừa được báo về chính bình luận đó. Thiếu bước này họ
		// sẽ nhận cùng một bình luận hai lần, một lần dạng trả lời và một
		// lần dạng nhắc tên, vì hai cái là hai dòng khác nhau trong unique
		// index.
		if m.ID == target.UserID {
			continue
		}
		if err := notify(ctx, tx, newNotification{
			UserID: m.ID, ActorID: c.UserID, Kind: NotifyMention,
			PostID: c.PostID, CommentID: c.ID,
		}); err != nil {
			return err
		}
	}
	return nil
}

// GetByID loads one comment, scoped to the post it is supposed to be on.
//
// Both ids, not just the comment's: without the post in the WHERE clause an
// id from another post would load fine and the handler would then let
// somebody edit it through a URL whose gating middleware checked a different
// post entirely.
//
// GetByID lấy một bình luận, giới hạn trong bài mà nó được cho là thuộc về.
//
// Cả hai id chứ không chỉ id bình luận: thiếu bài trong mệnh đề WHERE thì
// một id của bài khác vẫn nạp được, và handler sẽ cho phép sửa nó qua một
// URL mà middleware canh cổng đã kiểm một bài hoàn toàn khác.
func (s *CommentStore) GetByID(ctx context.Context, postID, commentID int64) (*model.Comment, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	query := `
	SELECT ` + commentColumns + `
	FROM comments c
	JOIN users u ON u.id = c.user_id
	WHERE c.id = $1 AND c.post_id = $2
	`

	row := s.db.QueryRowContext(ctx, query, commentID, postID)
	c, err := scanComment(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	c.Replies = []model.Comment{}
	return &c, nil
}

// Update rewrites a comment's text and re-resolves who it mentions.
//
// The mentions have to be redone, not left alone: editing "@an xem nhé" into
// "@binh xem nhé" would otherwise leave an linked and binh not, so the text
// would name one person while the links and the notifications pointed at
// another.
//
// Only people who were not already mentioned are told. Somebody named before
// the edit and still named after it has already had their notification, and
// re-sending it would push the same comment back to the top of their list
// every time the author fixed a typo.
//
// Update viết lại nội dung một bình luận và tra lại những ai được nhắc tên.
//
// Phần nhắc tên bắt buộc phải làm lại chứ không để nguyên: sửa "@an xem nhé"
// thành "@binh xem nhé" mà giữ nguyên thì an vẫn còn liên kết còn binh thì
// không, thành ra chữ gọi tên một người trong khi đường dẫn và thông báo lại
// trỏ tới người khác.
//
// Chỉ những ai chưa từng được nhắc mới được báo. Người đã có tên trước khi
// sửa và vẫn còn tên sau khi sửa thì đã nhận thông báo rồi, mà gửi lại sẽ
// đẩy cùng một bình luận lên đầu danh sách của họ mỗi lần tác giả sửa một
// lỗi gõ.
func (s *CommentStore) Update(ctx context.Context, c *model.Comment) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		// Read who was mentioned before anything changes. After the delete
		// below there is no way back to this list.
		//
		// Đọc xem trước đó ai đã được nhắc, trước khi có gì thay đổi. Sau
		// lệnh xoá bên dưới thì không còn đường nào lấy lại danh sách này.
		before := map[int64]bool{}
		rows, err := tx.QueryContext(ctx,
			`SELECT user_id FROM mentions WHERE comment_id = $1`, c.ID)
		if err != nil {
			return err
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				rows.Close()
				return err
			}
			before[id] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return err
		}

		err = tx.QueryRowContext(ctx, `
			UPDATE comments SET content = $1, updated_at = NOW()
			WHERE id = $2
			RETURNING updated_at, updated_at > created_at`,
			c.Content, c.ID).Scan(&c.UpdatedAt, &c.Edited)
		if err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		if _, err := tx.ExecContext(ctx, `DELETE FROM mentions WHERE comment_id = $1`, c.ID); err != nil {
			return err
		}

		mentioned, err := s.saveMentions(ctx, tx, c)
		if err != nil {
			return err
		}
		c.Mentions = mentioned

		for _, m := range mentioned {
			if before[m.ID] {
				continue
			}
			if err := notify(ctx, tx, newNotification{
				UserID: m.ID, ActorID: c.UserID, Kind: NotifyMention,
				PostID: c.PostID, CommentID: c.ID,
			}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Delete removes a comment.
//
// Its replies go with it, through the ON DELETE CASCADE on
// comments.parent_id, and so do its mentions and every notification that
// pointed at it. Replies by other people are included in that, which is the
// same trade already made for the block sweep: a thread of answers hanging
// under a question that is no longer there reads as a conversation with half
// of it missing.
//
// Delete xoá một bình luận.
//
// Các trả lời của nó đi theo, qua ON DELETE CASCADE trên comments.parent_id,
// và phần nhắc tên cùng mọi thông báo trỏ tới nó cũng vậy. Trả lời của người
// khác nằm trong số đó, đúng bằng sự đánh đổi đã chọn cho phần quét khi chặn:
// một chuỗi câu đáp treo dưới một câu hỏi không còn ở đó nữa thì đọc ra như
// một cuộc trò chuyện bị mất một nửa.
func (s *CommentStore) Delete(ctx context.Context, commentID int64) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	res, err := s.db.ExecContext(ctx, `DELETE FROM comments WHERE id = $1`, commentID)
	if err != nil {
		return err
	}

	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}
