package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"unicode"

	"github.com/annguyen0511/social/internal/model"
	"github.com/annguyen0511/social/internal/realtime"
	"github.com/lib/pq"
	"github.com/rivo/uniseg"
)

// MaxGroupMembers counts the owner too.
// MaxGroupMembers tính cả trưởng nhóm.
const MaxGroupMembers = 20

// ValidReaction reports whether s is exactly one emoji — any emoji, the
// way a full picker offers them, but never text.
//
// "One" is counted in graphemes, what a reader sees as one character, not in
// runes: 👍🏽, 🇻🇳 and 👨‍👩‍👧 are several runes each and still one emoji.
// And at least one rune has to be a symbol (or the keycap mark that turns 1
// into 1️⃣), with no letters anywhere, so "a" or "ok" cannot be passed off
// as a reaction.
//
// ValidReaction cho biết s có đúng là một emoji hay không — emoji nào cũng
// được, như một bảng chọn đầy đủ đưa ra, nhưng không bao giờ là chữ.
//
// "Một" được đếm theo grapheme, thứ người đọc thấy là một ký tự, chứ không
// theo rune: 👍🏽, 🇻🇳 hay 👨‍👩‍👧 đều gồm nhiều rune mà vẫn là một emoji. Và
// phải có ít nhất một rune là ký hiệu (hoặc dấu keycap biến 1 thành 1️⃣),
// không được có chữ cái nào, để "a" hay "ok" không thể giả làm reaction.
func ValidReaction(s string) bool {
	if s == "" || len(s) > 64 || uniseg.GraphemeClusterCount(s) != 1 {
		return false
	}

	symbol := false
	for _, r := range s {
		switch {
		case unicode.IsLetter(r), unicode.IsSpace(r):
			return false
		case unicode.Is(unicode.So, r), unicode.Is(unicode.Me, r):
			symbol = true
		}
	}
	return symbol
}

