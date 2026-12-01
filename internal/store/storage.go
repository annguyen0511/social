package store

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/annguyen0511/social/internal/model"
)

var (
	ErrNotFound = errors.New("resource not found")
	ErrConflict = errors.New("resource conflict")
	ErrBlocked  = errors.New("a block exists between the two users")

	ErrCannotMessage = errors.New("you can only message people who follow you back")
	ErrNotGroup      = errors.New("this is not a group conversation")
	ErrNotOwner      = errors.New("only the group's owner can do that")
	ErrGroupFull     = errors.New("a group holds at most 20 people")
	ErrGroupEmpty    = errors.New("a group needs at least one other person")
	ErrReplyNotFound = errors.New("the message being replied to is not in this conversation")

	ErrDuplicateEmail    = errors.New("a user with that email already exists")
	ErrDuplicateUsername = errors.New("a user with that username already exists")

	QueryTimeoutDuration = time.Second * 5
)

type Storage struct {
	Post interface {
		Create(context.Context, *model.Post) error
		Update(context.Context, *model.Post) error
		GetById(context.Context, int64) (*model.Post, error)
		AttachImage(ctx context.Context, postID int64, fileName string, width, height, position int) error
		ImageNames(ctx context.Context, postID int64) ([]string, error)
		HasImage(ctx context.Context, postID int64, fileName string) (bool, error)
		Delete(context.Context, int64) error
		GetUserFeed(context.Context, int64, PaginationQuery) ([]model.FeedPost, int64, error)
		FeedAudience(ctx context.Context, authorID int64, visibility string, candidates []int64) ([]int64, error)
		GetByUser(ctx context.Context, authorID, viewerID int64, page PaginationQuery) ([]model.FeedPost, int64, error)
		CountByUser(ctx context.Context, authorID, viewerID int64) (int64, error)
		GetSaved(ctx context.Context, viewerID int64, page PaginationQuery) ([]model.FeedPost, int64, error)
		GetReposted(ctx context.Context, authorID, viewerID int64, page PaginationQuery) ([]model.FeedPost, int64, error)
	}

	User interface {
		Create(context.Context, *model.User) error
		CreateAndInvited(context.Context, *model.User, string, time.Duration) error
		Activate(context.Context, string) error
		Delete(context.Context, int64) error
		Update(context.Context, *model.User) error
		GetById(context.Context, int64) (*model.User, error)
		GetByEmail(context.Context, string) (*model.User, error)
		CreateResetToken(ctx context.Context, userID int64, token string, exp time.Duration) error
		ResetPassword(ctx context.Context, token string, hashed []byte) error
		ChangePassword(ctx context.Context, userID int64, hashed []byte) error
		Search(ctx context.Context, viewerID int64, q string, page PaginationQuery) ([]model.UserSummary, int64, error)
		Mentionable(ctx context.Context, viewerID int64, q string, limit int) ([]model.MentionedUser, error)
	}

	Notification interface {
		List(ctx context.Context, userID int64, page PaginationQuery) ([]model.Notification, int64, error)
		UnreadCount(ctx context.Context, userID int64) (int64, error)
		MarkRead(ctx context.Context, userID, id int64) error
	}

	Conversation interface {
		Get(ctx context.Context, viewerID, conversationID int64) (*model.Conversation, error)
		List(ctx context.Context, viewerID int64, page PaginationQuery) ([]model.Conversation, int64, error)
		UnreadCount(ctx context.Context, viewerID int64) (int64, error)
		OpenDirect(ctx context.Context, me, other int64) (id int64, created bool, err error)
		Send(ctx context.Context, senderID int64, m *model.Message) error
		Messages(ctx context.Context, conversationID, before, after int64, limit int) ([]model.Message, bool, error)
		MarkRead(ctx context.Context, viewerID, conversationID, messageID int64) error
		GetMessage(ctx context.Context, conversationID, messageID int64) (*model.Message, error)

		CreateGroup(ctx context.Context, creatorID int64, name string, memberIDs []int64) (int64, error)
		Rename(ctx context.Context, actorID, conversationID int64, name string) error
		Members(ctx context.Context, conversationID int64) ([]model.Member, error)
		AddMembers(ctx context.Context, actorID, conversationID int64, userIDs []int64) (int, error)
		RemoveMember(ctx context.Context, actorID, conversationID, userID int64) error
		Leave(ctx context.Context, actorID, conversationID int64) error
		MemberIDs(ctx context.Context, conversationID int64) ([]int64, error)

		React(ctx context.Context, actorID, conversationID, messageID int64, emoji string) error
		Unreact(ctx context.Context, actorID, conversationID, messageID int64) error
	}

	Push interface {
		Save(ctx context.Context, sub PushSubscription) error
		Delete(ctx context.Context, userID int64, endpoint string) error
		Forget(ctx context.Context, endpoint string) error
		ForUsers(ctx context.Context, userIDs []int64) ([]PushSubscription, error)
	}

	Comment interface {
		Create(context.Context, *model.Comment) error
		GetByPostId(ctx context.Context, postID, viewerID int64) ([]model.Comment, error)
		GetReplies(ctx context.Context, postID, commentID, viewerID int64) ([]model.Comment, error)
		GetByID(ctx context.Context, postID, commentID int64) (*model.Comment, error)
		Update(context.Context, *model.Comment) error
		Delete(ctx context.Context, commentID int64) error
	}
	Follow interface {
		Follow(context.Context, int64, int64) error
		Unfollow(context.Context, int64, int64) error
		GetFollowers(context.Context, int64, PaginationQuery) ([]model.Follow, int64, error)
		GetFollowing(context.Context, int64, PaginationQuery) ([]model.Follow, int64, error)
		IsFollowing(context.Context, int64, int64) (bool, error)
		Counts(ctx context.Context, userID int64) (followers int64, following int64, err error)
		Followers(ctx context.Context, userID, viewerID int64, page PaginationQuery) ([]model.UserSummary, int64, error)
		Following(ctx context.Context, userID, viewerID int64, page PaginationQuery) ([]model.UserSummary, int64, error)
	}
	Block interface {
		Block(ctx context.Context, blockerId int64, blockedId int64) error
		Unblock(ctx context.Context, blockerId int64, blockedId int64) error
		ListBlocking(ctx context.Context, blockerId int64, page PaginationQuery) ([]model.User, int64, error)
		IsBlocking(ctx context.Context, blockerId int64, blockedId int64) (bool, error)
		Exists(ctx context.Context, userID, otherID int64) (bool, error)
	}
	Repost interface {
		Repost(ctx context.Context, postID, userID int64) error
		Unrepost(ctx context.Context, postID, userID int64) error
		Stats(ctx context.Context, postID, viewerID int64) (int64, bool, error)
	}
	Save interface {
		Save(ctx context.Context, postID, userID int64) error
		Unsave(ctx context.Context, postID, userID int64) error
		IsSaved(ctx context.Context, postID, viewerID int64) (bool, error)
	}
	Like interface {
		Like(ctx context.Context, postID, userID int64) error
		Unlike(ctx context.Context, postID, userID int64) error
		Stats(ctx context.Context, postID, viewerID int64) (int64, bool, error)
	}
	CloseFriend interface {
		Add(ctx context.Context, userID int64, friendID int64) error
		Remove(ctx context.Context, userID int64, friendID int64) error
		List(ctx context.Context, userID int64, page PaginationQuery) ([]model.User, int64, error)
		IsCloseFriend(ctx context.Context, userID, friendID int64) (bool, error)
	}
}

