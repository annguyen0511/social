-- +goose Up
-- One level of replies, not a tree. parent_id always points at a top-level
-- comment: replying to a reply lands in the same thread, which is what the
-- insert in the store enforces with COALESCE(parent.parent_id, parent.id).
--
-- An unbounded tree would need a recursive CTE on every read, run out of
-- indentation on a phone after about four levels, and make pagination genuinely
-- hard — you cannot fetch "the next 20" when those 20 are scattered across
-- branches. None of that buys anything here.
--
-- Trả lời một cấp, không phải một cái cây. parent_id luôn trỏ tới một bình
-- luận gốc: trả lời cho một trả lời sẽ rơi vào cùng luồng, và đó là thứ mà
-- lệnh chèn trong tầng store bảo đảm bằng COALESCE(parent.parent_id, parent.id).
--
-- Một cái cây không giới hạn sẽ cần recursive CTE ở mỗi lần đọc, hết chỗ thụt
-- lề trên điện thoại sau khoảng bốn cấp, và khiến phân trang trở thành bài
-- toán thật sự khó — không thể lấy "20 cái tiếp theo" khi 20 cái đó nằm rải
-- rác ở các nhánh. Không điều nào trong đó đổi lại được gì ở đây.
ALTER TABLE comments
    ADD COLUMN parent_id bigint REFERENCES comments (id) ON DELETE CASCADE;

-- Serves both the reply lists and the reply counts. idx_comments_post_id
-- already exists but is on post_id alone, so it cannot answer either.
--
-- Phục vụ cả danh sách trả lời lẫn phép đếm trả lời. idx_comments_post_id đã
-- có sẵn nhưng chỉ trên post_id nên không trả lời được cả hai việc đó.
CREATE INDEX IF NOT EXISTS idx_comments_parent_id ON comments (parent_id, id);

-- Mentions live in their own table rather than inside the text.
--
-- The text keeps exactly what was typed, and the link is rebuilt from
-- user_id. That matters because usernames can be changed: store the literal
-- "@an.nguyen" and a rename either breaks the link or — worse — hands every
-- old mention to whoever registers the freed name next.
--
-- Nhắc tên nằm ở bảng riêng chứ không nằm trong nội dung.
--
-- Nội dung giữ đúng thứ đã gõ, còn đường dẫn được dựng lại từ user_id. Điều
-- đó quan trọng vì username đổi được: lưu thẳng chữ "@an.nguyen" thì khi đổi
-- tên, đường dẫn hoặc chết, hoặc tệ hơn là trao toàn bộ những lần nhắc cũ cho
-- bất kỳ ai đăng ký lấy cái tên vừa được giải phóng.
CREATE TABLE IF NOT EXISTS mentions (
    user_id    bigint NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    post_id    bigint REFERENCES posts (id) ON DELETE CASCADE,
    comment_id bigint REFERENCES comments (id) ON DELETE CASCADE,
    created_at timestamp(0) with time zone NOT NULL DEFAULT NOW(),

    -- Exactly one of the two, never both and never neither.
    -- Đúng một trong hai, không bao giờ cả hai và không bao giờ không cái nào.
    CONSTRAINT mentions_one_target CHECK ((post_id IS NULL) <> (comment_id IS NULL))
);

-- The same person cannot be mentioned twice in one comment, however many
-- times their name appears in the text.
--
-- Cùng một người không thể bị nhắc hai lần trong một bình luận, dù tên họ
-- xuất hiện bao nhiêu lần trong nội dung.
CREATE UNIQUE INDEX IF NOT EXISTS idx_mentions_comment ON mentions (comment_id, user_id)
    WHERE comment_id IS NOT NULL;
CREATE UNIQUE INDEX IF NOT EXISTS idx_mentions_post ON mentions (post_id, user_id)
    WHERE post_id IS NOT NULL;

-- "Who mentioned me", which is the query a notification list will run.
-- "Ai đã nhắc tôi", truy vấn mà một danh sách thông báo sẽ chạy.
CREATE INDEX IF NOT EXISTS idx_mentions_user_id ON mentions (user_id, created_at DESC);

-- +goose Down
DROP TABLE IF EXISTS mentions;
DROP INDEX IF EXISTS idx_comments_parent_id;
ALTER TABLE comments DROP COLUMN IF EXISTS parent_id;
