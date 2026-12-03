package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/annguyen0511/social/internal/model"
	"github.com/annguyen0511/social/internal/realtime"
)

const (
	ConversationDirect = "direct"
	ConversationGroup  = "group"
)

// unreadCap is where counting stops. See model.Conversation.UnreadCount.
// unreadCap là điểm dừng đếm. Xem model.Conversation.UnreadCount.
const unreadCap = 100

type ConversationStore struct {
	db *sql.DB
}

// canMessageSQL is the rule for who may write to whom in a direct chat: the
// two follow each other, and neither has blocked the other.
//
// It is a SQL fragment rather than a Go check because three places need it —
// opening a chat, sending into one, and the can_message flag the inbox
// carries — and the flag has to be worked out per row inside a list query.
// One definition is what keeps the composer from offering a send the server
// would then refuse.
//
// canMessageSQL là luật ai được nhắn cho ai trong chat 1-1: hai người theo
// dõi nhau, và không ai chặn ai.
//
// Nó là một đoạn SQL chứ không phải phép kiểm trong Go vì ba nơi cần đến nó —
// mở chat, gửi tin vào chat, và cờ can_message mà hộp thư mang theo — mà cờ
// đó phải tính cho từng dòng bên trong một truy vấn danh sách. Một định nghĩa
// duy nhất là thứ giữ cho ô soạn tin không mời gửi một tin mà server sau đó
// sẽ từ chối.
func canMessageSQL(me, peer string) string {
	return fmt.Sprintf(`(
		EXISTS (SELECT 1 FROM follows WHERE follower_id = %[1]s AND following_id = %[2]s)
		AND EXISTS (SELECT 1 FROM follows WHERE follower_id = %[2]s AND following_id = %[1]s)
		AND NOT EXISTS (
			SELECT 1 FROM blocks
			WHERE (blocker_id = %[1]s AND blocked_id = %[2]s)
			   OR (blocker_id = %[2]s AND blocked_id = %[1]s)
		)
	)`, me, peer)
}

// conversationSelect reads conversations as the member in $1 sees them.
//
// It starts from that member's own row, not from conversations, because
// everything per-reader — the read position, the unread count, who "the other
// person" is — hangs off it, and because a conversation the reader is not in
// (or has left) must simply not be found.
//
// conversationSelect đọc các cuộc trò chuyện theo góc nhìn của thành viên $1.
//
// Nó bắt đầu từ chính dòng thành viên của người đó chứ không từ conversations,
// vì mọi thứ riêng cho từng người đọc — vị trí đã đọc, số chưa đọc, ai là
// "người còn lại" — đều treo trên dòng ấy, và vì một cuộc mà người đọc không
// ở trong (hoặc đã rời) thì đơn giản là không được tìm thấy.
var conversationSelect = `
SELECT c.id, c.type, COALESCE(c.name, ''), me.last_read_message_id, me.role,
       (SELECT COUNT(*) FROM conversation_members cm
        WHERE cm.conversation_id = c.id AND cm.left_at IS NULL),
       peer.id, peer.username, peer.first_name, peer.last_name, peer.avatar_url,
       lm.id, lm.type, lm.content, lm.client_message_id, lm.created_at,
       s.id, s.username, s.first_name, s.last_name, COALESCE(s.avatar_url, ''),
       (SELECT COUNT(*) FROM (
            SELECT 1 FROM messages x
            WHERE x.conversation_id = c.id
              AND x.id > me.last_read_message_id
              AND x.sender_id IS DISTINCT FROM me.user_id
              AND x.type = 'text'
            LIMIT ` + fmt.Sprint(unreadCap) + `
       ) unread),
       CASE WHEN c.type = 'group' THEN TRUE
            ELSE peer.id IS NOT NULL AND ` + canMessageSQL("me.user_id", "peer.id") + `
       END,
       COALESCE(c.last_message_at, c.created_at) AS activity_at,
       c.created_at
FROM conversation_members me
JOIN conversations c ON c.id = me.conversation_id
-- No row here for a group, or for a direct chat whose other member deleted
-- their account: the membership went with the account.
--
-- Không có dòng nào ở đây với nhóm, hoặc với chat 1-1 mà người còn lại đã xoá
-- tài khoản: dòng thành viên đã đi theo tài khoản.
LEFT JOIN LATERAL (
    SELECT u.id, u.username, u.first_name, u.last_name, COALESCE(u.avatar_url, '') AS avatar_url
    FROM conversation_members pm
    JOIN users u ON u.id = pm.user_id
    WHERE c.type = 'direct' AND pm.conversation_id = c.id AND pm.user_id <> me.user_id
    LIMIT 1
) peer ON TRUE
LEFT JOIN messages lm ON lm.id = c.last_message_id
LEFT JOIN users s ON s.id = lm.sender_id
WHERE me.user_id = $1 AND me.left_at IS NULL
`

