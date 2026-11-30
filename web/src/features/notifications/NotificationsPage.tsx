import { useEffect } from 'react'
import { Link } from 'react-router-dom'
import { useInfiniteQuery, useMutation, useQueryClient } from '@tanstack/react-query'
import { Bell, Heart, MessageCircle, PencilLine, Repeat2, UserPlus } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { get, put } from '../../api/client'
import type { Notification, NotificationKind, Pagination } from '../../api/types'
import { formatDateTime } from '../../lib/format'
import { useRealtime } from '../realtime/RealtimeProvider'
import { UserAvatar } from '../users/UserAvatar'
import { FALLBACK_POLL_MS } from './useUnreadCount'
import { cn } from 'cn'

const PAGE_SIZE = 20

// Mỗi loại một động từ và một icon. Để trong một bảng tra chứ không rải ra
// thành chuỗi if: thêm loại mới là thêm một dòng ở đây, và TypeScript sẽ
// chỉ ngay nếu quên.
//
// A verb and an icon per kind, in one lookup table rather than scattered
// through a chain of ifs: a new kind is one line here, and TypeScript points
// at it if the line is missing.
const shapes: Record<NotificationKind, { icon: typeof Heart; verb: string }> = {
  follow: { icon: UserPlus, verb: 'đã theo dõi bạn' },
  like: { icon: Heart, verb: 'đã thích bài viết của bạn' },
  comment: { icon: MessageCircle, verb: 'đã bình luận bài viết của bạn' },
  reply: { icon: MessageCircle, verb: 'đã trả lời bình luận của bạn' },
  mention: { icon: MessageCircle, verb: 'đã nhắc đến bạn' },
  repost: { icon: Repeat2, verb: 'đã đăng lại bài viết của bạn' },
  new_post: { icon: PencilLine, verb: 'vừa đăng bài mới' },
  new_repost: { icon: Repeat2, verb: 'vừa đăng lại một bài' },
}

/**
 * Everything that happened to you, newest first.
 *
 * Opening the page marks the lot read. The alternative — marking each row as
 * it scrolls past — sounds more careful but leaves a bell that never quite
 * clears, and people learn to ignore a number that does not go away.
 *
 * Mọi chuyện đã xảy ra với bạn, mới nhất trước.
 *
 * Mở trang là đánh dấu đã đọc tất cả. Cách còn lại — đánh dấu từng dòng khi
 * nó cuộn qua — nghe có vẻ cẩn thận hơn nhưng để lại một cái chuông không
 * bao giờ sạch hẳn, mà người ta sẽ học cách lờ đi một con số không chịu mất.
 */
