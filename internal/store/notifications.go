package store

import (
	"context"
	"database/sql"

	"github.com/annguyen0511/social/internal/model"
)

// The kinds a notification can be. Strings rather than an enum type: they go
// into a text column, and the CHECK constraint in migration 00023 is the
// thing that keeps the set closed.
//
// Các loại thông báo. Dùng chuỗi chứ không dùng kiểu enum: chúng đi vào một
// cột text, và ràng buộc CHECK trong migration 00023 mới là thứ giữ cho tập
// giá trị này đóng.
const (
	NotifyFollow  = "follow"
	NotifyLike    = "like"
	NotifyComment = "comment"
	NotifyReply   = "reply"
	NotifyMention = "mention"
	NotifyRepost  = "repost"
)

type NotificationStore struct {
	db *sql.DB
}

// newNotification is what a caller fills in. PostID and CommentID are plain
// int64 with zero meaning absent, because every call site already has the
// ids as values and threading pointers through six of them buys nothing.
//
// newNotification là thứ mà nơi gọi điền vào. PostID và CommentID là int64
// thường với giá trị 0 nghĩa là không có, vì mọi nơi gọi vốn đã cầm sẵn id
// dưới dạng giá trị, mà luồn con trỏ qua cả sáu chỗ thì chẳng được gì.
type newNotification struct {
	UserID    int64
	ActorID   int64
	Kind      string
	PostID    int64
	CommentID int64
}

// notify records one notification inside an existing transaction.
//
// It takes a *sql.Tx on purpose. A notification written after its event
// commits can fail on its own, leaving a like that nobody was ever told
// about — and that kind of gap never announces itself, it is just a message
// that silently did not arrive. Sharing the transaction makes the event and
// the news of it one thing.
//
// The two reasons not to send live here rather than at the call sites: a
// person does not need telling about their own actions, and a block means
// the two of them have stopped reaching each other, notifications included.
// Six callers would be six chances to forget one.
//
// notify ghi một thông báo bên trong một transaction đang mở.
//
// Nó nhận *sql.Tx là có chủ đích. Một thông báo ghi sau khi sự kiện đã commit
// có thể tự nó hỏng, để lại một lượt thích mà không ai được báo — mà loại lỗ
// hổng đó không bao giờ tự lộ ra, nó chỉ là một tin nhắn lặng lẽ không tới
// nơi. Dùng chung transaction khiến sự kiện và tin về nó thành một.
//
// Hai lý do không gửi được đặt ở đây chứ không phải ở các nơi gọi: người ta
// không cần được báo về việc của chính mình, và một lệnh chặn nghĩa là hai
// người đã thôi chạm tới nhau, thông báo cũng nằm trong đó. Sáu nơi gọi là
// sáu cơ hội để quên mất một.
func notify(ctx context.Context, tx *sql.Tx, n newNotification) error {
	if n.UserID == n.ActorID {
		return nil
	}

	blocked, err := blockExistsTx(ctx, tx, n.UserID, n.ActorID)
	if err != nil {
		return err
	}
	if blocked {
		return nil
	}

	// ON CONFLICT is what keeps like, unlike, like again from arriving three
	// times. The repeat bumps the row to the top of the list and marks it
	// unread again, rather than piling up beside the first one.
	//
	// ON CONFLICT là thứ giữ cho thích, bỏ thích, thích lại không đến ba
	// lần. Lần lặp đẩy dòng cũ lên đầu danh sách và chuyển nó về chưa đọc,
	// thay vì chất đống bên cạnh dòng đầu tiên.
	_, err = tx.ExecContext(ctx, `
		INSERT INTO notifications (user_id, actor_id, kind, post_id, comment_id)
		VALUES ($1, $2, $3, NULLIF($4, 0), NULLIF($5, 0))
		ON CONFLICT (user_id, actor_id, kind, COALESCE(post_id, 0), COALESCE(comment_id, 0))
		DO UPDATE SET created_at = NOW(), read_at = NULL`,
		n.UserID, n.ActorID, n.Kind, n.PostID, n.CommentID)
	return err
}

