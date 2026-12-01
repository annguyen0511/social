-- +goose Up
-- A group always has a name, a direct chat never does: it is called after the
-- other person. Checked here so a nameless group cannot reach an inbox that
-- would then have nothing to show for it.
--
-- Nhóm luôn có tên, chat 1-1 thì không bao giờ: nó mang tên người còn lại.
-- Kiểm ở đây để một nhóm không tên không thể lọt vào hộp thư, nơi khi đó
-- chẳng có gì để hiện.
ALTER TABLE conversations ADD CONSTRAINT conversations_group_name CHECK (
    (type = 'direct' AND name IS NULL)
    OR (type = 'group' AND name IS NOT NULL AND char_length(btrim(name)) BETWEEN 1 AND 100)
);

-- One reaction per person per message. Picking another emoji replaces the
-- first rather than adding a second, the way most chat apps behave, and the
-- primary key is what holds that rule.
--
-- The set of emoji is closed. An open text column would let a client store
-- anything at all under a message, and every reader would then draw it.
--
-- Mỗi người một reaction trên mỗi tin. Chọn emoji khác thì thay cái cũ chứ
-- không thêm cái thứ hai, giống phần lớn ứng dụng chat, và khoá chính là thứ
-- giữ luật đó.
--
-- Tập emoji là đóng. Một cột text mở sẽ cho phép client lưu bất cứ thứ gì dưới
-- một tin nhắn, rồi mọi người đọc đều phải vẽ nó ra.
CREATE TABLE IF NOT EXISTS message_reactions (
    message_id bigint NOT NULL REFERENCES messages (id) ON DELETE CASCADE,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    emoji      text   NOT NULL CHECK (emoji IN ('👍', '❤️', '😂', '😮', '😢', '😡')),
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),
    PRIMARY KEY (message_id, user_id)
);

-- For the cascade when an account is deleted; the primary key leads with the
-- message and cannot serve it.
--
-- Cho phép cascade khi xoá tài khoản; khoá chính bắt đầu bằng message nên
-- không phục vụ được việc này.
CREATE INDEX IF NOT EXISTS idx_message_reactions_user ON message_reactions (user_id);

-- +goose Down
DROP TABLE IF EXISTS message_reactions;
ALTER TABLE conversations DROP CONSTRAINT IF EXISTS conversations_group_name;
