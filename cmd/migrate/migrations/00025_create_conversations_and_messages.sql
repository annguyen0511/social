-- +goose Up
-- One table for every conversation, two people or twenty. A direct chat is a
-- conversation that happens to have two members: messages, membership and
-- read state work the same way for both, and splitting them would mean
-- writing each of those twice.
--
-- Một bảng cho mọi cuộc trò chuyện, hai người hay hai mươi người. Chat 1-1 chỉ
-- là một cuộc trò chuyện có đúng hai thành viên: tin nhắn, thành viên và trạng
-- thái đọc chạy giống hệt nhau cho cả hai, tách ra thì mỗi thứ phải viết hai
-- lần.
CREATE TABLE IF NOT EXISTS conversations (
    id              bigserial PRIMARY KEY,
    type            text NOT NULL CHECK (type IN ('direct', 'group')),
    name            varchar(100),

    -- 'smaller_id:larger_id' for a direct chat, NULL for a group. The UNIQUE
    -- is what stops two people pressing "Message" at each other in the same
    -- moment from ending up with two conversations — and it is also how the
    -- existing one is found again, without joining members against itself.
    --
    -- 'id_nhỏ:id_lớn' với chat 1-1, NULL với nhóm. UNIQUE là thứ ngăn hai
    -- người cùng bấm "Nhắn tin" cho nhau một lúc thành ra hai cuộc trò chuyện
    -- — và cũng là cách tìm lại cuộc đã có mà không phải tự join bảng thành
    -- viên với chính nó.
    direct_key      text UNIQUE,

    created_by      bigint REFERENCES users (id) ON DELETE SET NULL,

    -- Copied here when a message is sent, so the inbox can be sorted without
    -- looking up the newest message of every conversation on each load.
    --
    -- Chép vào đây mỗi khi có tin gửi đi, để hộp thư sắp xếp được mà không
    -- phải đi tìm tin mới nhất của từng cuộc mỗi lần tải.
    last_message_id bigint,
    last_message_at timestamp(0) with time zone,

    created_at      timestamp(0) with time zone NOT NULL DEFAULT NOW(),

    CONSTRAINT conversations_direct_key CHECK ((type = 'direct') = (direct_key IS NOT NULL))
);

CREATE TABLE IF NOT EXISTS conversation_members (
    conversation_id      bigint NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,
    user_id              bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    role                 text NOT NULL DEFAULT 'member' CHECK (role IN ('owner', 'member')),

    -- Read state lives on the membership rather than in a table of its own.
    -- The two would share the same key one to one, and a second table is a
    -- second row to remember on every join — the one that gets forgotten
    -- leaves a member with no read state at all.
    --
    -- 0 rather than NULL so "unread" is always id > last_read_message_id,
    -- with no NULL case to get wrong.
    --
    -- Trạng thái đọc nằm ngay trên dòng thành viên chứ không ở bảng riêng.
    -- Hai bảng sẽ có cùng khoá theo quan hệ 1-1, mà bảng thứ hai là thêm một
    -- dòng phải nhớ ghi mỗi lần có người vào — lần nào quên là một thành viên
    -- không có trạng thái đọc nào cả.
    --
    -- 0 chứ không phải NULL để "chưa đọc" luôn là id > last_read_message_id,
    -- không có trường hợp NULL nào để viết sai.
    last_read_message_id bigint NOT NULL DEFAULT 0,

    joined_at            timestamp(0) with time zone NOT NULL DEFAULT NOW(),

    -- Set rather than deleting the row: leaving a group loses access to its
    -- history, and a NULL check here is what every read path filters on.
    --
    -- Đặt giá trị chứ không xoá dòng: rời nhóm là mất quyền đọc lịch sử, và
    -- phép kiểm NULL ở đây là thứ mọi đường đọc đều lọc theo.
    left_at              timestamp(0) with time zone,

    PRIMARY KEY (conversation_id, user_id)
);

-- The inbox: every conversation one person is still in.
-- Hộp thư: mọi cuộc trò chuyện mà một người vẫn còn ở trong.
CREATE INDEX IF NOT EXISTS idx_conversation_members_active
    ON conversation_members (user_id, conversation_id) WHERE left_at IS NULL;

CREATE TABLE IF NOT EXISTS messages (
    id                bigserial PRIMARY KEY,
    conversation_id   bigint NOT NULL REFERENCES conversations (id) ON DELETE CASCADE,

    -- SET NULL, not CASCADE: a deleted account's messages stay where they
    -- were and are shown as coming from a deleted user. Removing them would
    -- leave the rest of a group answering lines that are no longer there.
    --
    -- SET NULL chứ không CASCADE: tin của một tài khoản đã xoá vẫn nằm
    -- nguyên chỗ cũ và hiện là của người dùng đã bị xoá. Xoá chúng đi sẽ để
    -- cả nhóm còn lại đang trả lời những câu không còn ở đó.
    sender_id         bigint REFERENCES users (id) ON DELETE SET NULL,

    -- 'system' is for lines such as "An added Binh", which the group needs
    -- somewhere to record.
    --
    -- 'system' dành cho những dòng như "An đã thêm Bình", thứ mà nhóm cần có
    -- chỗ để ghi lại.
    type              text NOT NULL DEFAULT 'text' CHECK (type IN ('text', 'system')),
    content           text NOT NULL CHECK (char_length(content) BETWEEN 1 AND 4000),

    -- Picked by the client, so a send retried over a bad connection is
    -- recognised as the same message instead of arriving twice.
    --
    -- Do client chọn, để một lần gửi bị thử lại vì mạng chập chờn được nhận
    -- ra là cùng một tin chứ không tới hai lần.
    client_message_id uuid,

    created_at        timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    edited_at         timestamp(0) with time zone,
    deleted_at        timestamp(0) with time zone
);

-- Newest messages of one conversation, and every cursor page after that.
-- Unread counts walk the same index from the last one read.
--
-- Tin mới nhất của một cuộc trò chuyện, và mọi trang con trỏ sau đó. Phép
-- đếm chưa đọc cũng đi trên chính index này, tính từ tin đọc cuối.
CREATE INDEX IF NOT EXISTS idx_messages_conversation
    ON messages (conversation_id, id DESC);

-- Scoped to the conversation, not just the sender: a client reusing an id in
-- another conversation must not be handed back a message from somewhere
-- else.
--
-- sender_id leads so the same index serves the SET NULL above. Without one
-- starting with it, deleting an account would scan the whole table.
--
-- Giới hạn trong cuộc trò chuyện chứ không chỉ theo người gửi: một client
-- dùng lại id ở cuộc khác không được nhận về một tin của nơi khác.
--
-- sender_id đứng đầu để chính index này phục vụ luôn SET NULL phía trên.
-- Thiếu một index bắt đầu bằng nó thì xoá một tài khoản sẽ quét cả bảng.
CREATE UNIQUE INDEX IF NOT EXISTS idx_messages_client_id
    ON messages (sender_id, conversation_id, client_message_id);

-- Added after messages exists, since the two tables point at each other.
-- Thêm sau khi đã có messages, vì hai bảng trỏ vào nhau.
ALTER TABLE conversations
    ADD CONSTRAINT conversations_last_message_fk
    FOREIGN KEY (last_message_id) REFERENCES messages (id) ON DELETE SET NULL;

-- +goose Down
ALTER TABLE conversations DROP CONSTRAINT IF EXISTS conversations_last_message_fk;
DROP TABLE IF EXISTS messages;
DROP TABLE IF EXISTS conversation_members;
DROP TABLE IF EXISTS conversations;