// nullUser scans the columns of a user that may not be there: a LEFT JOIN
// that matched nothing, or a sender whose account is gone.
//
// nullUser quét các cột của một user có thể không tồn tại: một LEFT JOIN
// không khớp gì, hoặc một người gửi đã mất tài khoản.
type nullUser struct {
	id                                    sql.NullInt64
	username, firstName, lastName, avatar sql.NullString
}

func (n *nullUser) dest() []any {
	return []any{&n.id, &n.username, &n.firstName, &n.lastName, &n.avatar}
}

func (n *nullUser) user() *model.User {
	if !n.id.Valid {
		return nil
	}
	return &model.User{
		ID:        n.id.Int64,
		UserName:  n.username.String,
		FirstName: n.firstName.String,
		LastName:  n.lastName.String,
		AvatarURL: n.avatar.String,
	}
}

func scanConversation(row interface{ Scan(...any) error }) (model.Conversation, error) {
	var (
		c        model.Conversation
		peer     nullUser
		sender   nullUser
		lastID   sql.NullInt64
		lastType sql.NullString
		lastText sql.NullString
		lastCID  sql.NullString
		lastAt   sql.NullString
	)

	dest := []any{&c.ID, &c.Type, &c.Name, &c.LastReadMessageID, &c.MyRole, &c.MemberCount}
	dest = append(dest, peer.dest()...)
	dest = append(dest, &lastID, &lastType, &lastText, &lastCID, &lastAt)
	dest = append(dest, sender.dest()...)
	dest = append(dest, &c.UnreadCount, &c.CanMessage, &c.ActivityAt, &c.CreatedAt)

	if err := row.Scan(dest...); err != nil {
		return c, err
	}

	c.Peer = peer.user()
	if lastID.Valid {
		c.LastMessage = &model.Message{
			ID:             lastID.Int64,
			ConversationID: c.ID,
			Sender:         sender.user(),
			Type:           lastType.String,
			Content:        lastText.String,
			CreatedAt:      lastAt.String,
			Reactions:      []model.Reaction{},
		}
		if lastCID.Valid {
			c.LastMessage.ClientMessageID = &lastCID.String
		}
	}
	return c, nil
}

// messageSelect reads messages with their reactions folded in as JSON: one
// subquery per message rather than a second round trip, and a page is at most
// a hundred of them.
//
// messageSelect đọc tin nhắn kèm reaction gộp sẵn thành JSON: mỗi tin một
// truy vấn con thay vì thêm một lượt gọi nữa, và một trang tối đa chỉ một
// trăm tin.
const messageSelect = `
SELECT m.id, m.conversation_id, m.type, m.content, m.client_message_id, m.created_at,
       s.id, s.username, s.first_name, s.last_name, COALESCE(s.avatar_url, ''),
       COALESCE((
           SELECT json_agg(json_build_object('emoji', r.emoji, 'count', r.n, 'user_ids', r.ids)
                           ORDER BY r.first_at, r.emoji)
           FROM (
               SELECT emoji, COUNT(*) AS n,
                      array_agg(user_id ORDER BY created_at, user_id) AS ids,
                      MIN(created_at) AS first_at
               FROM message_reactions
               WHERE message_id = m.id
               GROUP BY emoji
           ) r
       ), '[]'),
       m.image_name, m.image_width, m.image_height,
       rm.id, rm.type, left(rm.content, 140), rm.image_name IS NOT NULL,
       rs.id, rs.username, rs.first_name, rs.last_name, COALESCE(rs.avatar_url, '')
FROM messages m
LEFT JOIN users s ON s.id = m.sender_id
LEFT JOIN messages rm ON rm.id = m.reply_to_id
LEFT JOIN users rs ON rs.id = rm.sender_id
`

