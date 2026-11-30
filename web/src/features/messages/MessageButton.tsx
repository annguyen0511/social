import { useNavigate } from 'react-router-dom'
import { useMutation } from '@tanstack/react-query'
import { Loader2, MessageCircle } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { HttpError, post } from '../../api/client'
import type { Conversation } from '../../api/types'

/**
 * "Nhắn tin" on somebody's profile: opens the chat with them, starting it if
 * there is none.
 *
 * The button is drawn whether or not the two follow each other. The profile
 * only knows whether you follow them, not whether they follow you back, so
 * hiding it would mean guessing — and the server's refusal says exactly what
 * is missing.
 *
 * "Nhắn tin" trên trang cá nhân của ai đó: mở chat với họ, tạo mới nếu chưa
 * có.
 *
 * Nút được vẽ bất kể hai người có theo dõi nhau hay không. Trang cá nhân chỉ
 * biết bạn có theo dõi họ không, chứ không biết họ có theo dõi lại không, nên
 * giấu nút đi là phải đoán — mà lời từ chối của server nói đúng thứ còn thiếu.
 */
export function MessageButton({ userID }: { userID: number }) {
  const navigate = useNavigate()

  const open = useMutation({
    mutationFn: () => post<Conversation>('/v1/conversations/direct', { user_id: userID }),
    onSuccess: (conversation) => navigate(`/messages/${conversation.id}`),
  })

  return (
    <div className="flex flex-col gap-1">
      <Button type="button" variant="outline" size="sm" onClick={() => open.mutate()} disabled={open.isPending}>
        {open.isPending ? <Loader2 className="animate-spin" /> : <MessageCircle />}
        Nhắn tin
      </Button>
      {open.isError && (
        <p className="text-xs text-destructive">
          {open.error instanceof HttpError && open.error.status === 403
            ? 'Hai bạn cần theo dõi nhau để nhắn tin.'
            : open.error.message}
        </p>
      )}
    </div>
  )
}
