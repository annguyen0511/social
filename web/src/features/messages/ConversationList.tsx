import { useState, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { useInfiniteQuery, useQuery } from '@tanstack/react-query'
import { MessageCircle, UsersRound } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from 'cn'
import { get } from '../../api/client'
import type { Conversation, Pagination, User } from '../../api/types'
import { formatDateTime } from '../../lib/format'
import { FALLBACK_POLL_MS } from '../notifications/useUnreadCount'
import { useRealtime } from '../realtime/RealtimeProvider'
import { UserAvatar } from '../users/UserAvatar'
import { conversationTitle } from './cache'
import { CreateGroupDialog } from './CreateGroupDialog'
import { GroupAvatar } from './GroupAvatar'
import { OnlineDot } from './OnlineDot'
import { PushButton } from './PushButton'

const PAGE_SIZE = 20

/**
 * The inbox, most recently active first.
 *
 * It is never edited locally. Every change to it — a message in, a message
 * out, a chat read in another tab — arrives as a nudge on the event stream,
 * and the provider invalidates this list on each one. Patching rows by hand
 * here as well would be a second copy of the server's ordering rules.
 *
 * Hộp thư, cuộc có hoạt động gần nhất lên trước.
 *
 * Nó không bao giờ bị sửa tại chỗ. Mọi thay đổi — tin tới, tin đi, một cuộc
 * được đọc ở tab khác — đều tới dưới dạng một cú huých trên luồng sự kiện, và
 * provider huỷ hiệu lực danh sách này mỗi lần như vậy. Tự vá từng dòng ở đây
 * nữa sẽ là bản sao thứ hai của luật sắp xếp trên server.
 */
/**
 * The inbox query, shared by the messages page and the quick-message box so
 * both read one cache entry and one request serves them.
 *
 * Query của hộp thư, dùng chung cho trang tin nhắn và khung nhắn nhanh để cả
 * hai đọc cùng một chỗ trong cache và một request phục vụ cả hai.
 */
export function useConversationList() {
  const { live } = useRealtime()
  return useInfiniteQuery({
    queryKey: ['conversations', 'list'],
    queryFn: ({ pageParam, signal }) =>
      get<Pagination<Conversation>>(`/v1/conversations?page=${pageParam}&page_size=${PAGE_SIZE}`, signal),
    initialPageParam: 1,
    getNextPageParam: (last) => (last.page < last.total_pages ? last.page + 1 : undefined),
    // Chỉ tự hỏi khi luồng sự kiện không tới nơi; khi nó sống thì nó đã
    // huỷ hiệu lực danh sách này mỗi lần có thay đổi.
    // Only asks on its own when the stream is not getting through; when it
    // is live it already invalidates this list on every change.
    refetchInterval: live ? false : FALLBACK_POLL_MS,
  })
}

/**
 * `onSelect` turns each row into a button that hands back the id instead of
 * a link, and `compact` drops the page heading — both for the quick-message
 * box, which has its own heading and does not leave the page.
 *
 * `onSelect` biến mỗi dòng thành nút trả id về thay vì một link, còn
 * `compact` bỏ tiêu đề trang — cả hai cho khung nhắn nhanh, vốn có tiêu đề
 * riêng và không rời khỏi trang.
 */
export function ConversationList({
  activeID,
  onSelect,
  compact = false,
}: {
  activeID?: number
  onSelect?: (id: number) => void
  compact?: boolean
}) {
  const [creating, setCreating] = useState(false)
  const me = useQuery({
    queryKey: ['users', 'me'],
    queryFn: ({ signal }) => get<User>('/v1/users/me', signal),
  })

  const list = useConversationList()

  const items = list.data?.pages.flatMap((page) => page.items) ?? []

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      {!compact && (
        <>
          <div className="flex items-center justify-between gap-2 px-4 pt-4 pb-3">
            <h1 className="text-xl font-semibold">Tin nhắn</h1>
            <Button variant="outline" size="sm" onClick={() => setCreating(true)}>
              <UsersRound />
              Tạo nhóm
            </Button>
          </div>
          <div className="flex justify-end px-3 empty:hidden">
            <PushButton />
          </div>
          <CreateGroupDialog open={creating} onOpenChange={setCreating} />
        </>
      )}

      <div className="min-h-0 flex-1 overflow-y-auto px-2 pb-2">
        {list.isPending ? (
          <ul className="space-y-1">
            {[0, 1, 2, 3].map((n) => (
              <li key={n} className="flex items-center gap-3 p-2">
                <Skeleton className="size-11 rounded-full" />
                <div className="flex-1 space-y-2">
                  <Skeleton className="h-4 w-32" />
                  <Skeleton className="h-3 w-48" />
                </div>
              </li>
            ))}
          </ul>
        ) : list.isError ? (
          <p className="p-2 text-sm text-destructive">{list.error.message}</p>
        ) : items.length === 0 ? (
          <div className="p-6 text-center">
            <MessageCircle className="mx-auto mb-3 size-10 text-muted-foreground" strokeWidth={1.25} />
            <p className="font-medium">Chưa có cuộc trò chuyện nào</p>
            <p className="text-sm text-muted-foreground">
              Mở trang cá nhân của một người theo dõi bạn và bấm "Nhắn tin".
            </p>
          </div>
        ) : (
          <>
            <ul className="space-y-1">
              {items.map((c) => (
                <Row
                  key={c.id}
                  conversation={c}
                  active={c.id === activeID}
                  meID={me.data?.id}
                  onSelect={onSelect}
                />
              ))}
            </ul>

            {list.hasNextPage && (
              <div className="mt-2 flex justify-center">
                <Button
                  variant="ghost"
                  size="sm"
                  onClick={() => void list.fetchNextPage()}
                  disabled={list.isFetchingNextPage}
                >
                  {list.isFetchingNextPage ? 'Đang tải' : 'Xem thêm'}
                </Button>
              </div>
            )}
          </>
        )}
      </div>
    </div>
  )
}

