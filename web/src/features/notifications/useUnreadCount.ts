import { useQuery } from '@tanstack/react-query'
import { get } from '../../api/client'

// Lưới đỡ, không phải cách giao hàng chính. Thứ đẩy con số này đi là luồng
// SSE trong RealtimeProvider; vòng hỏi lại ở đây chỉ bắt những trường hợp
// luồng đó chết âm thầm — proxy cắt kết nối, máy ngủ rồi thức dậy, một lỗi
// mà EventSource không coi là lỗi.
//
// Năm phút chứ không phải một. Một phút là con số của thời polling là cách
// duy nhất; giữ nguyên nó thì coi như chẳng bỏ đi được gì.
//
// A safety net, not the delivery mechanism. What moves this number now is
// the SSE stream in RealtimeProvider; the interval here only catches the
// cases where that stream dies quietly — a proxy dropping the connection, a
// laptop waking from sleep, a failure EventSource does not treat as one.
//
// Five minutes rather than one. One minute was the figure from when polling
// was the only way; keeping it would mean nothing had actually been saved.
const POLL_MS = 5 * 60_000

export function useUnreadCount() {
  return useQuery({
    queryKey: ['notifications', 'unread'],
    queryFn: ({ signal }) => get<{ count: number }>('/v1/notifications/unread-count', signal),
    refetchInterval: POLL_MS,
    // Tab nền thôi hỏi. Một người mở mười tab rồi bỏ đó không nên thành mười
    // lần gọi mỗi phút cho một cái chuông không ai nhìn.
    //
    // A background tab stops asking. Somebody with ten tabs left open should
    // not become ten calls a minute for a bell nobody is looking at.
    refetchIntervalInBackground: false,
    // Chưa đăng nhập thì endpoint trả 401; đừng thử lại mãi.
    // Signed out, the endpoint answers 401; do not keep retrying it.
    retry: false,
  })
}
