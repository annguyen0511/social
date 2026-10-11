import { useQuery } from '@tanstack/react-query'
import { get } from '../../api/client'

// Hỏi lại mỗi phút. Đây là cách giao hàng của giai đoạn một và nó cố tình
// không dùng hạ tầng gì: một request rỗng mỗi phút cho mỗi tab đang mở, chạm
// đúng vào một partial index chỉ chứa các dòng chưa đọc.
//
// SSE là bước tiếp theo đúng đắn, nhưng chỉ khi một phút thật sự thấy lâu —
// nó đổi lấy một goroutine và một kết nối HTTP giữ mãi cho mỗi người đang mở
// trang, mà cái giá đó chưa đáng trả.
//
// Asked again every minute. This is stage one of delivery and it deliberately
// uses no infrastructure: one empty request per minute per open tab, landing
// on a partial index that holds only unread rows.
//
// SSE is the right next step, but only once a minute actually feels slow —
// it trades a goroutine and a held-open HTTP connection per viewer, and that
// price is not worth paying yet.
const POLL_MS = 60_000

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
