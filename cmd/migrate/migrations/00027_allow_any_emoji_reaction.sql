-- +goose Up
-- Any single emoji, not only the six quick ones. What counts as "a single
-- emoji" is decided in Go (store.ValidReaction), which can segment text into
-- graphemes; SQL cannot. This keeps only a ceiling: the longest sequences in
-- use, families and flags of subdivisions, run to about ten code points.
--
-- Bất kỳ emoji đơn nào, không chỉ sáu emoji nhanh. Thế nào là "một emoji đơn"
-- do Go quyết định (store.ValidReaction), vì Go tách được văn bản thành từng
-- grapheme còn SQL thì không. Ở đây chỉ giữ một mức trần: các chuỗi dài nhất
-- đang dùng, như gia đình hay cờ của vùng lãnh thổ, dài khoảng mười code point.
ALTER TABLE message_reactions DROP CONSTRAINT IF EXISTS message_reactions_emoji_check;
ALTER TABLE message_reactions ADD CONSTRAINT message_reactions_emoji_length
    CHECK (char_length(emoji) BETWEEN 1 AND 16);

-- +goose Down
ALTER TABLE message_reactions DROP CONSTRAINT IF EXISTS message_reactions_emoji_length;
DELETE FROM message_reactions WHERE emoji NOT IN ('👍', '❤️', '😂', '😮', '😢', '😡');
ALTER TABLE message_reactions ADD CONSTRAINT message_reactions_emoji_check
    CHECK (emoji IN ('👍', '❤️', '😂', '😮', '😢', '😡'));