func NewStorage(db *sql.DB) Storage {
	return Storage{
		Post:         &PostStore{db},
		User:         &UserStore{db},
		Comment:      &CommentStore{db},
		Notification: &NotificationStore{db},
		Conversation: &ConversationStore{db},
		Push:         &PushStore{db},
		Follow:       &FollowStore{db},
		Block:        &BlockStore{db},
		Like:         &LikeStore{db},
		Save:         &SaveStore{db},
		Repost:       &RepostStore{db},
		CloseFriend:  &CloseFriendStore{db},
	}
}

// withTx runs fn inside a transaction: fn returning nil commits, any error
// rolls back. The deferred Rollback is a no-op after a successful Commit, and
// it is what releases the connection if fn panics — middleware.Recoverer would
// otherwise keep the server alive with a connection stuck "idle in
// transaction", still holding its locks.
//
// withTx chạy fn bên trong một transaction: fn trả về nil thì commit, trả về
// lỗi thì rollback. Lệnh Rollback trong defer không làm gì sau khi Commit
// thành công, và nó chính là thứ trả connection về pool khi fn panic — nếu
// không, middleware.Recoverer sẽ giữ server sống với một connection kẹt ở
// trạng thái "idle in transaction" và vẫn đang giữ khoá.
func withTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	// Anything fn decides to nudge people about is thrown away unless the
	// transaction commits. notify() records those decisions while still
	// inside fn, where the rows it describes may yet be rolled back, so the
	// mark taken here is what tells a real change from one that never
	// happened.
	//
	// Mọi cú huých mà fn quyết định gửi đều bị vứt bỏ trừ khi transaction
	// commit được. notify() ghi lại các quyết định đó khi còn ở trong fn,
	// nơi những dòng dữ liệu nó mô tả vẫn có thể bị rollback, nên cái mốc
	// lấy ở đây là thứ phân biệt một thay đổi thật với một thay đổi chưa
	// từng xảy ra.
	var mark int
	pending := pendingFrom(ctx)
	if pending != nil {
		mark = pending.mark()
	}
	undo := func() {
		if pending != nil {
			pending.truncate(mark)
		}
	}

	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		undo()
		return err
	}
	defer tx.Rollback()

	if err := fn(tx); err != nil {
		undo()
		return err
	}

	if err := tx.Commit(); err != nil {
		undo()
		return err
	}
	return nil
}
