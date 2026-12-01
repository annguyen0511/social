import { useEffect, useState } from 'react'
import { BellOff, BellRing, Loader2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { enablePush, isSubscribed, pushSupported, serverKey } from './push'

/**
 * "Bật thông báo" in the inbox header: offered only where it can work — a
 * browser with push, a server with keys — and gone once it is on.
 *
 * "Bật thông báo" ở đầu hộp thư: chỉ hiện ở nơi nó chạy được — trình duyệt
 * có push, server có khoá — và biến mất khi đã bật.
 */
export function PushButton() {
  const [state, setState] = useState<'hidden' | 'off' | 'busy' | 'denied'>('hidden')
  const [error, setError] = useState<string>()

  useEffect(() => {
    let cancelled = false
    void (async () => {
      if (!pushSupported()) return
      const [key, subscribed] = await Promise.all([serverKey().catch(() => ''), isSubscribed()])
      if (cancelled || !key || subscribed) return
      setState(Notification.permission === 'denied' ? 'denied' : 'off')
    })()
    return () => {
      cancelled = true
    }
  }, [])

  if (state === 'hidden') return null

  // Quyền đã bị từ chối thì trang không xin lại được nữa; chỉ người dùng tự
  // mở lại trong cài đặt của trình duyệt.
  //
  // Once permission is denied the page cannot ask again; only the person can
  // reopen it in the browser's settings.
  if (state === 'denied') {
    return (
      <span className="flex items-center gap-1 text-xs text-muted-foreground" title="Mở lại quyền thông báo trong cài đặt trình duyệt">
        <BellOff className="size-3.5" />
        Thông báo đang bị chặn
      </span>
    )
  }

  return (
    <div className="flex flex-col items-end">
      <Button
        variant="ghost"
        size="sm"
        disabled={state === 'busy'}
        onClick={async () => {
          setState('busy')
          setError(undefined)
          try {
            await enablePush()
            setState('hidden')
          } catch (e) {
            setError(e instanceof Error ? e.message : 'Không bật được thông báo.')
            setState(Notification.permission === 'denied' ? 'denied' : 'off')
          }
        }}
      >
        {state === 'busy' ? <Loader2 className="animate-spin" /> : <BellRing />}
        Bật thông báo
      </Button>
      {error && <span className="text-xs text-destructive">{error}</span>}
    </div>
  )
}
