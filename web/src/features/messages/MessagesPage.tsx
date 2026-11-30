import { useParams } from 'react-router-dom'
import { MessageCircle } from 'lucide-react'
import { cn } from 'cn'
import { ChatThread } from './ChatThread'
import { ConversationList } from './ConversationList'

/**
 * The inbox and the open chat, side by side.
 *
 * One page for both, with the chat chosen by the URL, so a conversation can
 * be linked to and survives a reload. On a narrow screen only one column
 * shows: the inbox at /messages, the chat at /messages/:id.
 *
 * data-fill asks the layout for exactly the height of the screen. The chat
 * scrolls inside its own box rather than the window, or the composer would
 * scroll away with the messages.
 *
 * Hộp thư và khung chat đang mở, đặt cạnh nhau.
 *
 * Một trang cho cả hai, cuộc nào đang mở do URL quyết định, nên một cuộc trò
 * chuyện có thể được dẫn link tới và vẫn còn sau khi tải lại. Màn hình hẹp chỉ
 * hiện một cột: hộp thư ở /messages, khung chat ở /messages/:id.
 *
 * data-fill xin layout đúng bằng chiều cao màn hình. Khung chat cuộn trong
 * hộp của chính nó chứ không cuộn cả cửa sổ, nếu không ô soạn tin sẽ trôi đi
 * cùng các tin nhắn.
 */
export function MessagesPage() {
  const params = useParams()
  const id = params.conversationID ? Number(params.conversationID) : undefined
  const open = id !== undefined && Number.isFinite(id)

  return (
    <main data-fill className="mx-auto flex min-h-0 w-full max-w-5xl flex-1 gap-4 p-4">
      <section
        className={cn(
          'min-h-0 w-full flex-col rounded-xl border border-border md:flex md:w-80 md:shrink-0',
          open ? 'hidden' : 'flex',
        )}
      >
        <ConversationList activeID={open ? id : undefined} />
      </section>

      <section
        className={cn(
          'min-h-0 min-w-0 flex-1 flex-col rounded-xl border border-border md:flex',
          open ? 'flex' : 'hidden',
        )}
      >
        {open ? (
          // key để đổi cuộc thì mọi state cục bộ — tin đang chờ, chữ đang gõ —
          // bắt đầu lại từ đầu, không mang sang cuộc khác.
          //
          // keyed so switching chats starts every piece of local state over —
          // pending sends, half-typed text — instead of carrying it across.
          <ChatThread key={id} conversationID={id} />
        ) : (
          <div className="grid flex-1 place-items-center p-6 text-center">
            <div>
              <MessageCircle className="mx-auto mb-3 size-12 text-muted-foreground" strokeWidth={1.25} />
              <p className="font-medium">Chọn một cuộc trò chuyện</p>
              <p className="text-sm text-muted-foreground">Hoặc mở trang cá nhân của ai đó để nhắn tin.</p>
            </div>
          </div>
        )}
      </section>
    </main>
  )
}
