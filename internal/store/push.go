package store

import (
	"context"
	"database/sql"

	"github.com/lib/pq"
)

// PushSubscription is where a browser said push messages for it should go.
// The two keys are what the payload is encrypted with, so that only that
// browser can read it — the push service in between cannot.
//
// PushSubscription là nơi một trình duyệt báo rằng thông báo đẩy cho nó nên
// được gửi tới. Hai khoá là thứ dùng để mã hoá nội dung, để chỉ đúng trình
// duyệt đó đọc được — dịch vụ push đứng giữa thì không.
type PushSubscription struct {
	UserID   int64
	Endpoint string
	P256dh   string
	Auth     string
}

type PushStore struct {
	db *sql.DB
}

// Save stores a subscription, or moves it to userID if that browser was
// subscribed for someone else. Signing in as another person on the same
// browser must not leave the first one receiving the second one's messages.
//
// Save lưu một đăng ký, hoặc chuyển nó sang userID nếu trình duyệt đó đang
// đăng ký cho người khác. Đăng nhập người khác trên cùng trình duyệt thì
// người trước không được tiếp tục nhận tin nhắn của người sau.
func (s *PushStore) Save(ctx context.Context, sub PushSubscription) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx, `
		INSERT INTO push_subscriptions (user_id, endpoint, p256dh, auth)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (endpoint) DO UPDATE
		SET user_id = EXCLUDED.user_id, p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth`,
		sub.UserID, sub.Endpoint, sub.P256dh, sub.Auth)
	return err
}

// Delete removes one of userID's subscriptions. Scoped to the user, so an
// endpoint someone else owns cannot be switched off by guessing it.
//
// Delete gỡ một đăng ký của userID. Giới hạn theo người dùng, để không ai
// tắt được đăng ký của người khác bằng cách đoán endpoint.
func (s *PushStore) Delete(ctx context.Context, userID int64, endpoint string) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx,
		`DELETE FROM push_subscriptions WHERE user_id = $1 AND endpoint = $2`, userID, endpoint)
	return err
}

// Forget removes an endpoint the push service has said is gone for good.
// Forget gỡ một endpoint mà dịch vụ push đã báo là không còn nữa.
func (s *PushStore) Forget(ctx context.Context, endpoint string) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	_, err := s.db.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE endpoint = $1`, endpoint)
	return err
}

// ForUsers returns every subscription belonging to any of userIDs.
// ForUsers trả về mọi đăng ký thuộc về bất kỳ ai trong userIDs.
func (s *PushStore) ForUsers(ctx context.Context, userIDs []int64) ([]PushSubscription, error) {
	if len(userIDs) == 0 {
		return nil, nil
	}
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, `
		SELECT user_id, endpoint, p256dh, auth FROM push_subscriptions
		WHERE user_id = ANY($1)`, pq.Array(userIDs))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	var subs []PushSubscription
	for rows.Next() {
		var sub PushSubscription
		if err := rows.Scan(&sub.UserID, &sub.Endpoint, &sub.P256dh, &sub.Auth); err != nil {
			return nil, err
		}
		subs = append(subs, sub)
	}
	return subs, rows.Err()
}
