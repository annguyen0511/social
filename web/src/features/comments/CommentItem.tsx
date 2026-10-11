import { useState } from 'react'
import { Link } from 'react-router-dom'
import { useQuery } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { get } from '../../api/client'
import type { Comment } from '../../api/types'
import { formatDateTime } from '../../lib/format'
import { UserAvatar } from '../users/UserAvatar'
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
export function CommentItem({ comment, postID }: { comment: Comment; postID: number }) {
  const [replying, setReplying] = useState(false)
  const [expanded, setExpanded] = useState(false)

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

  return (
    <li className="rounded-xl border border-border p-4">
      <Header comment={comment} />
      <CommentText content={comment.content} mentions={comment.mentions} />

      <div className="mt-2 flex items-center gap-3 text-xs text-muted-foreground">
        <span>{formatDateTime(comment.created_at)}</span>
        <button
          type="button"
          onClick={() => setReplying((open) => !open)}
          className="font-medium hover:text-foreground"
        >
          {replying ? 'Huỷ' : 'Trả lời'}
        </button>
      </div>

      {replying && (
        <div className="mt-3">
          <CommentForm
            postID={postID}
            parentID={comment.id}
            replyingTo={comment.user.username}
            onDone={() => {
              setReplying(false)
              // Luồng đang mở thì phải nạp lại, nếu không câu vừa gửi sẽ
              // không nằm trong danh sách đã tải trước đó.
              //
              // An open thread has to be refetched, or the reply just sent
              // is missing from the list that was loaded before it.
              if (expanded) void all.refetch()
            }}
          />
        </div>
      )}

      {replies.length > 0 && (
        <ul className="mt-3 space-y-3 border-l border-border pl-4">
          {replies.map((reply) => (
            <li key={reply.id}>
              <Header comment={reply} />
              <CommentText content={reply.content} mentions={reply.mentions} />
              <p className="mt-2 text-xs text-muted-foreground">
                {formatDateTime(reply.created_at)}
              </p>
            </li>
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