func scanMessage(row interface{ Scan(...any) error }) (model.Message, error) {
	var (
		m           model.Message
		cid         sql.NullString
		sender      nullUser
		reactions   []byte
		imageName   sql.NullString
		imageWidth  sql.NullInt64
		imageHeight sql.NullInt64
		replyID     sql.NullInt64
		replyType   sql.NullString
		replyText   sql.NullString
		replyImage  sql.NullBool
		replySender nullUser
	)
	dest := []any{&m.ID, &m.ConversationID, &m.Type, &m.Content, &cid, &m.CreatedAt}
	dest = append(dest, sender.dest()...)
	dest = append(dest, &reactions, &imageName, &imageWidth, &imageHeight,
		&replyID, &replyType, &replyText, &replyImage)
	dest = append(dest, replySender.dest()...)
	if err := row.Scan(dest...); err != nil {
		return m, err
	}
	if imageName.Valid {
		m.Image = &model.MessageImage{
			Name:   imageName.String,
			URL:    fmt.Sprintf("/v1/conversations/%d/messages/%d/image", m.ConversationID, m.ID),
			Width:  int(imageWidth.Int64),
			Height: int(imageHeight.Int64),
		}
	}
	if replyID.Valid {
		m.ReplyTo = &model.ReplyPreview{
			ID:       replyID.Int64,
			Sender:   replySender.user(),
			Type:     replyType.String,
			Content:  replyText.String,
			HasImage: replyImage.Bool,
		}
	}
	if err := json.Unmarshal(reactions, &m.Reactions); err != nil {
		return m, err
	}
	m.Sender = sender.user()
	if cid.Valid {
		m.ClientMessageID = &cid.String
	}
	return m, nil
}

