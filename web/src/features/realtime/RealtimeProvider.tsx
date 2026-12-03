import { createContext, useContext, useEffect, useRef, useState, type ReactNode } from 'react'
import { useQueryClient } from '@tanstack/react-query'
import type { User } from '../../api/types'
import { catchUp, refreshMessage } from '../messages/cache'
import { chimeFor, unlockChime } from './chime'

const BASE = import.meta.env.VITE_API_URL ?? ''

// Server gửi ping mỗi 25 giây. Quá 40 giây không nghe thấy gì — kể cả ping —
// thì luồng coi như không tới nơi, dù EventSource vẫn báo là đang mở.
//
// The server pings every 25 seconds. Forty seconds without hearing anything,
// ping included, and the stream counts as not getting through, whatever
// EventSource says about being open.
const STALL_MS = 40_000

/**
 * How often to ask, depending on whether the stream is getting through.
 *
 * Live, the stream is what moves things and asking is only a safety net, so
 * the slow figure is used. Not live, asking is the only way anything moves,
 * so the fast one is.
 *
 * Hỏi lại bao lâu một lần, tuỳ luồng sự kiện có đang tới nơi không.
 *
 * Khi luồng sống, chính nó làm mọi thứ chuyển động và việc hỏi chỉ là lưới
 * đỡ, nên dùng con số chậm. Khi không, hỏi là cách duy nhất để có gì đó đổi,
 * nên dùng con số nhanh.
 */
export const pollEvery = (live: boolean, slow: number, fast: number) => (live ? slow : fast)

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

  // Luồng sự kiện có thật sự đang tới nơi không. false cho tới khi nghe
  // được sự kiện đầu tiên, và lại về false khi im quá STALL_MS.
  //
  // Whether the event stream is actually getting through. false until the
  // first event is heard, and false again after STALL_MS of silence.
  live: boolean

  // Ai đang gõ trong từng cuộc trò chuyện, theo id cuộc trò chuyện. Mỗi người
  // tự biến mất sau TYPING_MS nếu không gõ tiếp.
  //
  // Who is typing in each conversation, keyed by conversation id. Each one
  // drops out after TYPING_MS unless they keep typing.
  typing: Record<number, number[]>
}

// Client gửi "đang gõ" tối đa mỗi 3 giây khi còn gõ; 5 giây không nghe gì
// thì coi như đã ngừng.
//
// A client sends "typing" at most every 3 seconds while it keeps typing; 5
// seconds without hearing it means they stopped.
const TYPING_MS = 5_000

