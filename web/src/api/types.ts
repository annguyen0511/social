// Shapes the Go API returns. Hand-written for now; once a client is generated
// from docs/swagger.json these can be replaced by the generated types.
//
// Các kiểu dữ liệu API Go trả về. Hiện viết tay; khi nào sinh client từ
// docs/swagger.json thì thay bằng kiểu sinh tự động.

export type Envelope<T> = {
  status: string
  data: T
  is_success: boolean
  message?: string
}

export type ApiError = {
  error: boolean
  message: string
}

export type Pagination<T> = {
  items: T[]
  page: number
  page_size: number
  total_items: number
  total_pages: number
}

export type User = {
  id: number
  first_name: string
  last_name: string
  avatar_url: string
  username: string
  email: string
  is_active: boolean
  created_at: string
  updated_at: string
}

// Trang cá nhân trả về thêm hai con số mà chỉ nó cần. Chúng không nằm trong
// User vì kiểu đó còn là tác giả bài viết, tác giả bình luận và kết quả tìm
// kiếm — những chỗ không hề đếm follow.
//
// A profile carries two extra figures only it needs. They are not on User
// because that type is also a post's author, a comment's author and a search
// result, none of which count follows.
export type UserProfile = User & {
  posts_count: number
  followers_count: number
  following_count: number
}

// Một người trong một danh sách người: thông tin user, kèm việc người đang
// đọc đã theo dõi họ chưa. Dùng chung cho kết quả tìm kiếm, danh sách người
// theo dõi và danh sách đang theo dõi — cả ba đúng là hình dạng này.
//
// One person in a list of people: the user, plus whether the reader already
// follows them. Shared by search results, a follower list and a following
// list, because all three are exactly this shape.
export type UserSummary = User & {
  is_following: boolean
}

// Mỗi field là optional: field không gửi thì giữ nguyên giá trị cũ. Gửi
// avatar_url là chuỗi rỗng nghĩa là xoá ảnh.
//
// Every field is optional: one left out keeps its current value. Sending
// avatar_url as an empty string removes the picture.
export type ProfileUpdate = {
  first_name?: string
  last_name?: string
  username?: string
  avatar_url?: string
}

export type FriendshipStatus = {
  user_id: number
  is_following: boolean
  is_blocking: boolean
  is_close_friend: boolean
}

// Ai đó được nhắc tên. Ở một bình luận đã lưu chỉ có id và username, vì
// client chỉ cần biết @token nào là thật; ô gợi ý thì trả thêm tên và ảnh để
// vẽ được một dòng người dùng nhận ra.
//
// Somebody named in a body. A stored mention carries only id and username,
// since the client only needs to know which @tokens are real; the typeahead
// returns the name and picture too, so it can draw a row people recognise.
export type MentionedUser = {
  id: number
  username: string
  first_name?: string
  last_name?: string
  avatar_url?: string
}

export type Comment = {
  id: number
  post_id: number
  user_id: number
  // null với bình luận gốc. Trả lời chỉ sâu một cấp, nên trường này không
  // bao giờ trỏ tới một trả lời khác.
  //
  // null on a top-level comment. Replies are one level deep, so this never
  // points at another reply.
  parent_id: number | null
  content: string
  created_at: string
  updated_at: string
  // Server tính sẵn, không để client so hai chuỗi thời gian.
  // Computed by the server rather than left to the client to compare two
  // formatted timestamps.
  edited: boolean
  user: User
  // reply_count là tổng số, replies chỉ là vài cái đầu — hai con số khác
  // nhau, và chênh lệch giữa chúng chính là dòng "xem tất cả N trả lời".
  //
  // reply_count is the total while replies holds only the first few — two
  // different numbers, and the gap between them is the "see all N replies"
  // line.
  reply_count: number
  replies: Comment[]
  mentions: MentionedUser[]
}

// Chi tiết một bài: giống bài trong feed nhưng kèm danh sách bình luận, và
// không có hai con số đếm vì endpoint chi tiết trả về bình luận thật.
//
// One post in detail: the same shape as a feed post but carrying its comments,
// and without the two counts, because the detail endpoint returns the real
// comments instead.
export type Post = {
  id: number
  title: string
  content: string
  user_id: number
  tags: string[] | null
  visibility: Visibility
  // Luôn là một mảng, kể cả khi rỗng — server trả [] chứ không bao giờ trả
  // null, nên mọi nơi dùng đều duyệt được mà không phải kiểm trước.
  //
  // Always an array, empty included — the server returns [] and never null,
  // so every caller can map over it without checking first.
  images: PostImage[]
  user: User
  comments: Comment[] | null
  created_at: string
  updated_at: string
  version: number
  like_count: number
  is_liked: boolean
  is_saved: boolean
  repost_count: number
  is_reposted: boolean
}

// Trạng thái thích sau khi bấm, do server trả về. Client không tự cộng trừ:
// một cái nút tự cộng thêm một sẽ sai ngay khi có người khác cũng vừa thích
// bài đó.
//
// The like state after a press, as the server reports it. The client does not
// do its own arithmetic: a button that adds one locally is wrong the moment
// somebody else likes the same post.
export type LikeState = {
  like_count: number
  is_liked: boolean
}

// Không có số đếm đi kèm: việc lưu bài là riêng tư, không ai được biết có bao
// nhiêu người đã lưu một bài.
//
// No count beside it: saving is private, and how many people saved a post is
// nobody's business.
export type SaveState = {
  is_saved: boolean
}

// Khác với lưu bài, repost là công khai nên có số đếm đi kèm.
//
// Unlike saving, a repost is public, so it comes with a count.
export type RepostState = {
  repost_count: number
  is_reposted: boolean
}