export function NotificationsPage() {
  const queryClient = useQueryClient()
  const { live } = useRealtime()

  const list = useInfiniteQuery({
    queryKey: ['notifications', 'list'],
    queryFn: ({ pageParam, signal }) =>
      get<Pagination<Notification>>(
        `/v1/notifications?page=${pageParam}&page_size=${PAGE_SIZE}`,
        signal,
      ),
    initialPageParam: 1,
    getNextPageParam: (last) =>
      last.page < last.total_pages ? last.page + 1 : undefined,
    // Khi luồng sự kiện không tới nơi, trang đang mở phải tự hỏi thì thông
    // báo mới mới hiện ra.
    // When the event stream is not getting through, the open page has to
    // ask on its own for new notifications to appear.
    refetchInterval: live ? false : FALLBACK_POLL_MS,
  })

  const markRead = useMutation({
    mutationFn: () => put('/v1/notifications/read'),
    onSuccess: () => queryClient.invalidateQueries({ queryKey: ['notifications', 'unread'] }),
  })

  // Chạy một lần khi trang mở. Không phụ thuộc vào dữ liệu đã tải: con số
  // trên chuông phải về 0 ngay cả khi danh sách còn đang tải hoặc tải hỏng —
  // người dùng đã nhìn vào đây rồi.
  //
  // Runs once when the page opens, and does not wait for the data. The bell
  // has to reach zero even if the list is still loading or failed to load —
  // the person has already looked.
  const run = markRead.mutate
  useEffect(() => {
    run()
  }, [run])

  const items = list.data?.pages.flatMap((page) => page.items) ?? []

  return (
    <main className="mx-auto w-full max-w-2xl p-4">
      <h1 className="mb-4 text-xl font-semibold">Thông báo</h1>

      {list.isPending ? (
        <ul className="space-y-2">
          {[0, 1, 2, 3].map((n) => (
            <li key={n} className="flex items-center gap-3 rounded-xl border border-border p-4">
              <Skeleton className="size-9 rounded-full" />
              <Skeleton className="h-4 flex-1" />
            </li>
          ))}
        </ul>
      ) : list.isError ? (
        <p className="text-destructive">{list.error.message}</p>
      ) : items.length === 0 ? (
        <div className="rounded-xl border border-dashed border-border p-10 text-center">
          <Bell className="mx-auto mb-3 size-10 text-muted-foreground" strokeWidth={1.25} />
          <p className="font-medium">Chưa có thông báo nào</p>
          <p className="text-sm text-muted-foreground">
            Khi ai đó theo dõi, thích hay bình luận bài của bạn, nó sẽ hiện ở đây.
          </p>
        </div>
      ) : (
        <>
          <ul className="space-y-2">
            {items.map((item) => (
              <Row key={item.id} item={item} />
            ))}
          </ul>

          {list.hasNextPage && (
            <div className="mt-4 flex justify-center">
              <Button
                variant="outline"
                onClick={() => void list.fetchNextPage()}
                disabled={list.isFetchingNextPage}
              >
                {list.isFetchingNextPage ? 'Đang tải' : 'Xem thêm'}
              </Button>
            </div>
          )}
        </>
      )}
    </main>
  )
}

function Row({ item }: { item: Notification }) {
  const { icon: Icon, verb } = shapes[item.kind]

  // Theo dõi thì dẫn tới trang của người đó; mọi loại còn lại dẫn tới bài.
  // Một thông báo không bấm vào đâu được là một thông báo chỉ gây khó chịu.
  //
  // A follow leads to that person's profile; everything else leads to the
  // post. A notification with nowhere to go is just an irritation.
  const to = item.post_id ? `/posts/${item.post_id}` : `/users/${item.actor.id}`

  // Phần chi tiết: trích bình luận nếu có, nếu không thì tiêu đề bài. Thiếu
  // nó thì mọi lượt thích đều đọc ra giống hệt nhau.
  //
  // The detail line: the comment if there is one, the post's title
  // otherwise. Without it every like reads exactly the same.
  const detail = item.comment_text || item.post_title

  return (
    <li>
      <Link
        to={to}
        className={cn(
          'flex items-start gap-3 rounded-xl border border-border p-4 transition-colors hover:bg-muted/50',
          // Chưa đọc được tô nền nhạt. Dùng nền chứ không dùng một chấm
          // tròn: nó cho biết đã đọc tới đâu mà không thêm thứ gì vào hàng.
          //
          // Unread rows are tinted. A background rather than a dot: it shows
          // how far you had read without adding anything to the row.
          !item.read_at && 'bg-muted/40',
        )}
      >
        <div className="relative shrink-0">
          <UserAvatar user={item.actor} className="size-9" />
          <span className="absolute -right-1 -bottom-1 grid size-5 place-items-center rounded-full bg-background">
            <Icon className="size-3.5" />
          </span>
        </div>

        <div className="min-w-0 flex-1">
          <p className="text-sm">
            <span className="font-semibold">@{item.actor.username}</span> {verb}
          </p>
          {detail && (
            <p className="mt-0.5 truncate text-sm text-muted-foreground">{detail}</p>
          )}
          <p className="mt-1 text-xs text-muted-foreground">{formatDateTime(item.created_at)}</p>
        </div>
      </Link>
    </li>
  )
}
