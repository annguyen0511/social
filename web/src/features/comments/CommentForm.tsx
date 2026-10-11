import { useEffect, useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2, SendHorizontal } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { post } from '../../api/client'
import type { Comment } from '../../api/types'
import { MentionTextarea } from './MentionTextarea'

const MAX_LENGTH = 1000

/**
 * Writes a comment, or a reply when parentID is given.
 *
 * The response carries the new comment but not its author, so the list is
 * refetched rather than appended to. Appending would show a comment with a
 * blank name and a blank avatar until something else happened to reload it.
 *
 * Viết một bình luận, hoặc một trả lời khi có parentID.
 *
 * Response trả về bình luận mới nhưng không kèm tác giả, nên danh sách được
 * tải lại chứ không nối thêm tại chỗ. Nối thêm sẽ hiện một bình luận trống
 * tên và trống ảnh, cho tới khi có việc gì khác tình cờ nạp lại nó.
 */
export function CommentForm({
  postID,
  parentID,
  replyingTo,
  onDone,
}: {
  postID: number
  parentID?: number
  // Tên người được trả lời, dùng để điền sẵn @tên. Nó chỉ là chữ trong ô
  // nhập: server vẫn tự tra lại và vẫn từ chối nếu hai người không theo dõi
  // nhau, nên điền sẵn không phải là một đường vòng.
  //
  // Who is being replied to, used to prefill the @name. It is only text in
  // a box: the server still resolves it and still declines when the two do
  // not follow each other, so prefilling is not a way around the rule.
  replyingTo?: string
  onDone?: () => void
}) {
  const [content, setContent] = useState('')
  const queryClient = useQueryClient()

  useEffect(() => {
    if (replyingTo) setContent(`@${replyingTo} `)
  }, [replyingTo])

  const mutation = useMutation({
    mutationFn: () =>
      post<Comment>(`/v1/posts/${postID}/comment`, {
        content: content.trim(),
        ...(parentID ? { parent_id: parentID } : {}),
      }),
    onSuccess: () => {
      setContent('')
      queryClient.invalidateQueries({ queryKey: ['post', postID] })
      // The card in a list shows a comment count, which just moved.
      // Thẻ bài trong danh sách có hiện số bình luận, mà con số đó vừa đổi.
      queryClient.invalidateQueries({ queryKey: ['feed'] })
      queryClient.invalidateQueries({ queryKey: ['userPosts'] })
      onDone?.()
    },
  })

  const ready = content.trim().length > 0 && content.trim().length <= MAX_LENGTH

  return (
    <form
      className={parentID ? 'space-y-2' : 'mb-4 space-y-2'}
      onSubmit={(event) => {
        event.preventDefault()
        if (ready) mutation.mutate()
      }}
    >
      <MentionTextarea
        value={content}
        onChange={setContent}
        rows={parentID ? 2 : 3}
        maxLength={MAX_LENGTH}
        placeholder={parentID ? 'Viết trả lời…' : 'Viết bình luận…'}
        ariaLabel={parentID ? 'Viết trả lời' : 'Viết bình luận'}
        autoFocus={parentID !== undefined}
      />

      {mutation.isError && <p className="text-sm text-destructive">{mutation.error.message}</p>}

      <div className="flex items-center justify-between gap-4">
        <span className="text-xs text-muted-foreground">
          {content.length}/{MAX_LENGTH}
        </span>
        <Button type="submit" size="sm" disabled={!ready || mutation.isPending}>
          {mutation.isPending ? <Loader2 className="animate-spin" /> : <SendHorizontal />}
          {mutation.isPending ? 'Đang gửi' : 'Gửi'}
        </Button>
      </div>
    </form>
  )
}
