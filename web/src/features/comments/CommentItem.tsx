import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { get } from '../../api/client'
import type { Comment } from '../../api/types'
import { formatDateTime } from '../../lib/format'
import { UserAvatar } from '../users/UserAvatar'
import { CommentActions } from './CommentActions'
import { CommentEditor } from './CommentEditor'
import { CommentForm } from './CommentForm'
import { CommentText } from './CommentText'

/**
 * One comment, with its replies under it.
 *
 * Replies are indented exactly one step and never more, because the data has
 * exactly one level: a reply to a reply is stored against the same parent,
 * so there is no second step to draw.
 *
 * Một bình luận, kèm các trả lời bên dưới.
 *
 * Trả lời thụt vào đúng một bậc và không bao giờ hơn, vì dữ liệu chỉ có đúng
 * một cấp: trả lời cho một trả lời được lưu dưới cùng parent, nên không có
 * bậc thứ hai nào để vẽ.
 */
export function CommentItem({
  comment,
  postID,
  meID,
}: {
  comment: Comment
  postID: number
  // Ai đang đọc. Chỉ dùng để quyết định có vẽ menu sửa/xoá hay không — server
  // vẫn kiểm lại quyền sở hữu, nên giấu cái menu là chuyện giao diện chứ
  // không phải chuyện bảo mật.
  //
  // Who is reading. Used only to decide whether to draw the edit menu — the
  // server checks ownership regardless, so hiding the menu is a matter of
  // interface rather than of security.
  meID?: number
}) {
  const [replying, setReplying] = useState(false)
  const [expanded, setExpanded] = useState(false)
  const [editing, setEditing] = useState(false)

  // Phần còn lại của luồng chỉ được tải khi người dùng xin. Một bài có hai
  // mươi bình luận, mỗi cái một cuộc cãi vã, sẽ là hai mươi lượt gọi cho thứ
  // không ai mở ra.
  //
  // The rest of the thread is only fetched when asked for. A post with
  // twenty comments, each with an argument under it, would otherwise be
  // twenty requests for something nobody opened.
  const all = useQuery({
    queryKey: ['replies', postID, comment.id],
    queryFn: ({ signal }) =>
      get<Comment[]>(`/v1/posts/${postID}/comments/${comment.id}/replies`, signal),
    enabled: expanded,
  })

  const hidden = comment.reply_count - comment.replies.length
  const replies = expanded && all.data ? all.data : comment.replies

  // Sau khi gửi một trả lời, luồng phải mở ra thì mới thấy nó.
  //
  // Trả lời mới xếp cuối luồng, mà khi chưa mở thì chỉ ba cái đầu hiện ra.
  // Luồng đã có từ ba trả lời trở lên thì câu vừa gửi nằm ngoài khoảng đó —
  // người dùng bấm Gửi và không thấy gì xảy ra. Mở luồng ra là cách duy
  // nhất để câu của họ nằm trong tầm nhìn.
  //
  // After sending a reply, the thread has to open for it to be seen.
  //
  // A new reply goes to the end of the thread, and while the thread is
  // closed only the first three show. On a thread that already had three
  // or more, the one just sent falls outside that window — the person
  // presses Send and nothing appears to happen. Opening the thread is the
  // only way their own words land in view.
  const afterReply = () => {
    if (expanded) void all.refetch()
    else setExpanded(true)
  }

  return (
    <li className="rounded-xl border border-border p-4">
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <Header comment={comment} />
          {editing ? (
            <CommentEditor
              comment={comment}
              postID={postID}
              onDone={() => setEditing(false)}
            />
          ) : (
            <CommentText content={comment.content} mentions={comment.mentions} />
          )}
        </div>

        {comment.user.id === meID && !editing && (
          <CommentActions
            comment={comment}
            postID={postID}
            onEdit={() => setEditing(true)}
          />
        )}
      </div>

      {!editing && (
        <div className="mt-2 flex items-center gap-3 text-xs text-muted-foreground">
          <Stamp comment={comment} />
          <button
            type="button"
            onClick={() => setReplying((open) => !open)}
            className="font-medium hover:text-foreground"
          >
            {replying ? 'Huỷ' : 'Trả lời'}
          </button>
        </div>
      )}

      {replying && (
        <div className="mt-3">
          <CommentForm
            postID={postID}
            parentID={comment.id}
            replyingTo={comment.user.username}
            onDone={() => {
              setReplying(false)
              afterReply()
            }}
          />
        </div>
      )}

      {replies.length > 0 && (
        <ul className="mt-3 space-y-3 border-l border-border pl-4">
          {replies.map((reply) => (
            <Reply
              key={reply.id}
              reply={reply}
              postID={postID}
              meID={meID}
              threadID={comment.id}
              onReplied={afterReply}
            />
          ))}
        </ul>
      )}

      {hidden > 0 && !expanded && (
        <button
          type="button"
          onClick={() => setExpanded(true)}
          className="mt-3 ml-4 text-xs font-medium text-muted-foreground hover:text-foreground"
        >
          Xem tất cả {comment.reply_count} trả lời
        </button>
      )}

      {expanded && all.isPending && (
        <p className="mt-3 ml-4 flex items-center gap-2 text-xs text-muted-foreground">
          <Loader2 className="size-3 animate-spin" />
          Đang tải trả lời…
        </p>
      )}
    </li>
  )
}