// Get returns one conversation as viewerID sees it, or ErrNotFound when they
// are not in it. Not being a member and the conversation not existing are
// the same answer on purpose: telling them apart would confirm to an
// outsider that a given chat is there.
//
// Get trả về một cuộc trò chuyện theo góc nhìn của viewerID, hoặc ErrNotFound
// khi họ không ở trong đó. Không phải thành viên và cuộc trò chuyện không tồn
// tại là cùng một câu trả lời, có chủ đích: phân biệt hai trường hợp sẽ xác
// nhận với người ngoài rằng cuộc chat đó có thật.
func (s *ConversationStore) Get(ctx context.Context, viewerID, conversationID int64) (*model.Conversation, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	c, err := scanConversation(s.db.QueryRowContext(ctx,
		conversationSelect+` AND c.id = $2`, viewerID, conversationID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}
	return &c, nil
}

// List is the inbox: the conversations viewerID is still in, most recently
// active first. c.id breaks ties, since two chats can share the same second.
//
// List là hộp thư: các cuộc trò chuyện mà viewerID vẫn còn ở trong, cuộc có
// hoạt động gần nhất lên trước. c.id phân định khi trùng, vì hai cuộc có thể
// cùng một giây.
func (s *ConversationStore) List(ctx context.Context, viewerID int64, page PaginationQuery) ([]model.Conversation, int64, error) {
	countQuery := `SELECT COUNT(*) FROM conversation_members WHERE user_id = $1 AND left_at IS NULL`
	pageQuery := conversationSelect + `
	ORDER BY activity_at DESC, c.id DESC
	LIMIT $2 OFFSET $3`

	return paginate(ctx, s.db, page, countQuery, pageQuery, []any{viewerID}, func(rows *sql.Rows) (model.Conversation, error) {
		return scanConversation(rows)
	})
}

// UnreadCount is how many conversations have something viewerID has not
// read — conversations rather than messages, so one busy group does not make
// the badge read 99+ on its own.
//
// UnreadCount là số cuộc trò chuyện có thứ viewerID chưa đọc — đếm theo cuộc
// chứ không theo tin, để một nhóm sôi nổi không tự mình đẩy huy hiệu lên 99+.
func (s *ConversationStore) UnreadCount(ctx context.Context, viewerID int64) (int64, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var n int64
	err := s.db.QueryRowContext(ctx, `
	SELECT COUNT(*)
	FROM conversation_members me
	WHERE me.user_id = $1 AND me.left_at IS NULL
	  AND EXISTS (
	      SELECT 1 FROM messages x
	      WHERE x.conversation_id = me.conversation_id
	        AND x.id > me.last_read_message_id
	        AND x.sender_id IS DISTINCT FROM me.user_id
	        AND x.type = 'text'
	  )`, viewerID).Scan(&n)
	return n, err
}

// OpenDirect returns the direct chat between me and other, creating it if
// there is none yet. created says which happened.
//
// An existing chat is handed back even when the two no longer follow each
// other: they can still read what was said, they just cannot add to it, and
// can_message is what tells the client so. Only starting a new one needs the
// rule to hold. A block is different — it hides the other person everywhere
// else, so it hides them here too.
//
// OpenDirect trả về chat 1-1 giữa me và other, tạo mới nếu chưa có. created
// cho biết trường hợp nào đã xảy ra.
//
// Một cuộc đã có vẫn được trả về kể cả khi hai người không còn theo dõi nhau:
// họ vẫn đọc được những gì đã nói, chỉ là không viết thêm được, và
// can_message là thứ báo điều đó cho client. Chỉ việc mở cuộc mới mới cần
// luật phải thoả. Chặn thì khác — nó giấu người kia ở mọi nơi khác, nên ở đây
// cũng giấu.
func (s *ConversationStore) OpenDirect(ctx context.Context, me, other int64) (int64, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	key := fmt.Sprintf("%d:%d", min(me, other), max(me, other))

	var (
		id      int64
		created bool
	)
	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		var exists bool
		if err := tx.QueryRowContext(ctx,
			`SELECT EXISTS (SELECT 1 FROM users WHERE id = $1 AND is_active)`, other).Scan(&exists); err != nil {
			return err
		}
		if !exists {
			return ErrNotFound
		}

		blocked, err := blockExistsTx(ctx, tx, me, other)
		if err != nil {
			return err
		}
		if blocked {
			return ErrBlocked
		}

		err = tx.QueryRowContext(ctx,
			`SELECT id FROM conversations WHERE direct_key = $1`, key).Scan(&id)
		if err == nil {
			return nil
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}

		var allowed bool
		if err := tx.QueryRowContext(ctx,
			`SELECT `+canMessageSQL("$1::bigint", "$2::bigint"), me, other).Scan(&allowed); err != nil {
			return err
		}
		if !allowed {
			return ErrCannotMessage
		}

		// Two people opening the chat at the same moment both get this far.
		// The UNIQUE on direct_key makes the second wait for the first to
		// commit, then insert nothing; it finds the winner's row below.
		//
		// Hai người mở chat cùng một lúc đều đi được tới đây. UNIQUE trên
		// direct_key bắt người thứ hai chờ người thứ nhất commit rồi không
		// chèn gì; nó tìm thấy dòng của bên thắng ở bên dưới.
		err = tx.QueryRowContext(ctx, `
			INSERT INTO conversations (type, direct_key, created_by)
			VALUES ('direct', $1, $2)
			ON CONFLICT (direct_key) DO NOTHING
			RETURNING id`, key, me).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return tx.QueryRowContext(ctx,
				`SELECT id FROM conversations WHERE direct_key = $1`, key).Scan(&id)
		}
		if err != nil {
			return err
		}

		created = true
		_, err = tx.ExecContext(ctx, `
			INSERT INTO conversation_members (conversation_id, user_id)
			VALUES ($1, $2), ($1, $3)`, id, me, other)
		return err
	})
	return id, created, err
}

// errAlreadySent rolls a send back when the same client_message_id beat it
// to the insert. Never returned to a caller.
//
// errAlreadySent rollback một lần gửi khi cùng client_message_id đã chèn
// trước nó. Không bao giờ trả ra ngoài.
var errAlreadySent = errors.New("message already sent")