// otherIDs drops duplicates and the actor themselves, keeping the order the
// ids were given in.
//
// otherIDs bỏ các id trùng và chính người thực hiện, giữ nguyên thứ tự đã
// truyền vào.
func otherIDs(actorID int64, ids []int64) []int64 {
	seen := map[int64]bool{actorID: true}
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if id > 0 && !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// lockGroup locks a group's row for the rest of the transaction and returns
// the actor's role in it.
//
// Every change to a group goes through here first. The lock is what keeps
// two people adding members at the same moment from each seeing 19 and
// together making 21 — and it is taken before any system message is written,
// so those still get their ids in commit order, as Send requires.
//
// lockGroup khoá dòng của một nhóm cho tới hết transaction và trả về vai trò
// của người thực hiện trong nhóm đó.
//
// Mọi thay đổi với nhóm đều đi qua đây trước. Khoá này là thứ ngăn hai người
// thêm thành viên cùng lúc, mỗi người thấy 19 rồi cộng lại thành 21 — và nó
// được lấy trước khi ghi bất kỳ tin hệ thống nào, nên các tin đó vẫn nhận id
// theo đúng thứ tự commit, như Send đòi hỏi.
func lockGroup(ctx context.Context, tx *sql.Tx, conversationID, actorID int64) (string, error) {
	var kind, role string
	err := tx.QueryRowContext(ctx, `
		SELECT c.type, m.role
		FROM conversations c
		JOIN conversation_members m
		  ON m.conversation_id = c.id AND m.user_id = $2 AND m.left_at IS NULL
		WHERE c.id = $1
		FOR UPDATE OF c`, conversationID, actorID).Scan(&kind, &role)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if kind != ConversationGroup {
		return "", ErrNotGroup
	}
	return role, nil
}

// requireMutual fails with ErrCannotMessage unless actorID and every one of
// ids follow each other, have no block between them, and are active accounts.
// The same rule as a direct chat: being in a group with someone is talking to
// them.
//
// requireMutual trả ErrCannotMessage trừ khi actorID và từng người trong ids
// theo dõi nhau, không chặn nhau, và đều là tài khoản đang hoạt động. Cùng
// luật với chat 1-1: ở chung nhóm với ai đó cũng là nói chuyện với họ.
func requireMutual(ctx context.Context, tx *sql.Tx, actorID int64, ids []int64) error {
	var allowed int
	err := tx.QueryRowContext(ctx, `
		SELECT COUNT(*)
		FROM unnest($2::bigint[]) AS t(id)
		JOIN users u ON u.id = t.id AND u.is_active
		WHERE `+canMessageSQL("$1::bigint", "t.id"), actorID, pq.Array(ids)).Scan(&allowed)
	if err != nil {
		return err
	}
	if allowed != len(ids) {
		return ErrCannotMessage
	}
	return nil
}

// displayNames returns "First Last" for each id, in the order given.
// displayNames trả về "Họ Tên" của từng id, theo đúng thứ tự truyền vào.
func displayNames(ctx context.Context, tx *sql.Tx, ids []int64) ([]string, error) {
	rows, err := tx.QueryContext(ctx, `
		SELECT id, btrim(first_name || ' ' || last_name) FROM users WHERE id = ANY($1)`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	byID := map[int64]string{}
	for rows.Next() {
		var (
			id   int64
			name string
		)
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		byID[id] = name
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	names := make([]string, 0, len(ids))
	for _, id := range ids {
		names = append(names, byID[id])
	}
	return names, nil
}

// postSystem writes a line such as "An đã thêm Bình vào nhóm" into the
// conversation, as a message from the actor.
//
// The text is written out in full here rather than stored as a code for the
// client to render. It is a record of what happened at the time, so a name
// changed later should not rewrite it — and every client then shows the same
// words without having to know every kind of event.
//
// The caller must already hold the conversation's lock (lockGroup, or a row
// it has just created), which is what keeps these ids in commit order.
//
// postSystem ghi một dòng như "An đã thêm Bình vào nhóm" vào cuộc trò chuyện,
// dưới dạng một tin của người thực hiện.
//
// Nội dung được viết đầy đủ ở đây chứ không lưu thành mã để client tự dựng
// câu. Nó là bản ghi về việc đã xảy ra vào lúc đó, nên một cái tên đổi về sau
// không được viết lại nó — và mọi client đều hiện cùng một câu mà không phải
// biết hết mọi loại sự kiện.
//
// Nơi gọi phải đang giữ khoá của cuộc trò chuyện (lockGroup, hoặc một dòng
// vừa tự tạo ra), và đó là thứ giữ cho các id này theo đúng thứ tự commit.
func postSystem(ctx context.Context, tx *sql.Tx, conversationID, actorID int64, text string) error {
	var id int64
	if err := tx.QueryRowContext(ctx, `
		INSERT INTO messages (conversation_id, sender_id, type, content)
		VALUES ($1, $2, 'system', $3)
		RETURNING id`, conversationID, actorID, text).Scan(&id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `
		UPDATE conversations SET last_message_id = $2, last_message_at = NOW()
		WHERE id = $1`, conversationID, id); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `
		UPDATE conversation_members SET last_read_message_id = $3
		WHERE conversation_id = $1 AND user_id = $2 AND last_read_message_id < $3`,
		conversationID, actorID, id)
	return err
}

// CreateGroup starts a group with creatorID as its owner.
//
// Everyone added has to follow the creator back, the same rule as a direct
// chat. memberIDs may repeat or include the creator; both are ignored.
//
// CreateGroup tạo một nhóm với creatorID làm trưởng nhóm.
//
// Mọi người được thêm vào đều phải theo dõi lại người tạo, cùng luật với chat
// 1-1. memberIDs có trùng hay có cả người tạo cũng không sao; cả hai đều được
// bỏ qua.
func (s *ConversationStore) CreateGroup(ctx context.Context, creatorID int64, name string, memberIDs []int64) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	others := otherIDs(creatorID, memberIDs)
	if len(others) == 0 {
		return 0, ErrGroupEmpty
	}
	if len(others)+1 > MaxGroupMembers {
		return 0, ErrGroupFull
	}

	var id int64
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		if err := requireMutual(ctx, tx, creatorID, others); err != nil {
			return err
		}

		if err := tx.QueryRowContext(ctx, `
			INSERT INTO conversations (type, name, created_by)
			VALUES ('group', $1, $2)
			RETURNING id`, name, creatorID).Scan(&id); err != nil {
			return err
		}

		everyone := append([]int64{creatorID}, others...)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO conversation_members (conversation_id, user_id, role)
			SELECT $1, u, CASE WHEN u = $2 THEN 'owner' ELSE 'member' END
			FROM unnest($3::bigint[]) AS u`, id, creatorID, pq.Array(everyone)); err != nil {
			return err
		}

		names, err := displayNames(ctx, tx, everyone)
		if err != nil {
			return err
		}
		text := fmt.Sprintf("%s đã tạo nhóm cùng %s", names[0], strings.Join(names[1:], ", "))
		if err := postSystem(ctx, tx, id, creatorID, text); err != nil {
			return err
		}
		return s.collectForMembers(ctx, tx, id)
	})
	return id, err
}

// Rename changes a group's name. Any member may, as in most chat apps; the
// system line it leaves says who.
//
// Rename đổi tên nhóm. Thành viên nào cũng đổi được, như phần lớn ứng dụng
// chat; dòng hệ thống nó để lại cho biết ai đã đổi.
func (s *ConversationStore) Rename(ctx context.Context, actorID, conversationID int64, name string) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := lockGroup(ctx, tx, conversationID, actorID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx,
			`UPDATE conversations SET name = $2 WHERE id = $1`, conversationID, name); err != nil {
			return err
		}
		names, err := displayNames(ctx, tx, []int64{actorID})
		if err != nil {
			return err
		}
		if err := postSystem(ctx, tx, conversationID, actorID,
			fmt.Sprintf("%s đã đổi tên nhóm thành “%s”", names[0], name)); err != nil {
			return err
		}
		return s.collectForMembers(ctx, tx, conversationID)
	})
}

// Members lists who is in a conversation now, the owner first and then in
// the order they joined.
//
// Members liệt kê những ai đang ở trong cuộc trò chuyện, trưởng nhóm trước
// rồi tới những người khác theo thứ tự vào nhóm.
func (s *ConversationStore) Members(ctx context.Context, conversationID int64) ([]model.Member, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	rows, err := s.db.QueryContext(ctx, `
		SELECT u.id, u.username, u.first_name, u.last_name, COALESCE(u.avatar_url, ''),
		       m.role, m.joined_at, m.last_read_message_id
		FROM conversation_members m
		JOIN users u ON u.id = m.user_id
		WHERE m.conversation_id = $1 AND m.left_at IS NULL
		ORDER BY m.role = 'owner' DESC, m.joined_at, u.id`, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()

	members := []model.Member{}
	for rows.Next() {
		var m model.Member
		if err := rows.Scan(&m.ID, &m.UserName, &m.FirstName, &m.LastName, &m.AvatarURL,
			&m.Role, &m.JoinedAt, &m.LastReadMessageID); err != nil {
			return nil, err
		}
		members = append(members, m)
	}
	return members, rows.Err()
}

// AddMembers brings people into a group and returns how many were new.
//
// Any member may add, but only people they themselves follow mutually — the
// rule that keeps a group from becoming a way to reach a stranger. Someone
// already in the group is skipped rather than refused, so a client that sends
// a stale list does no harm.
//
// Someone who left and is added back starts with history visible again, and
// with their read position at the newest message, so rejoining does not
// arrive as a pile of unread messages.
//
// AddMembers đưa người vào nhóm và trả về số người mới.
//
// Thành viên nào cũng thêm được, nhưng chỉ thêm những người mà chính họ theo
// dõi hai chiều — luật giữ cho nhóm không thành đường vòng để chạm tới người
// lạ. Người đã ở trong nhóm thì được bỏ qua chứ không bị từ chối, nên một
// client gửi danh sách cũ cũng không gây hại gì.
//
// Người đã rời rồi được thêm lại thì thấy lại lịch sử, và vị trí đã đọc được
// đặt ở tin mới nhất, để việc quay lại không ập tới thành một đống tin chưa
// đọc.
func (s *ConversationStore) AddMembers(ctx context.Context, actorID, conversationID int64, userIDs []int64) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	candidates := otherIDs(actorID, userIDs)
	added := 0
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		if _, err := lockGroup(ctx, tx, conversationID, actorID); err != nil {
			return err
		}

		var (
			present  []int64
			active   int
			lastRead int64
		)
		if err := tx.QueryRowContext(ctx, `
			SELECT COALESCE(array_agg(user_id) FILTER (WHERE user_id = ANY($2)), '{}'),
			       COUNT(*),
			       (SELECT COALESCE(last_message_id, 0) FROM conversations WHERE id = $1)
			FROM conversation_members
			WHERE conversation_id = $1 AND left_at IS NULL`,
			conversationID, pq.Array(candidates)).Scan(pq.Array(&present), &active, &lastRead); err != nil {
			return err
		}

		already := map[int64]bool{}
		for _, id := range present {
			already[id] = true
		}
		fresh := make([]int64, 0, len(candidates))
		for _, id := range candidates {
			if !already[id] {
				fresh = append(fresh, id)
			}
		}
		if len(fresh) == 0 {
			return nil
		}
		if active+len(fresh) > MaxGroupMembers {
			return ErrGroupFull
		}
		if err := requireMutual(ctx, tx, actorID, fresh); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
			INSERT INTO conversation_members (conversation_id, user_id, role, last_read_message_id)
			SELECT $1, u, 'member', $3 FROM unnest($2::bigint[]) AS u
			ON CONFLICT (conversation_id, user_id) DO UPDATE
			SET left_at = NULL, joined_at = NOW(), role = 'member',
			    last_read_message_id = EXCLUDED.last_read_message_id`,
			conversationID, pq.Array(fresh), lastRead); err != nil {
			return err
		}

		names, err := displayNames(ctx, tx, append([]int64{actorID}, fresh...))
		if err != nil {
			return err
		}
		text := fmt.Sprintf("%s đã thêm %s vào nhóm", names[0], strings.Join(names[1:], ", "))
		if err := postSystem(ctx, tx, conversationID, actorID, text); err != nil {
			return err
		}
		added = len(fresh)
		return s.collectForMembers(ctx, tx, conversationID)
	})
	return added, err
}

