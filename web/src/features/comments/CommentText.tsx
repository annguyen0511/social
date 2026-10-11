import { Link } from 'react-router-dom'
import type { MentionedUser } from '../../api/types'
import { splitMentions } from './mentions'

/**
 * A comment body with its mentions turned into links.
 *
 * The text is rendered exactly as written. Only the names the server
 * resolved become links, which is why the mentions list travels with every
 * comment: without it this would have to guess, and a guess here invents a
 * link to someone who was never in the conversation.
 *
 * Nội dung bình luận với những lần nhắc tên đã thành đường dẫn.
 *
 * Chữ được hiển thị đúng như đã viết. Chỉ những cái tên server tra ra mới
 * thành đường dẫn, và đó là lý do danh sách mentions đi kèm mọi bình luận:
 * thiếu nó thì chỗ này phải đoán, mà đoán ở đây là bịa ra một đường dẫn tới
 * người chưa từng có mặt trong cuộc trò chuyện.
 */
export function CommentText({
  content,
  mentions,
}: {
  content: string
  mentions: MentionedUser[]
}) {
  const pieces = splitMentions(content, mentions)

  return (
    <p className="mt-2 whitespace-pre-wrap text-foreground/80">
      {pieces.map((piece, index) =>
        piece.mention ? (
          <Link
            key={index}
            to={`/users/${piece.mention.id}`}
            className="font-medium text-foreground hover:underline"
          >
            {piece.text}
          </Link>
        ) : (
          <span key={index}>{piece.text}</span>
        ),
      )}
    </p>
  )
}
