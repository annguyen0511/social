import { useState } from 'react'
import { useLocation, useNavigate } from 'react-router-dom'
import { ChevronDown, Maximize2, MessageCircle } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { UserAvatar } from '../users/UserAvatar'
import { ChatThread } from './ChatThread'
import { ConversationList, useConversationList } from './ConversationList'
import { GroupAvatar } from './GroupAvatar'
import { useUnreadMessages } from './useUnreadMessages'

/**
 * The quick-message box in the bottom-right corner: chat without leaving the
 * page being read.
 *
 * Closed it is a pill with the latest faces and the unread count. Open it is
 * a small inbox; picking a chat shows it in place. The expand button carries
 * whatever is open over to the full messages page.
 *
 * It lives in the layout, so what is open survives moving between pages. It
 * hides itself on the messages page, where the same chat would be on screen
 * twice, and on narrow screens, where there is no corner to spare.
 *
 * Khung nhắn nhanh ở góc phải dưới: nhắn tin mà không phải rời trang đang
 * đọc.
 *
 * Lúc đóng nó là một viên thuốc với vài gương mặt gần nhất và số chưa đọc. Lúc
 * mở nó là một hộp thư nhỏ; chọn một cuộc thì cuộc đó hiện ngay tại chỗ. Nút
 * mở rộng đưa thứ đang mở sang trang tin nhắn đầy đủ.
 *
 * Nó nằm trong layout, nên thứ đang mở vẫn còn khi chuyển trang. Nó tự ẩn ở
 * trang tin nhắn, nơi cùng một cuộc sẽ hiện hai lần, và trên màn hình hẹp,
 * nơi không còn góc nào để dành.
 */
export function MessageDock() {
  const { pathname } = useLocation()
  const navigate = useNavigate()
  const [open, setOpen] = useState(false)
  const [chatID, setChatID] = useState<number>()

  if (pathname.startsWith('/messages')) return null

  const expand = () => {
    setOpen(false)
    navigate(chatID ? `/messages/${chatID}` : '/messages')
  }

  const controls = (
    <>
      <Button variant="ghost" size="icon-sm" onClick={expand} aria-label="Mở trang tin nhắn" title="Mở trang tin nhắn">
        <Maximize2 />
      </Button>
      <Button variant="ghost" size="icon-sm" onClick={() => setOpen(false)} aria-label="Thu nhỏ" title="Thu nhỏ">
        <ChevronDown />
      </Button>
    </>
  )

  return (
    <div className="fixed right-4 bottom-4 z-40 hidden md:block">
      {open ? (
        <section
          aria-label="Tin nhắn"
          className="flex h-[min(560px,calc(100dvh-2rem))] w-[360px] flex-col overflow-hidden rounded-2xl border border-border bg-background shadow-2xl"
        >
          {chatID !== undefined ? (
            // key để đổi cuộc thì chữ đang gõ và tin đang chờ không mang sang
            // cuộc khác.
            // keyed so half-typed text and pending sends do not carry over to
            // another chat.
            <ChatThread
              key={chatID}
              conversationID={chatID}
              onBack={() => setChatID(undefined)}
              actions={controls}
            />
          ) : (
            <>
              <div className="flex items-center gap-2 border-b border-border px-4 py-3">
                <h2 className="text-base font-semibold">Tin nhắn</h2>
                <div className="ml-auto flex items-center gap-1">{controls}</div>
              </div>
              <ConversationList compact onSelect={setChatID} />
            </>
          )}
        </section>
      ) : (
        <Pill onOpen={() => setOpen(true)} />
      )}
    </div>
  )
}

function Pill({ onOpen }: { onOpen: () => void }) {
  const unread = useUnreadMessages().data?.count ?? 0
  const list = useConversationList()
  const recent = (list.data?.pages[0]?.items ?? []).slice(0, 3)

  return (
    <button
      type="button"
      onClick={onOpen}
      className="flex h-14 min-w-56 items-center gap-3 rounded-full border border-border bg-background px-5 shadow-xl transition-colors hover:bg-muted"
    >
      <span className="relative">
        <MessageCircle className="size-6" />
        {unread > 0 && (
          <span className="absolute -top-1.5 -right-2 grid h-4 min-w-4 place-items-center rounded-full bg-destructive px-1 text-[10px] font-semibold text-white">
            {unread > 99 ? '99+' : unread}
          </span>
        )}
      </span>
      <span className="font-semibold">Tin nhắn</span>

      {/* Vài gương mặt của những cuộc gần nhất, chồng lên nhau.
          A few faces from the latest chats, overlapping. */}
      <span className="ml-auto flex -space-x-2">
        {recent.map((c) =>
          c.type === 'group' ? (
            <GroupAvatar key={c.id} className="size-7 ring-2 ring-background" />
          ) : c.peer ? (
            <UserAvatar key={c.id} user={c.peer} className="size-7 text-[10px] ring-2 ring-background" />
          ) : null,
        )}
      </span>
    </button>
  )
}
