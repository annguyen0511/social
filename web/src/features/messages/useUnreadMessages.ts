import { useQuery } from '@tanstack/react-query'
import { get } from '../../api/client'
import { FALLBACK_POLL_MS } from '../notifications/useUnreadCount'
import { pollEvery, useRealtime } from '../realtime/RealtimeProvider'

// Cùng lý do và cùng nhịp với useUnreadCount: SSE là đường chính, vòng hỏi
// năm phút chỉ đỡ những lúc luồng đó chết âm thầm, và nhanh lên khi luồng
// không tới nơi.
//
// Same reasoning and pace as useUnreadCount: SSE is the real path, the
// five-minute poll only catches the times that stream dies quietly, and it
// speeds up when the stream is not getting through.
const POLL_MS = 5 * 60_000

export function useUnreadMessages() {
  const { live } = useRealtime()
  return useQuery({
    queryKey: ['conversations', 'unread'],
    queryFn: ({ signal }) => get<{ count: number }>('/v1/conversations/unread-count', signal),
    refetchInterval: pollEvery(live, POLL_MS, FALLBACK_POLL_MS),
    refetchIntervalInBackground: false,
    retry: false,
  })
}
