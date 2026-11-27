-- +goose Up
-- Two new kinds, and they are the first that go to many people at once.
--
-- They need names of their own rather than reusing 'repost', because that
-- one already means something else: it goes to the author of the post that
-- was reposted. The new one goes to the reposter's followers. Same actor,
-- same post, different reader, opposite sentence — "somebody reposted your
-- post" against "somebody you follow reposted something".
--
-- Hai loại mới, và là những loại đầu tiên gửi tới nhiều người cùng lúc.
--
-- Chúng cần tên riêng chứ không dùng lại 'repost', vì loại đó đã mang nghĩa
-- khác: nó đi tới tác giả của bài bị đăng lại. Loại mới đi tới những người
-- theo dõi người đăng lại. Cùng một người gây ra, cùng một bài, khác người
-- đọc, câu chữ ngược nhau — "ai đó đã đăng lại bài của bạn" so với "người
-- bạn theo dõi vừa đăng lại một bài".
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_shape;

ALTER TABLE notifications ADD CONSTRAINT notifications_shape CHECK (
    (kind = 'follow' AND post_id IS NULL AND comment_id IS NULL)
    OR (kind IN ('like', 'repost', 'new_post', 'new_repost')
        AND post_id IS NOT NULL AND comment_id IS NULL)
    OR (kind IN ('comment', 'reply', 'mention')
        AND post_id IS NOT NULL AND comment_id IS NOT NULL)
);

-- The fan-out reads follows by who is being followed, to find an author's
-- followers. idx_follows_following_id from 00011 already covers that, so
-- nothing else is needed here — noted so the next person does not go looking
-- for a missing index.
--
-- Phần phát tán đọc bảng follows theo người được theo dõi, để tìm ra những
-- ai theo dõi một tác giả. idx_follows_following_id từ 00011 đã phục vụ việc
-- đó rồi nên ở đây không cần thêm gì — ghi lại để người sau khỏi đi tìm một
-- index không tồn tại.

-- +goose Down
ALTER TABLE notifications DROP CONSTRAINT IF EXISTS notifications_shape;

DELETE FROM notifications WHERE kind IN ('new_post', 'new_repost');

ALTER TABLE notifications ADD CONSTRAINT notifications_shape CHECK (
    (kind = 'follow' AND post_id IS NULL AND comment_id IS NULL)
    OR (kind IN ('like', 'repost') AND post_id IS NOT NULL AND comment_id IS NULL)
    OR (kind IN ('comment', 'reply', 'mention')
        AND post_id IS NOT NULL AND comment_id IS NOT NULL)
);