// "private" nghĩa là chỉ tác giả và những người tác giả đã đưa vào danh sách
// bạn thân đọc được. Không phải "chỉ mình tôi".
//
// "private" means the author plus whoever the author listed as a close
// friend. It does not mean "only me".
export type Visibility = 'public' | 'private'

// width/height đi kèm để trình duyệt chừa đúng chỗ trước khi ảnh tải xong.
// Thiếu chúng thì feed nhảy giật mỗi lần một tấm ảnh hiện ra.
//
// width/height travel with it so the browser can reserve the right space
// before the picture arrives. Without them the feed jumps as each one lands.
export type PostImage = {
  url: string
  width: number
  height: number
}

export type PostCreate = {
  title: string
  content: string
  tags?: string[]
  visibility?: Visibility
}

export type PostUpdate = {
  title?: string
  content?: string
  tags?: string[]
  visibility?: Visibility
}

export type FeedPost = {
  id: number
  title: string
  content: string
  user_id: number
  tags: string[] | null
  visibility: Visibility
  // Luôn là một mảng, kể cả khi rỗng — server trả [] chứ không bao giờ trả
  // null, nên mọi nơi dùng đều duyệt được mà không phải kiểm trước.
  //
  // Always an array, empty included — the server returns [] and never null,
  // so every caller can map over it without checking first.
  images: PostImage[]
  user: User
  comment_count: number
  like_count: number
  is_liked: boolean
  is_saved: boolean
  repost_count: number
  is_reposted: boolean
  created_at: string
  updated_at: string
  version: number
}

export type RegisteredUser = {
  user: User
  // Only present outside production, where the API has no mailer to send it.
  // Chỉ có khi chạy ngoài production, nơi API chưa có mailer để gửi đi.
  token?: string
}

export type NotificationKind =
  | 'follow'
  | 'like'
  | 'comment'
  | 'reply'
  | 'mention'
  // Hai loại này đi tới người theo dõi, không đi tới người bị tác động.
  // 'repost' là "bài của bạn vừa bị đăng lại"; 'new_repost' là "người bạn
  // theo dõi vừa đăng lại một bài".
  //
  // These two go to followers rather than to the person acted upon.
  // 'repost' is "your post was reposted"; 'new_repost' is "somebody you
  // follow reposted something".
  | 'repost'
  | 'new_post'
  | 'new_repost'

// Thông báo mang sẵn người gây ra và đủ phần nội dung để nói rõ chuyện gì —
// một danh sách hai mươi dòng đọc xong bằng một request, không phải hai mươi
// request nữa để tra từng cái.
//
// A notification arrives with the person who caused it and enough of the
// content to say what happened — a list of twenty is read in one request,
// not twenty more to look each one up.
export type Notification = {
  id: number
  kind: NotificationKind
  actor: User
  post_id: number | null
  post_title?: string
  comment_id: number | null
  comment_text?: string
  // null khi chưa đọc. Là mốc thời gian chứ không phải boolean, vì "họ thấy
  // lúc nào" là câu hỏi sẽ được hỏi khi có gì đó sai.
  //
  // null while unread. A timestamp rather than a boolean, because "when did
  // they see it" is the question asked when something looks wrong.
  read_at: string | null
  created_at: string
}

// Một cuộc trò chuyện như hộp thư và phần đầu khung chat hiển thị.
// peer là null với nhóm, và cả khi người còn lại đã xoá tài khoản.
//
// A conversation as the inbox and the top of a chat show it. peer is null
// for a group, and also once the other person has deleted their account.
export type Conversation = {
  id: number
  type: 'direct' | 'group'
  name: string
  peer: User | null
  member_count: number
  // Người kia trong chat 1-1 có đang mở trang không. Luôn false với nhóm.
  // Whether the other person in a direct chat has the site open. Always
  // false for a group.
  peer_online: boolean
  // Chỉ trưởng nhóm mới xoá được người khác khỏi nhóm.
  // Only a group's owner may remove other people from it.
  my_role: 'owner' | 'member'
  last_message: Message | null
  last_read_message_id: number
  // Dừng đếm ở 100; giao diện hiện "99+".
  // Stops counting at 100; the interface shows "99+".
  unread_count: number
  can_message: boolean
  activity_at: string
  created_at: string
}

export type Message = {
  id: number
  conversation_id: number
  // null khi tài khoản người gửi đã bị xoá.
  // null once the sender's account has been deleted.
  sender: User | null
  type: 'text' | 'system'
  content: string
  client_message_id: string | null
  created_at: string
  reactions: Reaction[]
  reply_to: ReplyPreview | null
  image: MessageImage | null
}

export type ReplyPreview = {
  id: number
  sender: User | null
  type: 'text' | 'system'
  // Đã cắt còn 140 ký tự. / Already cut to 140 characters.
  content: string
  has_image: boolean
}

export type MessageImage = {
  url: string
  width: number
  height: number
}

// Hàng reaction nhanh mặc định. Server nhận bất kỳ emoji đơn nào; sáu cái
// này chỉ là thứ hiện sẵn trước khi người dùng có emoji quen tay của riêng mình.
//
// The default quick row. The server accepts any single emoji; these six are
// only what shows before someone has favourites of their own.
export const QUICK_REACTIONS = ['👍', '❤️', '😂', '😮', '😢', '😡'] as const

export type Reaction = {
  emoji: string
  count: number
  user_ids: number[]
}

export type Member = User & {
  role: 'owner' | 'member'
  joined_at: string
  last_read_message_id: number
  online: boolean
}

// Phân trang theo con trỏ: mỗi trang cũ trước mới sau, has_more nói còn nữa
// theo đúng hướng đã hỏi.
//
// Cursor paging: each page oldest first, has_more saying whether there is
// more in the direction asked for.
export type MessagePage = {
  items: Message[]
  has_more: boolean
}