// Send stores a message from senderID and tells every member of the
// conversation, the sender's own other tabs included.
//
// The statements run in an order that matters. The conversation row is
// locked first and the message inserted second, so the id is handed out
// only once the lock is held: within one conversation, ids then come out in
// the order the sends commit. Inserting first would let a later id commit
// before an earlier one, and a client asking for "everything after the last
// id I saw" would step over the earlier message for good.
//
// A client_message_id seen before returns the message already stored rather
// than a second copy. That is checked first without a transaction, and again
// by the unique index for two retries racing each other.
//
// Send lưu một tin của senderID và báo cho mọi thành viên của cuộc trò
// chuyện, kể cả các tab khác của chính người gửi.
//
// Các câu lệnh chạy theo một thứ tự có ý nghĩa. Dòng conversations bị khoá
// trước, tin nhắn được chèn sau, nên id chỉ được cấp khi đã cầm khoá: trong
// một cuộc trò chuyện, id khi đó ra theo đúng thứ tự các lần gửi commit.
// Chèn trước thì một id sau có thể commit trước một id trước, và một client
// hỏi "mọi thứ sau id cuối tôi đã thấy" sẽ bước qua tin trước đó vĩnh viễn.
//
// Một client_message_id đã gặp sẽ trả về tin đã lưu chứ không tạo bản thứ
// hai. Điều đó được kiểm trước tiên mà không cần transaction, và kiểm lại
// bằng unique index cho trường hợp hai lần thử lại chạy đua nhau.
func (s *ConversationStore) Send(ctx context.Context, senderID int64, m *model.Message) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	cid := ""
	if m.ClientMessageID != nil {
		cid = *m.ClientMessageID
	}

	findSent := func() (bool, error) {
		if cid == "" {
			return false, nil
		}
		got, err := scanMessage(s.db.QueryRowContext(ctx, messageSelect+`
			WHERE m.sender_id = $1 AND m.conversation_id = $2 AND m.client_message_id = $3`,
			senderID, m.ConversationID, cid))
		if errors.Is(err, sql.ErrNoRows) {
			return false, nil
		}
		if err != nil {
			return false, err
		}
		*m = got
		return true, nil
	}

	if found, err := findSent(); err != nil || found {
		return err
	}

	err := withTx(ctx, s.db, func(tx *sql.Tx) error {
		var kind string
		err := tx.QueryRowContext(ctx, `
			UPDATE conversations c SET last_message_at = NOW()
			WHERE c.id = $1 AND EXISTS (
				SELECT 1 FROM conversation_members cm
				WHERE cm.conversation_id = c.id AND cm.user_id = $2 AND cm.left_at IS NULL
			)
			RETURNING c.type`, m.ConversationID, senderID).Scan(&kind)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}

		if kind == ConversationDirect {
			// COALESCE to FALSE for a chat whose other member is gone: no
			// row means nobody left to write to.
			//
			// COALESCE về FALSE cho chat mà người còn lại đã không còn: không
			// có dòng nào nghĩa là không còn ai để viết cho.
			var allowed bool
			if err := tx.QueryRowContext(ctx, `
				SELECT COALESCE((
					SELECT `+canMessageSQL("$2::bigint", "pm.user_id")+`
					FROM conversation_members pm
					WHERE pm.conversation_id = $1 AND pm.user_id <> $2
					LIMIT 1
				), FALSE)`, m.ConversationID, senderID).Scan(&allowed); err != nil {
				return err
			}
			if !allowed {
				return ErrCannotMessage
			}
		}

		// A reply may only point inside the same conversation. Without this
		// check a member could quote, and so read, a message from a chat they
		// were never in.
		//
		// Một trả lời chỉ được trỏ tới tin trong cùng cuộc trò chuyện. Thiếu
		// phép kiểm này, một thành viên có thể trích dẫn — tức là đọc được —
		// một tin của cuộc chat mà họ chưa từng ở trong.
		var replyTo sql.NullInt64
		if m.ReplyTo != nil {
			var ok bool
			if err := tx.QueryRowContext(ctx, `
				SELECT EXISTS (SELECT 1 FROM messages WHERE id = $1 AND conversation_id = $2)`,
				m.ReplyTo.ID, m.ConversationID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return ErrReplyNotFound
			}
			replyTo = sql.NullInt64{Int64: m.ReplyTo.ID, Valid: true}
		}

		var imageName sql.NullString
		var imageWidth, imageHeight sql.NullInt64
		if m.Image != nil {
			imageName = sql.NullString{String: m.Image.Name, Valid: true}
			imageWidth = sql.NullInt64{Int64: int64(m.Image.Width), Valid: true}
			imageHeight = sql.NullInt64{Int64: int64(m.Image.Height), Valid: true}
		}

		var id int64
		err = tx.QueryRowContext(ctx, `
			INSERT INTO messages (conversation_id, sender_id, content, client_message_id,
			                      reply_to_id, image_name, image_width, image_height)
			VALUES ($1, $2, $3, NULLIF($4, '')::uuid, $5, $6, $7, $8)
			ON CONFLICT (sender_id, conversation_id, client_message_id) DO NOTHING
			RETURNING id`, m.ConversationID, senderID, m.Content, cid,
			replyTo, imageName, imageWidth, imageHeight).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return errAlreadySent
		}
		if err != nil {
			return err
		}

		if _, err := tx.ExecContext(ctx,
			`UPDATE conversations SET last_message_id = $2 WHERE id = $1`, m.ConversationID, id); err != nil {
			return err
		}

		// Your own message is not something you have yet to read.
		// Tin của chính mình không phải thứ mình còn chưa đọc.
		if _, err := tx.ExecContext(ctx, `
			UPDATE conversation_members SET last_read_message_id = $3
			WHERE conversation_id = $1 AND user_id = $2 AND last_read_message_id < $3`,
			m.ConversationID, senderID, id); err != nil {
			return err
		}

		got, err := scanMessage(tx.QueryRowContext(ctx, messageSelect+` WHERE m.id = $1`, id))
		if err != nil {
			return err
		}
		*m = got

		// Người gửi và id tin đi kèm, để client biết tin của người khác thì
		// mới kêu "ting", và nhiều tab chỉ kêu một lần cho mỗi tin.
		//
		// The sender and the message id go along, so a client only chimes for
		// someone else's message, and several tabs chime once per message.
		return s.collectForMembers(ctx, tx, m.ConversationID, realtime.Event{
			Kind: realtime.KindMessage, ConversationID: m.ConversationID, MessageID: id, UserID: senderID,
		})
	})

	if errors.Is(err, errAlreadySent) {
		found, ferr := findSent()
		if ferr != nil {
			return ferr
		}
		if !found {
			return ErrNotFound
		}
		return nil
	}
	return err
}

