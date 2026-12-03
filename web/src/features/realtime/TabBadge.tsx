import { useEffect, useRef } from 'react'
import { useUnreadMessages } from '../messages/useUnreadMessages'
import { useUnreadCount } from '../notifications/useUnreadCount'

/**
 * Shows unread things on the browser tab itself, for when the page is not
 * the one being looked at: a red dot on the icon and "(n)" in front of the
 * title, the way Facebook does it.
 *
 * Messages and notifications count together — either is a reason to come
 * back. It renders nothing; it only writes to <head>.
 *
 * Hiện những thứ chưa đọc ngay trên tab trình duyệt, cho lúc trang không phải
 * trang đang được nhìn: chấm đỏ trên icon và "(n)" trước tiêu đề, như cách
 * Facebook làm.
 *
 * Tin nhắn và thông báo được cộng chung — cái nào cũng là lý do để quay lại.
 * Nó không vẽ gì; nó chỉ ghi vào <head>.
 */
export function TabBadge() {
  const messages = useUnreadMessages().data?.count ?? 0
  const notifications = useUnreadCount().data?.count ?? 0
  const count = messages + notifications

  // Tiêu đề và icon gốc, lấy một lần, để trả lại khi hết chưa đọc hoặc khi
  // đăng xuất.
  // The original title and icon, taken once, to put back when nothing is
  // unread any more or on signing out.
  const original = useRef<{ title: string; icon: string } | null>(null)

  useEffect(() => {
    const link = iconLink()
    original.current ??= { title: document.title, icon: link.href }
    const { title, icon } = original.current

    document.title = count > 0 ? `(${count > 99 ? '99+' : count}) ${title}` : title
    if (count === 0) {
      link.href = icon
      return
    }

    let cancelled = false
    void badged(icon).then((url) => {
      if (!cancelled && url) link.href = url
    })
    return () => {
      cancelled = true
    }
  }, [count])

  useEffect(
    () => () => {
      if (!original.current) return
      document.title = original.current.title
      iconLink().href = original.current.icon
    },
    [],
  )

  return null
}

function iconLink(): HTMLLinkElement {
  let link = document.querySelector<HTMLLinkElement>('link[rel="icon"]')
  if (!link) {
    link = document.createElement('link')
    link.rel = 'icon'
    document.head.appendChild(link)
  }
  return link
}

// Icon có chấm, vẽ một lần rồi giữ lại: số chưa đọc đổi liên tục, còn hình
// thì lúc nào cũng như nhau.
// The dotted icon, drawn once and kept: the count changes all the time, the
// picture never does.
let cached: Promise<string | null> | null = null

/**
 * Draws the site icon with a red dot in its top-right corner, as a data URL.
 * The dot has a white ring so it stays visible on both a light and a dark
 * tab strip.
 *
 * Vẽ icon của trang với một chấm đỏ ở góc trên bên phải, dưới dạng data URL.
 * Chấm có viền trắng để thấy rõ trên cả thanh tab sáng lẫn tối.
 */
function badged(src: string): Promise<string | null> {
  cached ??= new Promise((resolve) => {
    const img = new Image()
    img.onload = () => {
      const size = 64
      const canvas = document.createElement('canvas')
      canvas.width = canvas.height = size
      const ctx = canvas.getContext('2d')
      if (!ctx) return resolve(null)
      ctx.drawImage(img, 0, 0, size, size)

      const r = size * 0.22
      const cx = size - r - 2
      const cy = r + 2
      ctx.beginPath()
      ctx.arc(cx, cy, r + 3, 0, Math.PI * 2)
      ctx.fillStyle = '#ffffff'
      ctx.fill()
      ctx.beginPath()
      ctx.arc(cx, cy, r, 0, Math.PI * 2)
      ctx.fillStyle = '#f02849'
      ctx.fill()

      resolve(canvas.toDataURL('image/png'))
    }
    img.onerror = () => resolve(null)
    img.src = src
  })
  return cached
}
