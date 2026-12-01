package store

import "testing"

// Emoji nào cũng được, kể cả emoji ghép nhiều rune; chữ, số trần, hai emoji
// liền nhau hay chuỗi rỗng thì không.
//
// Any emoji at all, sequences of several runes included; text, a bare digit,
// two emoji side by side or nothing at all are refused.
func TestValidReaction(t *testing.T) {
	ok := []string{"👍", "❤️", "😂", "👍🏽", "🇻🇳", "👨‍👩‍👧", "1️⃣", "🏳️‍🌈", "©️", "🫠"}
	bad := []string{"", "a", "ok", "1", "👍👍", "👍 ", " ", "đ", "😀a", "<script>"}

	for _, s := range ok {
		if !ValidReaction(s) {
			t.Errorf("%q phải hợp lệ", s)
		}
	}
	for _, s := range bad {
		if ValidReaction(s) {
			t.Errorf("%q không được hợp lệ", s)
		}
	}
}
