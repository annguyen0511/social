-- +goose Up

-- A reply points at the message it answers. SET NULL rather than CASCADE: if
-- the original ever goes, the answer stays and simply loses its quote. The
-- server only ever links messages of the same conversation; that is checked
-- where the reply is written, since a foreign key cannot say it.
--
-- Một trả lời trỏ tới tin mà nó đáp lại. SET NULL chứ không CASCADE: nếu tin
-- gốc có lúc mất đi, câu trả lời vẫn ở lại và chỉ mất phần trích dẫn. Server
-- chỉ nối những tin cùng một cuộc trò chuyện; điều đó được kiểm lúc ghi câu
-- trả lời, vì khoá ngoại không diễn đạt được.
ALTER TABLE messages ADD COLUMN reply_to_id bigint REFERENCES messages (id) ON DELETE SET NULL;

-- One picture per message, stored the way post pictures are: a generated
-- file name, and the size so the bubble can reserve its space before the
-- image arrives.
--
-- Mỗi tin một ảnh, lưu như ảnh bài viết: một tên file do server sinh ra, và
-- kích thước để bong bóng chừa đúng chỗ trước khi ảnh tải xong.
ALTER TABLE messages
    ADD COLUMN image_name   text,
    ADD COLUMN image_width  integer,
    ADD COLUMN image_height integer,
    ADD CONSTRAINT messages_image_shape CHECK (
        (image_name IS NULL AND image_width IS NULL AND image_height IS NULL)
        OR (image_name IS NOT NULL AND image_width > 0 AND image_height > 0)
    );

-- Text becomes optional when there is a picture: a photo sent on its own
-- needs no caption.
--
-- Chữ trở thành không bắt buộc khi có ảnh: một tấm ảnh gửi riêng thì không
-- cần chú thích.
ALTER TABLE messages DROP CONSTRAINT messages_content_check;
ALTER TABLE messages ADD CONSTRAINT messages_content_check CHECK (
    char_length(content) <= 4000
    AND (char_length(content) >= 1 OR image_name IS NOT NULL)
);

-- Where to send a push notification for each browser someone has allowed.
-- One person can have several: a laptop, a phone. The endpoint is unique
-- because it identifies one browser install; signing in as somebody else on
-- that browser moves it to them.
--
-- Nơi gửi thông báo đẩy cho từng trình duyệt mà một người đã cho phép. Một
-- người có thể có nhiều: laptop, điện thoại. endpoint là duy nhất vì nó định
-- danh một bản cài trình duyệt; đăng nhập người khác trên trình duyệt đó thì
-- nó chuyển sang người đó.
CREATE TABLE IF NOT EXISTS push_subscriptions (
    id         bigserial PRIMARY KEY,
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    endpoint   text   NOT NULL UNIQUE,
    p256dh     text   NOT NULL,
    auth       text   NOT NULL,
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW()
);
CREATE INDEX IF NOT EXISTS idx_push_subscriptions_user ON push_subscriptions (user_id);

-- +goose Down
DROP TABLE IF EXISTS push_subscriptions;
DELETE FROM messages WHERE char_length(content) = 0;
ALTER TABLE messages DROP CONSTRAINT messages_content_check;
ALTER TABLE messages ADD CONSTRAINT messages_content_check CHECK (char_length(content) BETWEEN 1 AND 4000);
ALTER TABLE messages DROP CONSTRAINT IF EXISTS messages_image_shape;
ALTER TABLE messages DROP COLUMN IF EXISTS image_name, DROP COLUMN IF EXISTS image_width, DROP COLUMN IF EXISTS image_height;
ALTER TABLE messages DROP COLUMN IF EXISTS reply_to_id;