// collectForMembers nudges everyone still in the conversation, the actor's
// own other tabs included. Without an explicit event it says "a message",
// which is what nearly every caller means.
//
// collectForMembers huých mọi người còn trong cuộc trò chuyện, kể cả các tab
// khác của chính người làm. Không truyền sự kiện thì nó báo "có tin nhắn",
// đúng ý gần như mọi nơi gọi.
func (s *ConversationStore) collectForMembers(ctx context.Context, tx *sql.Tx, conversationID int64, event ...realtime.Event) error {
	e := realtime.Event{Kind: realtime.KindMessage, ConversationID: conversationID}
	if len(event) > 0 {
		e = event[0]
	}

	rows, err := tx.QueryContext(ctx, `
		SELECT user_id FROM conversation_members
		WHERE conversation_id = $1 AND left_at IS NULL`, conversationID)
	if err != nil {
		return err
	}
	defer rows.Close()

	for rows.Next() {
		var userID int64
		if err := rows.Scan(&userID); err != nil {
			return err
		}
		collect(ctx, userID, e)
	}
	return rows.Err()
}

// Messages returns up to limit messages, oldest first within the page.
//
// before pages back through history: the newest messages older than that id,
// or the newest of all when before is 0. after catches up: the oldest
// messages newer than that id, which is what a client asks for when nudged.
// The two are not combined.
//
// more says whether another page lies in the same direction. One row beyond
// limit is read to find out, rather than counting the whole conversation.
//
// Messages trả về tối đa limit tin, trong một trang thì cũ trước mới sau.
//
// before lùi về lịch sử: những tin mới nhất cũ hơn id đó, hoặc mới nhất trong
// tất cả khi before bằng 0. after là để bắt kịp: những tin cũ nhất mới hơn id
// đó, đúng thứ client hỏi khi được huých. Hai cái không dùng chung.
//
// more cho biết còn trang nữa theo cùng hướng không. Đọc dư một dòng so với
// limit để biết, thay vì đếm cả cuộc trò chuyện.
func (s *ConversationStore) Messages(ctx context.Context, conversationID, before, after int64, limit int) ([]model.Message, bool, error) {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	var (
		query string
		args  []any
	)
	switch {
	case after > 0:
		query = messageSelect + `WHERE m.conversation_id = $1 AND m.id > $2 ORDER BY m.id ASC LIMIT $3`
		args = []any{conversationID, after, limit + 1}
	case before > 0:
		query = messageSelect + `WHERE m.conversation_id = $1 AND m.id < $2 ORDER BY m.id DESC LIMIT $3`
		args = []any{conversationID, before, limit + 1}
	default:
		query = messageSelect + `WHERE m.conversation_id = $1 ORDER BY m.id DESC LIMIT $2`
		args = []any{conversationID, limit + 1}
	}

	rows, err := s.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, false, err
	}
	defer rows.Close()

	items := []model.Message{}
	for rows.Next() {
		m, err := scanMessage(rows)
		if err != nil {
			return nil, false, err
		}
		items = append(items, m)
	}
	if err := rows.Err(); err != nil {
		return nil, false, err
	}

	more := len(items) > limit
	if more {
		items = items[:limit]
	}

	// Read newest-first to land on the right end of the range; handed back
	// oldest-first, the order a chat is drawn in.
	//
	// Đọc mới trước để rơi đúng đầu của khoảng cần lấy; trả về cũ trước, đúng
	// thứ tự một khung chat được vẽ.
	if after == 0 {
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}
	return items, more, nil
}

