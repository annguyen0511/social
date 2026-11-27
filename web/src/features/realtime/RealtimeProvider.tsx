import { createContext, useContext, useEffect, useState, type ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'

const BASE = import.meta.env.VITE_API_URL ?? ''

type Realtime = {
  // Số lần feed được báo là có bài mới kể từ lần người dùng xem lại gần
  // nhất. Là một con số chứ không phải boolean để nút còn nói được "3 bài
  // mới" thay vì chỉ "có bài mới".
  //
  // How many times the feed has been told there is something new since the
  // reader last caught up. A count rather than a flag so the button can say
  // "3 new posts" instead of just "something is new".
  newPosts: number
  clearNewPosts: () => void
}

export const RealtimeContext = createContext<Realtime>({ newPosts: 0, clearNewPosts: () => {} })

export const useRealtime = () => useContext(RealtimeContext)

/**
 * Holds the one connection the server pushes down.
 *
 * One for the whole app, not one per page: a second EventSource is a second
 * held-open connection for no gain, and browsers only allow six per domain
 * over HTTP/1.1 — a few stray ones and ordinary requests start queueing
 * behind them.
 *
 * Messages carry nothing but their kind. What arrives is a nudge to go and
 * ask, never the data itself, so every read still goes through the endpoints
 * that already apply this reader's own block rules and visibility.
 *
 * Giữ kết nối duy nhất mà server đẩy dữ liệu xuống.
 *
 * Một cái cho cả ứng dụng, không phải mỗi trang một cái: thêm một
 * EventSource là thêm một kết nối giữ mở mà chẳng được gì, mà trình duyệt
 * chỉ cho sáu kết nối mỗi tên miền trên HTTP/1.1 — lạc vài cái là các
 * request thường bắt đầu phải xếp hàng sau chúng.
 *
 * Tin nhắn không mang gì ngoài loại của nó. Thứ tới nơi là một cú huých bảo
 * đi hỏi, không bao giờ là dữ liệu, nên mọi lần đọc vẫn đi qua các endpoint
 * vốn đã áp luật chặn và luật hiển thị của chính người đọc.
 */
export function RealtimeProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient()
  const [newPosts, setNewPosts] = useState(0)

  useEffect(() => {
    // withCredentials để cookie phiên đi kèm. Cùng origin thì vốn đã gửi,
    // nhưng khi API nằm ở subdomain khác thì thiếu nó là stream nhận 401.
    //
    // withCredentials so the session cookie travels with it. Same-origin
    // sends it anyway, but with the API on another subdomain the stream
    // would get a 401 without this.
    const source = new EventSource(`${BASE}/v1/events`, { withCredentials: true })

    source.addEventListener('notification', () => {
      // Chỉ huỷ hiệu lực, không tự tải lại ngay: TanStack Query sẽ tải lại
      // những truy vấn đang được dùng trên màn hình và bỏ qua phần còn lại.
      //
      // Invalidate rather than refetch outright: TanStack Query reloads the
      // queries something on screen is actually using and leaves the rest.
      void queryClient.invalidateQueries({ queryKey: ['notifications'] })
    })

    source.addEventListener('feed', () => {
      // Cố tình KHÔNG huỷ hiệu lực feed. Chèn bài mới vào một danh sách
      // người ta đang cuộn sẽ đẩy nội dung trôi đi dưới ngón tay họ — thứ
      // đang đọc dở bỗng nhảy xuống. Đếm lại rồi để họ tự bấm khi sẵn sàng.
      //
      // Deliberately does NOT invalidate the feed. Splicing new posts into
      // a list somebody is scrolling shoves the content out from under
      // their finger — the thing they were half way through jumps down the
      // page. Count it instead and let them ask when they are ready.
      setNewPosts((n) => n + 1)
    })

    // Không cần xử lý onerror: EventSource tự kết nối lại. Chỉ khi server
    // trả lỗi rõ ràng, ví dụ 401, nó mới đóng hẳn — và lúc đó AppLayout đã
    // phát hiện phiên chết qua truy vấn của chính nó rồi.
    //
    // No onerror handling needed: EventSource reconnects on its own. It
    // only gives up on an outright refusal such as a 401 — and by then
    // AppLayout has already spotted the dead session through its own query.
    return () => source.close()
  }, [queryClient])

  return (
    <RealtimeContext.Provider value={{ newPosts, clearNewPosts: () => setNewPosts(0) }}>
      {children}
    </RealtimeContext.Provider>
  )
}
