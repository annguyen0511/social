package model

import (
	"errors"
	"regexp"
)

// UsernamePattern is what a username may be made of.
//
// The restriction exists for one concrete reason: a mention is parsed out of
// free text, and `@an nguyen oi` cannot be read at all if a space is allowed
// in a name — there is no way to tell a mention of "an" followed by prose
// from a mention of "an nguyen". So the set of characters a username may use
// and the set a mention may scan for have to be the same set, defined once,
// here.
//
// UsernamePattern quy định một username được tạo từ những ký tự nào.
//
// Ràng buộc này có một lý do cụ thể: một lần nhắc tên được tách ra từ văn bản
// tự do, mà `@an nguyen oi` thì không đọc nổi nếu tên được phép chứa dấu cách
// — không có cách nào phân biệt việc nhắc "an" rồi viết tiếp với việc nhắc
// "an nguyen". Nên tập ký tự mà username được dùng và tập ký tự mà phép nhắc
// tên quét tìm buộc phải là cùng một tập, định nghĩa đúng một lần, ở đây.
const UsernamePattern = `[A-Za-z0-9._]{2,30}`

var usernameRe = regexp.MustCompile(`^` + UsernamePattern + `$`)

var ErrBadUsername = errors.New("username must be 2 to 30 characters, using only letters, digits, dots and underscores")

// ValidUsername reports whether name is one a person may hold.
// ValidUsername cho biết name có phải một username hợp lệ hay không.
func ValidUsername(name string) bool { return usernameRe.MatchString(name) }