// A reply draws the same way as the comment above it, and can be replied to
// in turn — but the answer joins the same thread rather than opening a new
// one under it.
//
// That is the whole of the two-tier rule, and it is why no third level ever
// has to be drawn: the store re-roots a reply-to-a-reply onto the same
// parent, so a conversation of any length stays one flat run. What keeps it
// readable is the @name the form fills in, which says who each line is
// answering.
//
// Một trả lời vẽ giống hệt bình luận phía trên nó, và cũng đáp lại được —
// nhưng câu đáp nhập vào cùng luồng chứ không mở một luồng mới bên dưới.
//
// Đó là toàn bộ luật hai bậc, và là lý do không bao giờ phải vẽ tới cấp thứ
// ba: tầng store kéo một trả lời-của-trả lời về cùng một parent, nên một
// cuộc đối thoại dài bao nhiêu vẫn là một mạch phẳng. Thứ giữ cho nó đọc
// được là cái @tên mà biểu mẫu điền sẵn, nó nói rõ mỗi dòng đang đáp lại ai.
function Reply({
  reply,
  postID,
  meID,
  threadID,
  onReplied,
}: {
  reply: Comment
  postID: number
  meID?: number
  // Bình luận gốc của luồng, không phải trả lời đang được đáp. Tầng store
  // dù sao cũng kéo về đây, nhưng gửi thẳng id đúng thì phía client không
  // phải dựa vào một hành vi nằm ở chỗ khác.
  //
  // The thread's top-level comment, not the reply being answered. The store
  // re-roots to it anyway, but sending the right id means the client is not
  // leaning on behaviour that lives somewhere else.
  threadID: number
  onReplied: () => void
}) {
  const [editing, setEditing] = useState(false)
  const [replying, setReplying] = useState(false)

  return (
    <li>
      <div className="flex items-start gap-2">
        <div className="min-w-0 flex-1">
          <Header comment={reply} />
          {editing ? (
            <CommentEditor comment={reply} postID={postID} onDone={() => setEditing(false)} />
          ) : (
            <CommentText content={reply.content} mentions={reply.mentions} />
          )}
        </div>

        {reply.user.id === meID && !editing && (
          <CommentActions comment={reply} postID={postID} onEdit={() => setEditing(true)} />
        )}
      </div>

      {!editing && (
        <div className="mt-2 flex items-center gap-3 text-xs text-muted-foreground">
          <Stamp comment={reply} />
          <button
            type="button"
            onClick={() => setReplying((open) => !open)}
            className="font-medium hover:text-foreground"
          >
            {replying ? 'Huỷ' : 'Trả lời'}
          </button>
        </div>
      )}

      {replying && (
        <div className="mt-3">
          <CommentForm
            postID={postID}
            parentID={threadID}
            replyingTo={reply.user.username}
            onDone={() => {
              setReplying(false)
              onReplied()
            }}
          />
        </div>
      )}
    </li>
  )
}

// Thời điểm đăng, kèm dấu "đã chỉnh sửa" khi nội dung không còn là bản đầu.
// Nó phải hiện ra: viết lại một câu sau khi có người trả lời, mà không nói
// gì, sẽ biến câu đáp của họ thành lời đáp cho thứ chưa từng được hỏi.
//
// When it was posted, with an "edited" mark when the text is no longer the
// first one. It has to be shown: rewriting a line after somebody answered
// it, saying nothing, turns their answer into a reply to something that was
// never asked.
function Stamp({ comment }: { comment: Comment }) {
  return (
    <span>
      {formatDateTime(comment.created_at)}
      {comment.edited && ' · đã chỉnh sửa'}
    </span>
  )
}

function Header({ comment }: { comment: Comment }) {
  return (
    <Link
      to={`/users/${comment.user.id}`}
      className="flex items-center gap-2 text-sm font-medium hover:underline"
    >
      <UserAvatar user={comment.user} className="size-6 text-[10px]" />@
      {comment.user.username}
    </Link>
  )
}
