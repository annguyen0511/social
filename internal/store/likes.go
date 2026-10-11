package store

import (
	"context"
	"database/sql"
	"errors"
)

type LikeStore struct {
	db *sql.DB
}

// Like records that userID likes postID. The primary key is (post_id,
// user_id), so ON CONFLICT DO NOTHING makes a second press a no-op rather
// than an error: pressing twice should leave the same state as pressing once.
//
// Like ghi nhận userID thích postID. Khoá chính là (post_id, user_id), nên ON
// CONFLICT DO NOTHING khiến lần bấm thứ hai không làm gì thay vì báo lỗi: bấm
// hai lần phải cho ra đúng trạng thái như bấm một lần.
// Like records a like and tells the post's author about it.
//
// Both in one transaction: a like whose notification failed separately would
// be a message that silently never arrived, and nothing would ever surface
// the gap.
//
// Like ghi một lượt thích và báo cho tác giả bài viết biết.
//
// Cả hai trong một transaction: một lượt thích mà phần thông báo hỏng riêng
// sẽ là một tin nhắn lặng lẽ không bao giờ tới nơi, mà cũng không có gì làm
// lộ ra lỗ hổng đó.
func (s *LikeStore) Like(ctx context.Context, postID, userID int64) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		// RETURNING is what tells a new like from a repeat. ON CONFLICT DO
		// NOTHING swallows that difference, and without knowing it, every
		// double press would push the author back to the top of somebody
		// else's notification list.
		//
		// RETURNING là thứ phân biệt một lượt thích mới với một lần bấm
		// lại. ON CONFLICT DO NOTHING nuốt mất khác biệt đó, mà không biết
		// được thì mỗi lần bấm hai lần sẽ lại đẩy tác giả lên đầu danh sách
		// thông báo của người khác.
		var liked int
		err := tx.QueryRowContext(ctx, `
			INSERT INTO likes (post_id, user_id)
			VALUES ($1, $2)
			ON CONFLICT DO NOTHING
			RETURNING 1`, postID, userID).Scan(&liked)

		if errors.Is(err, sql.ErrNoRows) {
			// Already liked. Nothing changed, so there is nothing to say.
			// Vốn đã thích rồi. Không có gì thay đổi nên không có gì để báo.
			return nil
		}
		if err != nil {
			return err
		}

		var authorID int64
		if err := tx.QueryRowContext(ctx, `SELECT user_id FROM posts WHERE id = $1`, postID).Scan(&authorID); err != nil {
			if errors.Is(err, sql.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		return notify(ctx, tx, newNotification{
			UserID: authorID, ActorID: userID, Kind: NotifyLike, PostID: postID,
		})
	})
}

// Unlike removes the like, and removing one that is not there is not an error.
// Unlike gỡ lượt thích, và gỡ một lượt vốn không tồn tại thì không phải lỗi.
func (s *LikeStore) Unlike(ctx context.Context, postID, userID int64) error {
	query := `DELETE FROM likes WHERE post_id = $1 AND user_id = $2`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx, query, postID, userID)
	return err
}

// Stats returns how many people liked the post and whether viewerID is one of
// them, in one round trip. Two queries would be two chances for the numbers to
// disagree with each other.
//
// Stats trả về số người đã thích bài và việc viewerID có nằm trong số đó hay
// không, trong một lượt gọi. Hai truy vấn riêng là hai cơ hội để hai con số
// mâu thuẫn với nhau.
func (s *LikeStore) Stats(ctx context.Context, postID, viewerID int64) (int64, bool, error) {
	query := `
	SELECT
		COUNT(*),
		COUNT(*) FILTER (WHERE user_id = $2) > 0
	FROM likes
	WHERE post_id = $1
	`

	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var count int64
	var liked bool
	err := s.db.QueryRowContext(ctx, query, postID, viewerID).Scan(&count, &liked)
	return count, liked, err
}
