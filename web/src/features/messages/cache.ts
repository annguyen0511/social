import type { InfiniteData, QueryClient } from '@tanstack/react-query'
import { get } from '../../api/client'
import type { Message, MessagePage } from '../../api/types'

export const PAGE_SIZE = 30

// Lấy tối đa chừng này khi bắt kịp. Tụt lại nhiều hơn thì tải lại từ đầu cho
// gọn, thay vì gọi after nhiều lượt liền.
//
// The most fetched in one catch-up. Further behind than that, the thread is
// simply reloaded rather than walked forward call after call.
const CATCH_UP_LIMIT = 100

export const messagesKey = (conversationID: number) => ['messages', conversationID] as const

// Trang 0 là trang mới nhất, các trang sau lùi dần về quá khứ. Bên trong mỗi
// trang thì tin cũ trước mới sau, đúng như server trả về.
//
// Page 0 is the newest, each later page further back in time. Within a page
// messages run oldest first, exactly as the server sends them.
export type MessagePages = InfiniteData<MessagePage, number | undefined>

/** Tin cũ trước mới sau, qua mọi trang đã tải. / Oldest first, across every page loaded. */
export function flatten(data: { pages: MessagePage[] } | undefined): Message[] {
  if (!data) return []
  return data.pages
    .slice()
    .reverse()
    .flatMap((page) => page.items)
}

/**
 * Adds messages to the newest end of a thread, skipping any already there.
 *
 * The skip is what makes it safe to call from two directions at once: the
 * reply to your own send and the event stream's nudge about it both deliver
 * the same message, and whichever lands second must change nothing.
 *
 * Thêm tin vào đầu mới nhất của một luồng, bỏ qua tin đã có.
 *
 * Phép bỏ qua đó là thứ cho phép gọi từ hai phía cùng lúc: phản hồi cho chính
 * lần gửi của bạn và cú huých từ luồng sự kiện về nó đều mang tới cùng một
 * tin, và cái nào tới sau thì không được thay đổi gì.
 */
export function appendMessages(queryClient: QueryClient, conversationID: number, incoming: Message[]) {
  queryClient.setQueryData<MessagePages>(messagesKey(conversationID), (data) => {
    if (!data || incoming.length === 0) return data

    const seen = new Set(data.pages.flatMap((page) => page.items.map((m) => m.id)))
    const fresh = incoming.filter((m) => !seen.has(m.id))
    if (fresh.length === 0) return data

    const [newest, ...older] = data.pages
    return {
      ...data,
      pages: [{ ...newest, items: [...newest.items, ...fresh].sort((a, b) => a.id - b.id) }, ...older],
    }
  })
}

/**
 * Brings a cached thread up to date after the server says it moved.
 *
 * Asks only for what came after the newest message already held, rather
 * than invalidating the thread. A refetch would reload every page that had
 * been scrolled back through, and shift the oldest of them out from under
 * somebody reading history.
 *
 * A thread that is not cached is left alone: nobody is looking at it, and it
 * will load fresh when somebody does.
 *
 * Đưa một luồng trong cache về trạng thái mới nhất sau khi server báo nó vừa
 * đổi.
 *
 * Chỉ hỏi những gì tới sau tin mới nhất đang giữ, thay vì huỷ hiệu lực cả
 * luồng. Tải lại sẽ nạp lại mọi trang đã cuộn ngược qua, và đẩy những trang
 * cũ nhất trôi đi ngay dưới mắt người đang đọc lịch sử.
 *
 * Luồng chưa có trong cache thì để yên: không ai đang nhìn nó, và nó sẽ tải
 * mới khi có người mở.
 */
export async function catchUp(queryClient: QueryClient, conversationID: number) {
  const data = queryClient.getQueryData<MessagePages>(messagesKey(conversationID))
  if (!data) return

  const newest = data.pages[0]?.items.at(-1)
  if (!newest) {
    await queryClient.invalidateQueries({ queryKey: messagesKey(conversationID) })
    return
  }

  const page = await get<MessagePage>(
    `/v1/conversations/${conversationID}/messages?after=${newest.id}&limit=${CATCH_UP_LIMIT}`,
  )
  if (page.has_more) {
    await queryClient.invalidateQueries({ queryKey: messagesKey(conversationID) })
    return
  }
  appendMessages(queryClient, conversationID, page.items)
}

/**
 * An id for a message not yet sent, so a retry is recognised as the same one.
 *
 * Not crypto.randomUUID: that only exists in a secure context, and the app
 * is also opened over plain http on a LAN address while developing.
 * getRandomValues has no such restriction.
 *
 * Một id cho tin chưa gửi, để lần thử lại được nhận ra là cùng một tin.
 *
 * Không dùng crypto.randomUUID: hàm đó chỉ có trong secure context, mà lúc
 * phát triển ứng dụng còn được mở qua http thường bằng địa chỉ LAN.
 * getRandomValues thì không bị giới hạn đó.
 */
export function newClientID(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16))
  bytes[6] = (bytes[6] & 0x0f) | 0x40
  bytes[8] = (bytes[8] & 0x3f) | 0x80
  const hex = Array.from(bytes, (b) => b.toString(16).padStart(2, '0')).join('')
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`
}

/** Tên hiển thị của cuộc trò chuyện. / What a conversation is called on screen. */
export function conversationTitle(c: { type: string; name: string; peer: { first_name: string; last_name: string } | null }) {
  if (c.type === 'group') return c.name || 'Nhóm'
  return c.peer ? `${c.peer.first_name} ${c.peer.last_name}` : 'Người dùng đã bị xóa'
}

/**
 * Puts a fresher copy of one message into a cached thread, wherever it sits.
 *
 * Used for reactions, which can change on a message far back in the history,
 * where catchUp — which only asks for what came after the newest — never
 * looks.
 *
 * Đặt bản mới hơn của một tin vào luồng trong cache, dù nó nằm ở đâu.
 *
 * Dùng cho reaction, thứ có thể đổi trên một tin nằm sâu trong lịch sử, nơi
 * mà catchUp — vốn chỉ hỏi những gì tới sau tin mới nhất — không bao giờ nhìn
 * tới.
 */
export function replaceMessage(queryClient: QueryClient, conversationID: number, message: Message) {
  queryClient.setQueryData<MessagePages>(messagesKey(conversationID), (data) => {
    if (!data) return data
    return {
      ...data,
      pages: data.pages.map((page) => ({
        ...page,
        items: page.items.map((m) => (m.id === message.id ? message : m)),
      })),
    }
  })
}

/** Lấy lại một tin sau khi reaction của nó đổi. / Refetches one message after its reactions changed. */
export async function refreshMessage(queryClient: QueryClient, conversationID: number, messageID: number) {
  if (!queryClient.getQueryData(messagesKey(conversationID))) return
  const message = await get<Message>(`/v1/conversations/${conversationID}/messages/${messageID}`)
  replaceMessage(queryClient, conversationID, message)
}

export const membersKey = (conversationID: number) => ['conversations', conversationID, 'members'] as const