// List returns a page of somebody's notifications, newest first.
//
// Ordered by id, not created_at: the column holds whole seconds, so two rows
// written in the same second would come back in a different order each time,
// and a paginated list that reorders between pages both repeats and loses
// rows.
//
// List trả về một trang thông báo của ai đó, mới nhất trước.
//
// Sắp theo id chứ không theo created_at: cột đó chỉ lưu tới giây, nên hai
// dòng ghi trong cùng một giây sẽ trở về với thứ tự khác nhau ở mỗi lần gọi,
// mà một danh sách phân trang đổi thứ tự giữa các trang thì vừa lặp dòng vừa
// mất dòng.
func (s *NotificationStore) List(ctx context.Context, userID int64, page PaginationQuery) ([]model.Notification, int64, error) {
	countQuery := `SELECT COUNT(*) FROM notifications WHERE user_id = $1`

	// One join rather than a lookup per row. A page of twenty would
	// otherwise be forty more queries, for a list people open and close
	// without reading.
	//
	// Một phép join thay vì tra từng dòng. Một trang hai mươi dòng sẽ thành
	// bốn mươi truy vấn nữa, cho một danh sách mà người ta mở ra rồi đóng
	// lại mà không đọc.
	pageQuery := `
	SELECT n.id, n.kind, n.post_id, n.comment_id, n.read_at, n.created_at,
	       a.id, a.username, a.first_name, a.last_name, COALESCE(a.avatar_url, ''),
	       COALESCE(p.title, ''), COALESCE(c.content, '')
	FROM notifications n
	JOIN users a ON a.id = n.actor_id
	LEFT JOIN posts p ON p.id = n.post_id
	LEFT JOIN comments c ON c.id = n.comment_id
	WHERE n.user_id = $1
	ORDER BY n.id DESC
	LIMIT $2 OFFSET $3
	`

	return paginate(ctx, s.db, page, countQuery, pageQuery, []any{userID}, func(rows *sql.Rows) (model.Notification, error) {
		var n model.Notification
		err := rows.Scan(
			&n.ID, &n.Kind, &n.PostID, &n.CommentID, &n.ReadAt, &n.CreatedAt,
			&n.Actor.ID, &n.Actor.UserName, &n.Actor.FirstName, &n.Actor.LastName, &n.Actor.AvatarURL,
			&n.PostTitle, &n.CommentText,
		)
		return n, err
	})
}

// UnreadCount is the number on the bell. It runs on every page load from
// every open tab, which is why idx_notifications_unread is partial: the
// index holds only unread rows, so this never touches the rest of the table.
//
// UnreadCount là con số trên cái chuông. Nó chạy ở mọi lần tải trang từ mọi
// tab đang mở, và đó là lý do idx_notifications_unread là partial: index chỉ
// chứa các dòng chưa đọc, nên truy vấn này không bao giờ đụng tới phần còn
// lại của bảng.
func (s *NotificationStore) UnreadCount(ctx context.Context, userID int64) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var count int64
	err := s.db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM notifications WHERE user_id = $1 AND read_at IS NULL`,
		userID).Scan(&count)
	return count, err
}

// MarkRead marks one notification read, or every one of them when id is 0.
//
// Marking an already-read row again is deliberately not an error and does
// not move its timestamp: opening the list twice should not rewrite when the
// first one was seen.
//
// MarkRead đánh dấu một thông báo là đã đọc, hoặc toàn bộ khi id bằng 0.
//
// Đánh dấu lại một dòng vốn đã đọc thì cố tình không phải lỗi và cũng không
// dời mốc thời gian của nó: mở danh sách hai lần không được phép ghi đè lên
// thời điểm nhìn thấy lần đầu.
func (s *NotificationStore) MarkRead(ctx context.Context, userID, id int64) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		query := `UPDATE notifications SET read_at = NOW() WHERE user_id = $1 AND read_at IS NULL`
		args := []any{userID}
		if id != 0 {
			query += ` AND id = $2`
			args = append(args, id)
		}
		if _, err := tx.ExecContext(ctx, query, args...); err != nil {
			return err
		}

		// Sweep this person's old rows while the transaction is open.
		// Notifications grow without bound and nothing else ever deletes
		// them; doing it here means no scheduled job, and it only runs for
		// people who are actually using the app.
		//
		// This repo already cleans up the same way — see createInvitation
		// and CreateResetToken.
		//
		// Quét luôn các dòng cũ của chính người này khi transaction đang mở.
		// Thông báo tăng mãi không dừng mà không có gì khác xoá chúng; làm ở
		// đây nghĩa là không cần job định kỳ, và nó chỉ chạy cho những người
		// đang thật sự dùng ứng dụng.
		//
		// Dự án này vốn đã dọn dẹp theo cùng cách — xem createInvitation và
		// CreateResetToken.
		_, err := tx.ExecContext(ctx, `
			DELETE FROM notifications
			WHERE user_id = $1 AND created_at < NOW() - interval '90 days'`, userID)
		return err
	})
}