// RemoveMember takes someone out of a group. Only the owner may, and not
// themselves — leaving is Leave.
//
// The person removed is nudged too, so the group drops out of their inbox at
// once instead of failing with a 404 the next time they open it.
//
// RemoveMember đưa ai đó ra khỏi nhóm. Chỉ trưởng nhóm được làm, và không làm
// với chính mình — tự rời là việc của Leave.
//
// Người bị xoá cũng được huých, để nhóm biến khỏi hộp thư của họ ngay chứ
// không đợi tới lần mở sau rồi nhận 404.
func (s *ConversationStore) RemoveMember(ctx context.Context, actorID, conversationID, userID int64) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		role, err := lockGroup(ctx, tx, conversationID, actorID)
		if err != nil {
			return err
		}
		if role != "owner" {
			return ErrNotOwner
		}

		res, err := tx.ExecContext(ctx, `
			UPDATE conversation_members SET left_at = NOW()
			WHERE conversation_id = $1 AND user_id = $2 AND left_at IS NULL`, conversationID, userID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil {
			return err
		} else if n == 0 {
			return ErrNotFound
		}

		names, err := displayNames(ctx, tx, []int64{actorID, userID})
		if err != nil {
			return err
		}
		if err := postSystem(ctx, tx, conversationID, actorID,
			fmt.Sprintf("%s đã xoá %s khỏi nhóm", names[0], names[1])); err != nil {
			return err
		}

		collect(ctx, userID, realtime.Event{Kind: realtime.KindMessage, ConversationID: conversationID})
		return s.collectForMembers(ctx, tx, conversationID)
	})
}

