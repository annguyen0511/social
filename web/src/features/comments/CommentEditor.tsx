import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { patch } from '../../api/client'
import type { Comment } from '../../api/types'
import { MentionTextarea } from './MentionTextarea'

const MAX_LENGTH = 1000

/**
 * Editing a comment in place, where it already sits.
 *
 * In place rather than in a dialog: a comment is usually a line or two, and
 * what it is replying to is the context you need while rewriting it. Lifting
 * it into a modal would hide exactly that.
 *
 * Sửa một bình luận ngay tại chỗ của nó.
 *
 * Tại chỗ chứ không phải trong hộp thoại: một bình luận thường chỉ một hai
 * dòng, mà thứ nó đang trả lời chính là ngữ cảnh cần có lúc viết lại. Nhấc
 * nó lên một modal sẽ che đi đúng thứ đó.
 */
export function CommentEditor({
  comment,
  postID,
  onDone,
}: {
  comment: Comment
  postID: number
  onDone: () => void
}) {
  const [content, setContent] = useState(comment.content)
  const queryClient = useQueryClient()

  const save = useMutation({
    mutationFn: () =>
      patch<Comment>(`/v1/posts/${postID}/comments/${comment.id}`, {
        content: content.trim(),
      }),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['post', postID] })
      // Luồng trả lời có thể đang mở và giữ bản cũ của chính bình luận này.
      // A thread may be open and holding the old copy of this very comment.
      queryClient.invalidateQueries({ queryKey: ['replies', postID] })
      onDone()
    },
  })

  const trimmed = content.trim()
  const ready = trimmed.length > 0 && trimmed.length <= MAX_LENGTH && trimmed !== comment.content

  return (
    <form
      className="mt-2 space-y-2"
      onSubmit={(event) => {
        event.preventDefault()
        if (ready) save.mutate()
      }}
    >
      <MentionTextarea
        value={content}
        onChange={setContent}
        rows={2}
        maxLength={MAX_LENGTH}
        ariaLabel="Sửa bình luận"
        autoFocus
      />

      {save.isError && <p className="text-sm text-destructive">{save.error.message}</p>}

      <div className="flex items-center gap-2">
        <Button type="submit" size="sm" disabled={!ready || save.isPending}>
          {save.isPending && <Loader2 className="animate-spin" />}
          {save.isPending ? 'Đang lưu' : 'Lưu'}
        </Button>
        <Button
          type="button"
          size="sm"
          variant="ghost"
          disabled={save.isPending}
          onClick={onDone}
        >
          Huỷ
        </Button>
      </div>
    </form>
  )
}
