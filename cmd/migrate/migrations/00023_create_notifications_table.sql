-- +goose Up
-- Typed columns with real foreign keys, not a polymorphic (target_type,
-- target_id) pair.
--
-- The pair cannot carry a foreign key, so deleting a post would leave its
-- notifications behind and every one of them would send the reader to a 404.
-- With these columns ON DELETE CASCADE does that cleanup, including when a
-- block wipes comments.
--
-- Cột có kiểu rõ ràng kèm khoá ngoại thật, không dùng cặp đa hình
-- (target_type, target_id).
--
-- Cặp đó không mang được khoá ngoại, nên xoá một bài sẽ để lại thông báo của
-- nó và mỗi dòng như vậy đều đưa người đọc tới một trang 404. Với các cột
-- này thì ON DELETE CASCADE lo việc dọn, kể cả khi một lệnh chặn xoá bình
-- luận.
CREATE TABLE IF NOT EXISTS notifications (
    id         bigserial PRIMARY KEY,
    -- Người nhận, và người gây ra.
    -- Who it is for, and who caused it.
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    actor_id   bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       text   NOT NULL,
    post_id    bigint REFERENCES posts (id) ON DELETE CASCADE,
    comment_id bigint REFERENCES comments (id) ON DELETE CASCADE,
    read_at    timestamp(0) with time zone,
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),

    -- Liking your own post is ordinary; a notification about it is not.
    -- Enforced here rather than remembered at each of the six call sites.
    --
    -- Tự thích bài của mình là chuyện bình thường; một dòng thông báo về nó
    -- thì không. Ràng buộc đặt ở đây chứ không phải để nhớ ở cả sáu nơi gọi.
    CONSTRAINT notifications_not_self CHECK (user_id <> actor_id),

    -- Each kind has a shape, and the shape is checked rather than trusted.
    -- A 'like' with no post is a row nothing can render.
    --
    -- Mỗi loại có một hình dạng, và hình dạng đó được kiểm chứ không phải
    -- tin. Một dòng 'like' không có bài là một dòng không gì vẽ ra được.
    CONSTRAINT notifications_shape CHECK (
        (kind = 'follow' AND post_id IS NULL AND comment_id IS NULL)
        OR (kind IN ('like', 'repost') AND post_id IS NOT NULL AND comment_id IS NULL)
        OR (kind IN ('comment', 'reply', 'mention') AND post_id IS NOT NULL AND comment_id IS NOT NULL)
    )
);

-- The list, newest first. id rather than created_at: the column is second
-- resolution, so two rows in the same second would order differently between
-- calls, and a paginated list that reorders loses or repeats rows.
--
-- Danh sách, mới nhất trước. Dùng id chứ không dùng created_at: cột đó chỉ
-- tới giây, nên hai dòng trong cùng một giây sẽ xếp khác nhau giữa các lần
-- gọi, mà một danh sách phân trang đổi thứ tự thì sẽ mất dòng hoặc lặp dòng.
CREATE INDEX IF NOT EXISTS idx_notifications_list ON notifications (user_id, id DESC);

-- Partial, and it matters more than it looks: the badge count is asked for on
-- every page load by every open tab, so it has to be the cheapest query in
-- the system. Unread rows are a small slice of the table, and this index
-- holds only them.
--
-- Partial, và nó quan trọng hơn vẻ ngoài: con số trên chuông được hỏi ở mọi
-- lần tải trang, bởi mọi tab đang mở, nên nó phải là truy vấn rẻ nhất hệ
-- thống. Dòng chưa đọc chỉ là một phần nhỏ của bảng, và index này chỉ chứa
-- chúng.
CREATE INDEX IF NOT EXISTS idx_notifications_unread ON notifications (user_id)
    WHERE read_at IS NULL;

-- Pressing like, unlike, like again must not arrive as three notifications.
-- The insert upserts onto this key: a repeat bumps the row back to the top
-- and marks it unread instead of adding another.
--
-- COALESCE because both target columns are nullable and NULL is never equal
-- to NULL in an index — without it a follow could be recorded twice.
--
-- Bấm thích, bỏ thích, thích lại không được phép đến thành ba thông báo.
-- Lệnh chèn upsert lên khoá này: lần lặp sẽ đẩy dòng cũ lên đầu và chuyển về
-- chưa đọc thay vì thêm một dòng nữa.
--
-- Dùng COALESCE vì cả hai cột đích đều nullable mà NULL không bao giờ bằng
-- NULL trong một index — thiếu nó thì một lượt follow có thể bị ghi hai lần.
CREATE UNIQUE INDEX IF NOT EXISTS idx_notifications_once ON notifications
    (user_id, actor_id, kind, COALESCE(post_id, 0), COALESCE(comment_id, 0));

-- +goose Down
DROP TABLE IF EXISTS notifications;