function Row({
  conversation: c,
  active,
  meID,
  onSelect,
}: {
  conversation: Conversation
  active: boolean
  meID?: number
  onSelect?: (id: number) => void
}) {
  const unread = c.unread_count > 0
  const last = c.last_message

  // "Bạn: " trước tin của chính mình. Thiếu nó thì nhìn hộp thư không biết
  // ai đang chờ ai trả lời.
  //
  // "Bạn: " before your own message. Without it the inbox cannot say who is
  // waiting on whom for an answer.
  //
  // Trong nhóm, tin của người khác thì ghi tên họ trước, vì ở đó "người kia"
  // có tới mười chín người. Dòng hệ thống đã tự nói ai làm gì nên không thêm.
  //
  // In a group, someone else's message gets their first name in front,
  // since "the other person" there could be any of nineteen. A system line
  // already says who did what, so it gets nothing added.
  const who =
    !last || last.type === 'system'
      ? ''
      : last.sender && last.sender.id === meID
        ? 'Bạn: '
        : c.type === 'group'
          ? `${last.sender?.first_name ?? 'Ai đó'}: `
          : ''
  // Tin chỉ có ảnh thì không có chữ nào để trích.
  // A picture sent on its own has no text to quote.
  const preview = last ? `${who}${last.content || '📷 Ảnh'}` : 'Chưa có tin nhắn'

  const rowClass = cn(
    'flex w-full items-center gap-3 rounded-lg p-2 text-left transition-colors hover:bg-muted/60',
    active && 'bg-muted',
  )

  return (
    <li>
      <RowTarget id={c.id} active={active} onSelect={onSelect} className={rowClass}>
        {c.type === 'group' ? (
          <GroupAvatar className="size-11" />
        ) : c.peer ? (
          <span className="relative shrink-0">
            <UserAvatar user={c.peer} className="size-11" />
            {c.peer_online && <OnlineDot />}
          </span>
        ) : (
          <span className="grid size-11 shrink-0 place-items-center rounded-full bg-muted text-muted-foreground">
            ?
          </span>
        )}

        <div className="min-w-0 flex-1">
          <div className="flex items-baseline justify-between gap-2">
            <p className={cn('truncate text-sm', unread ? 'font-semibold' : 'font-medium')}>
              {conversationTitle(c)}
            </p>
            <time className="shrink-0 text-xs text-muted-foreground">{formatDateTime(c.activity_at)}</time>
          </div>
          <div className="flex items-center justify-between gap-2">
            <p className={cn('truncate text-sm', unread ? 'text-foreground' : 'text-muted-foreground')}>
              {preview}
            </p>
            {unread && (
              <span className="grid h-5 min-w-5 shrink-0 place-items-center rounded-full bg-primary px-1.5 text-[11px] font-semibold text-primary-foreground">
                {c.unread_count > 99 ? '99+' : c.unread_count}
              </span>
            )}
          </div>
        </div>
      </RowTarget>
    </li>
  )
}

// Một link tới trang tin nhắn, hoặc một nút khi nơi chứa tự lo việc mở.
// A link to the messages page, or a button when the container opens it itself.
function RowTarget({
  id,
  active,
  onSelect,
  className,
  children,
}: {
  id: number
  active: boolean
  onSelect?: (id: number) => void
  className: string
  children: ReactNode
}) {
  if (onSelect) {
    return (
      <button type="button" onClick={() => onSelect(id)} className={className}>
        {children}
      </button>
    )
  }
  return (
    <Link to={`/messages/${id}`} aria-current={active ? 'page' : undefined} className={className}>
      {children}
    </Link>
  )
}