// MarkRead moves viewerID's read position up to messageID.
//
// Only ever forward. An older tab reporting "read up to 500" after a newer
// one said 900 would otherwise drag the position back, and four hundred
// messages would turn unread again. The message also has to belong to this
// conversation, or a client could mark a chat read up to a message that has
// not been sent yet.
//
// Everyone in the conversation is nudged: the reader's own other tabs so
// their badges drop, and the others so the "seen" mark under their messages
// moves.
//
// MarkRead đẩy vị trí đã đọc của viewerID lên tới messageID.
//
// Chỉ tiến chứ không lùi. Một tab cũ báo "đã đọc tới 500" sau khi tab mới đã
// báo 900 sẽ kéo vị trí lùi lại, và bốn trăm tin bỗng thành chưa đọc. Tin đó
// cũng phải thuộc cuộc trò chuyện này, nếu không client có thể đánh dấu đã
// đọc tới một tin còn chưa được gửi.
//
// Mọi người trong cuộc trò chuyện đều được huých: các tab khác của chính
// người đọc để huy hiệu giảm theo, và những người còn lại để dấu "đã xem"
// dưới tin của họ dịch chuyển.
func (s *ConversationStore) MarkRead(ctx context.Context, viewerID, conversationID, messageID int64) error {
	ctx, cancel := context.WithTimeout(ctx, QueryTimeoutDuration)
	defer cancel()

	return withTx(ctx, s.db, func(tx *sql.Tx) error {
		res, err := tx.ExecContext(ctx, `
		UPDATE conversation_members SET last_read_message_id = $3
		WHERE conversation_id = $1 AND user_id = $2 AND left_at IS NULL
		  AND last_read_message_id < $3
		  AND EXISTS (SELECT 1 FROM messages WHERE id = $3 AND conversation_id = $1)`,
			conversationID, viewerID, messageID)
		if err != nil {
			return err
		}

		n, err := res.RowsAffected()
		if err != nil || n == 0 {
			return err
		}
		return s.collectForMembers(ctx, tx, conversationID, realtime.Event{
			Kind: realtime.KindRead, ConversationID: conversationID,
		})
	})
}