// Leave takes the actor out of a group. From then on they cannot read it,
// which every read path enforces through left_at.
//
// An owner who leaves hands the group to whoever has been in it longest, so
// there is always someone able to remove people. Their own role drops back to
// member, so being added again later does not quietly make them owner twice.
//
// Leave đưa người thực hiện ra khỏi nhóm. Từ lúc đó họ không đọc được nhóm
// nữa, điều mà mọi đường đọc đều đảm bảo qua left_at.
//
// Trưởng nhóm rời đi thì giao nhóm cho người đã ở lâu nhất, để lúc nào cũng có
// người xoá được thành viên. Vai trò của chính họ trở về thành viên thường, để
// nếu sau này được thêm lại thì không âm thầm thành hai trưởng nhóm.
func (s *ConversationStore) Leave(ctx context.Context, actorID, conversationID int64) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		role, err := lockGroup(ctx, tx, conversationID, actorID)
		if err != nil {
			return err
		}

		names, err := displayNames(ctx, tx, []int64{actorID})
		if err != nil {
			return err
		}
		// Written while the actor is still a member, so the line lands
		// before they are gone.
		//
		// Ghi lúc người đó còn là thành viên, để dòng này nằm trước khi họ
		// đi.
		if err := postSystem(ctx, tx, conversationID, actorID,
			fmt.Sprintf("%s đã rời nhóm", names[0])); err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx, `
			UPDATE conversation_members SET left_at = NOW(), role = 'member'
			WHERE conversation_id = $1 AND user_id = $2`, conversationID, actorID); err != nil {
			return err
		}

		if role == "owner" {
			if _, err := tx.ExecContext(ctx, `
				UPDATE conversation_members SET role = 'owner'
				WHERE conversation_id = $1 AND user_id = (
					SELECT user_id FROM conversation_members
					WHERE conversation_id = $1 AND left_at IS NULL
					ORDER BY joined_at, user_id
					LIMIT 1
				)`, conversationID); err != nil {
				return err
			}
		}

		collect(ctx, actorID, realtime.Event{Kind: realtime.KindMessage, ConversationID: conversationID})
		return s.collectForMembers(ctx, tx, conversationID)
	})
}