export const RealtimeContext = createContext<Realtime>({
  typing: {},
  newPosts: 0,
  clearNewPosts: () => {},
  live: false,
})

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
  const [live, setLive] = useState(false)
  const stall = useRef<ReturnType<typeof setTimeout>>(undefined)
  const [typing, setTyping] = useState<Record<number, number[]>>({})
  const typingTimers = useRef(new Map<string, ReturnType<typeof setTimeout>>())

  useEffect(() => {
    // Mọi sự kiện, ping cũng vậy, là bằng chứng luồng đang tới nơi. onopen
    // thì không: nó bắn khi có header, mà Quick Tunnel của Cloudflare chuyển
    // header đi rồi giữ phần thân lại mãi.
    //
    // Every event, a ping included, is proof the stream is arriving. onopen
    // is not: it fires on the headers, and a Cloudflare quick tunnel passes
    // those on and then holds the body back for good.
    const heard = () => {
      setLive(true)
      clearTimeout(stall.current)
      stall.current = setTimeout(() => setLive(false), STALL_MS)
    }

    // withCredentials để cookie phiên đi kèm. Cùng origin thì vốn đã gửi,
    // nhưng khi API nằm ở subdomain khác thì thiếu nó là stream nhận 401.
    //
    // withCredentials so the session cookie travels with it. Same-origin
    // sends it anyway, but with the API on another subdomain the stream
    // would get a 401 without this.
    const source = new EventSource(`${BASE}/v1/events`, { withCredentials: true })

    // "ready" tới mỗi lần luồng được mở — lần đầu, và mỗi lần EventSource tự
    // kết nối lại sau khi rớt mạng hay máy ngủ dậy. Từ lần thứ hai trở đi,
    // những gì xảy ra trong lúc đứt đã bị lỡ: server không giữ sự kiện cho
    // người đang mất kết nối. Nên phải tự đi lấy lại, bằng đúng những con trỏ
    // đã có sẵn.
    //
    // "ready" arrives every time the stream opens — the first time, and each
    // time EventSource reconnects after a dropped network or a laptop waking
    // up. From the second on, whatever happened during the gap was missed:
    // the server keeps no events for someone who is not connected. So it has
    // to be fetched again, with the cursors already at hand.
    let opened = false
    source.addEventListener('ready', () => {
      heard()
      if (opened) {
        void queryClient.invalidateQueries({ queryKey: ['conversations'] })
        void queryClient.invalidateQueries({ queryKey: ['notifications'] })
        for (const [key] of queryClient.getQueriesData({ queryKey: ['messages'] })) {
          const id = key[1]
          if (typeof id === 'number') catchUp(queryClient, id).catch(() => {})
        }
      }
      opened = true
    })
    source.addEventListener('ping', heard)

    source.addEventListener('read', () => {
      heard()
      // Vị trí đã đọc của ai đó vừa đổi: số chưa đọc của mình, và dấu "đã
      // xem" mà danh sách thành viên vẽ ra, đều nằm dưới ['conversations'].
      //
      // Someone's read position moved: one's own unread counts and the "seen"
      // marks drawn from the member list both live under ['conversations'].
      void queryClient.invalidateQueries({ queryKey: ['conversations'] })
    })

    source.addEventListener('typing', (event) => {
      heard()
      const { conversation_id: c, user_id: u } = JSON.parse(event.data) as {
        conversation_id: number
        user_id: number
      }
      setTyping((all) => (all[c]?.includes(u) ? all : { ...all, [c]: [...(all[c] ?? []), u] }))

      const key = `${c}:${u}`
      clearTimeout(typingTimers.current.get(key))
      typingTimers.current.set(
        key,
        setTimeout(() => {
          typingTimers.current.delete(key)
          setTyping((all) => ({ ...all, [c]: (all[c] ?? []).filter((x) => x !== u) }))
        }, TYPING_MS),
      )
    })

    source.addEventListener('notification', () => {
      heard()
      // Chỉ huỷ hiệu lực, không tự tải lại ngay: TanStack Query sẽ tải lại
      // những truy vấn đang được dùng trên màn hình và bỏ qua phần còn lại.
      //
      // Invalidate rather than refetch outright: TanStack Query reloads the
      // queries something on screen is actually using and leaves the rest.
      void queryClient.invalidateQueries({ queryKey: ['notifications'] })
    })

    source.addEventListener('feed', () => {
      heard()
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

    source.addEventListener('message', (event) => {
      heard()
      // Hộp thư, huy hiệu và phần đầu khung chat đều nằm dưới
      // ['conversations'], nên một lần huỷ hiệu lực là đủ cho cả ba. Riêng
      // luồng tin thì chỉ lấy phần mới — xem catchUp.
      //
      // The inbox, the badge and the chat header all live under
      // ['conversations'], so one invalidation covers the three. The thread
      // itself only fetches what is new — see catchUp.
      void queryClient.invalidateQueries({ queryKey: ['conversations'] })

      const { conversation_id, message_id, user_id } = JSON.parse(event.data) as {
        conversation_id?: number
        message_id?: number
        user_id?: number
      }

      // Tin của một người khác — không phải của mình từ tab khác, không phải
      // dòng hệ thống — thì kêu "ting" nếu bạn đang ở chỗ khác. chimeFor tự
      // lo chuyện nhiều tab và tab nào đang được nhìn.
      //
      // Someone else's message — not one's own from another tab, not a
      // system line — chimes if you are elsewhere. chimeFor sorts out the
      // several-tabs case and which tab is being looked at.
      const me = queryClient.getQueryData<User>(['users', 'me'])
      if (message_id && user_id && me && user_id !== me.id) chimeFor(message_id)

      if (conversation_id) {
        // Có tin mới thì thôi hiện "đang gõ": thường chính người đó vừa gửi.
        // Nếu họ vẫn gõ tiếp, cú huých kế tiếp sẽ hiện lại trong vài giây.
        //
        // A new message ends "typing": usually that person just sent it. If
        // they carry on typing, the next nudge brings it back in seconds.
        setTyping((all) => (all[conversation_id]?.length ? { ...all, [conversation_id]: [] } : all))

        // Hỏng thì thôi: lần huých sau, hoặc lần tải lại khi quay về tab,
        // sẽ bù vào.
        // A failure is let go: the next nudge, or the refetch on returning
        // to the tab, makes up for it.
        catchUp(queryClient, conversation_id).catch(() => {})
      }
    })

    source.addEventListener('reaction', (event) => {
      heard()
      // Không đụng tới hộp thư: một reaction không đổi thứ tự hay số chưa
      // đọc. Chỉ đúng một bong bóng cần vẽ lại.
      //
      // The inbox is left alone: a reaction changes neither its order nor
      // the unread counts. Exactly one bubble needs redrawing.
      const { conversation_id, message_id } = JSON.parse(event.data) as {
        conversation_id?: number
        message_id?: number
      }
      if (conversation_id && message_id) {
        refreshMessage(queryClient, conversation_id, message_id).catch(() => {})
      }
    })

    // Không cần xử lý onerror: EventSource tự kết nối lại. Chỉ khi server
    // trả lỗi rõ ràng, ví dụ 401, nó mới đóng hẳn — và lúc đó AppLayout đã
    // phát hiện phiên chết qua truy vấn của chính nó rồi.
    //
    // No onerror handling needed: EventSource reconnects on its own. It
    // only gives up on an outright refusal such as a 401 — and by then
    // AppLayout has already spotted the dead session through its own query.
    const lockChime = unlockChime()
    const timers = typingTimers.current
    return () => {
      lockChime()
      source.close()
      clearTimeout(stall.current)
      timers.forEach(clearTimeout)
      timers.clear()
    }
  }, [queryClient])

  return (
    <RealtimeContext.Provider value={{ newPosts, clearNewPosts: () => setNewPosts(0), live, typing }}>
      {children}
    </RealtimeContext.Provider>
  )
}
