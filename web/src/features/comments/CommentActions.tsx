import { useState } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Ellipsis, Loader2, Pencil, Trash } from 'lucide-react'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import {
  DropdownMenu,
  DropdownMenuContent,
  DropdownMenuItem,
  DropdownMenuTrigger,
} from '@/components/ui/dropdown-menu'
import { del } from '../../api/client'
import type { Comment } from '../../api/types'

/**
 * The "..." menu on a comment you wrote: edit, or delete.
 *
 * Deleting a top-level comment takes its replies with it, including other
 * people's, so the warning says which case this is rather than one wording
 * for both. A dialog that over-warns gets dismissed without reading, and
 * then the one time it mattered goes unread too.
 *
 * Menu "..." trên bình luận do chính bạn viết: sửa, hoặc xoá.
 *
 * Xoá một bình luận gốc sẽ kéo theo các trả lời của nó, kể cả của người
 * khác, nên lời cảnh báo nói rõ đang ở trường hợp nào chứ không dùng chung
 * một câu cho cả hai. Một hộp thoại cảnh báo quá tay sẽ bị bấm qua mà không
 * đọc, rồi lần thật sự quan trọng cũng không ai đọc nốt.
 */
export function CommentActions({
  comment,
  postID,
  onEdit,
  onDeleted,
}: {
  comment: Comment
  postID: number
  onEdit: () => void
  onDeleted?: () => void
}) {
  const [confirming, setConfirming] = useState(false)
  const queryClient = useQueryClient()

  const remove = useMutation({
    mutationFn: () => del<null>(`/v1/posts/${postID}/comments/${comment.id}`),
    onSuccess: () => {
      queryClient.invalidateQueries({ queryKey: ['post', postID] })
      // Luồng trả lời đang mở đọc từ cache riêng, không làm mới thì trả lời
      // vừa xoá vẫn nằm đó.
      // An open thread reads from a cache of its own; left alone, the reply
      // just deleted would still be sitting in it.
      queryClient.invalidateQueries({ queryKey: ['replies', postID] })
      // Số bình luận trên thẻ bài vừa đổi, và nó đếm cả trả lời — nên xoá
      // một luồng có thể làm con số tụt đi vài đơn vị chứ không phải một.
      //
      // The comment count on the card just moved, and it counts replies —
      // so deleting a thread can drop it by several rather than by one.
      queryClient.invalidateQueries({ queryKey: ['feed'] })
      queryClient.invalidateQueries({ queryKey: ['userPosts'] })
      onDeleted?.()
    },
  })

  const hasReplies = comment.reply_count > 0

  return (
    <>
      <DropdownMenu>
        <DropdownMenuTrigger asChild>
          <Button type="button" variant="ghost" size="icon-sm" aria-label="Tuỳ chọn bình luận">
            <Ellipsis />
          </Button>
        </DropdownMenuTrigger>
        <DropdownMenuContent align="end">
          <DropdownMenuItem onSelect={onEdit}>
            <Pencil />
            Sửa
          </DropdownMenuItem>
          <DropdownMenuItem variant="destructive" onSelect={() => setConfirming(true)}>
            <Trash />
            Xoá
          </DropdownMenuItem>
        </DropdownMenuContent>
      </DropdownMenu>

      <AlertDialog open={confirming} onOpenChange={setConfirming}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Xoá bình luận này?</AlertDialogTitle>
            <AlertDialogDescription>
              {hasReplies
                ? `Bình luận này và cả ${comment.reply_count} trả lời bên dưới sẽ bị xoá vĩnh viễn, kể cả trả lời của người khác. Không hoàn tác được.`
                : 'Bình luận sẽ bị xoá vĩnh viễn. Không hoàn tác được.'}
            </AlertDialogDescription>
          </AlertDialogHeader>

          {remove.isError && <p className="text-sm text-destructive">{remove.error.message}</p>}

          <AlertDialogFooter>
            <AlertDialogCancel disabled={remove.isPending}>Huỷ</AlertDialogCancel>
            <Button
              type="button"
              variant="destructive"
              disabled={remove.isPending}
              onClick={() => remove.mutate()}
            >
              {remove.isPending && <Loader2 className="animate-spin" />}
              {remove.isPending ? 'Đang xoá' : 'Xoá'}
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