// GetMessage loads one message of a conversation, for a client refreshing a
// single bubble after its reactions changed.
//
// GetMessage tải một tin của cuộc trò chuyện, cho client làm mới một bong
// bóng duy nhất sau khi reaction của nó đổi.
func (s *ConversationStore) GetMessage(ctx context.Context, conversationID, messageID int64) (*model.Message, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	m, err := scanMessage(s.db.QueryRowContext(ctx,
		messageSelect+` WHERE m.id = $1 AND m.conversation_id = $2`, messageID, conversationID))
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &m, nil
}

// React sets the actor's reaction on a message, replacing any they had.
//
// Only on ordinary messages: a reaction under "An đã rời nhóm" would be a
// reaction to the system, not to a person. The membership check sits in the
// same statement, so someone removed a moment ago cannot slip one in.
//
// React đặt reaction của người thực hiện lên một tin, thay cho reaction cũ
// nếu có.
//
// Chỉ với tin thường: một reaction dưới "An đã rời nhóm" là react với hệ
// thống chứ không phải với một con người. Phép kiểm thành viên nằm ngay trong
// cùng câu lệnh, nên người vừa bị xoá một khoảnh khắc trước không lọt vào
// được.
func (s *ConversationStore) React(ctx context.Context, actorID, conversationID, messageID int64, emoji string) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			INSERT INTO message_reactions (message_id, user_id, emoji)
			SELECT m.id, $2, $3
			FROM messages m
			WHERE m.id = $1 AND m.conversation_id = $4 AND m.type = 'text'
			  AND EXISTS (
			      SELECT 1 FROM conversation_members cm
			      WHERE cm.conversation_id = m.conversation_id AND cm.user_id = $2 AND cm.left_at IS NULL
			  )
			ON CONFLICT (message_id, user_id) DO UPDATE
			SET emoji = EXCLUDED.emoji, created_at = NOW()
			WHERE message_reactions.emoji <> EXCLUDED.emoji`,
			messageID, actorID, emoji, conversationID)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		if err != nil {
			return err
		}
		if n == 0 {
			// Either nothing changed — the same emoji again — or the message
			// is not one the actor may react to. Only the second is an error.
			//
			// Hoặc không có gì đổi — lại đúng emoji cũ — hoặc tin đó không phải
			// tin người này được react. Chỉ trường hợp sau mới là lỗi.
			var same bool
			if err := tx.QueryRowContext(ctx, `
				SELECT EXISTS (
					SELECT 1 FROM message_reactions r
					JOIN messages m ON m.id = r.message_id
					WHERE r.message_id = $1 AND r.user_id = $2 AND m.conversation_id = $3
				)`, messageID, actorID, conversationID).Scan(&same); err != nil {
				return err
			}
			if !same {
				return ErrNotFound
			}
			return nil
		}
		return s.collectForMembers(ctx, tx, conversationID, realtime.Event{
			Kind: realtime.KindReaction, ConversationID: conversationID, MessageID: messageID,
		})
	})
}

// Unreact takes the actor's reaction off a message. Having none is not an
// error: the result the caller wanted is already true.
//
// Unreact gỡ reaction của người thực hiện khỏi một tin. Không có reaction nào
// cũng không phải lỗi: kết quả nơi gọi muốn vốn đã đúng rồi.
func (s *ConversationStore) Unreact(ctx context.Context, actorID, conversationID, messageID int64) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
			DELETE FROM message_reactions r
			USING messages m
			WHERE r.message_id = $1 AND r.user_id = $2
			  AND m.id = r.message_id AND m.conversation_id = $3`,
			messageID, actorID, conversationID)
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 {
			return err
		}
		return s.collectForMembers(ctx, tx, conversationID, realtime.Event{
			Kind: realtime.KindReaction, ConversationID: conversationID, MessageID: messageID,
		})
	})
}

// MemberIDs lists who is still in a conversation, for nudges that are never
// stored — typing — and for working out who a push notification is for.
//
// MemberIDs liệt kê những ai còn trong cuộc trò chuyện, cho những cú huých
// không bao giờ được lưu — đang gõ — và để tính xem thông báo đẩy gửi cho ai.
func (s *ConversationStore) MemberIDs(ctx context.Context, conversationID int64) ([]int64, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var ids []int64
	err := s.db.QueryRowContext(ctx, `
		SELECT COALESCE(array_agg(user_id), '{}') FROM conversation_members
		WHERE conversation_id = $1 AND left_at IS NULL`, conversationID).Scan(pq.Array(&ids))
	return ids, err
}
