import { del, get, post } from '../../api/client'

/**
 * Push notifications: the browser side.
 *
 * The browser makes a subscription with the server's public key and hands it
 * to the server, which from then on can wake this browser up when a message
 * arrives while no tab is open. The service worker in public/sw.js shows it.
 *
 * Thông báo đẩy: phần của trình duyệt.
 *
 * Trình duyệt tạo một đăng ký bằng khoá công khai của server rồi đưa cho
 * server, và từ đó server có thể đánh thức trình duyệt này khi có tin nhắn
 * tới lúc không tab nào đang mở. Service worker trong public/sw.js hiện nó
 * lên.
 */

export const pushSupported = () =>
  'serviceWorker' in navigator && 'PushManager' in window && 'Notification' in window

// Khoá VAPID ở dạng base64url, còn pushManager.subscribe cần mảng byte.
// The VAPID key comes as base64url; pushManager.subscribe wants bytes.
function keyBytes(base64url: string): Uint8Array<ArrayBuffer> {
  const padded = (base64url + '='.repeat((4 - (base64url.length % 4)) % 4)).replace(/-/g, '+').replace(/_/g, '/')
  const raw = atob(padded)
  const bytes = new Uint8Array(new ArrayBuffer(raw.length))
  for (let i = 0; i < raw.length; i++) bytes[i] = raw.charCodeAt(i)
  return bytes
}

export async function serverKey(): Promise<string> {
  const { public_key } = await get<{ public_key: string }>('/v1/push/public-key')
  return public_key
}

async function currentSubscription(): Promise<PushSubscription | null> {
  if (!pushSupported()) return null
  const registration = await navigator.serviceWorker.getRegistration()
  return (await registration?.pushManager.getSubscription()) ?? null
}

export async function isSubscribed(): Promise<boolean> {
  return (await currentSubscription()) !== null
}

/**
 * Asks for permission, subscribes, and tells the server. Must be called from
 * a click: browsers refuse a permission prompt that nobody asked for.
 *
 * Xin quyền, đăng ký, rồi báo cho server. Phải gọi từ một cú bấm: trình duyệt
 * từ chối hộp xin quyền mà không ai yêu cầu.
 */
export async function enablePush(): Promise<void> {
  const key = await serverKey()
  if (!key) throw new Error('Server chưa bật thông báo đẩy.')

  const permission = await Notification.requestPermission()
  if (permission !== 'granted') throw new Error('Bạn chưa cho phép trình duyệt hiện thông báo.')

  const registration = await navigator.serviceWorker.register('/sw.js')
  await navigator.serviceWorker.ready
  const subscription =
    (await registration.pushManager.getSubscription()) ??
    (await registration.pushManager.subscribe({ userVisibleOnly: true, applicationServerKey: keyBytes(key) }))

  await post('/v1/push/subscriptions', subscription.toJSON())
}

/**
 * Re-sends an existing subscription, so it belongs to whoever is signed in
 * now. Run once per page load; does nothing if push was never switched on.
 *
 * Gửi lại đăng ký sẵn có, để nó thuộc về người đang đăng nhập lúc này. Chạy
 * một lần mỗi lần tải trang; không làm gì nếu chưa từng bật push.
 */
export async function syncPush(): Promise<void> {
  if (!pushSupported() || Notification.permission !== 'granted') return
  const subscription = await currentSubscription()
  if (subscription) await post('/v1/push/subscriptions', subscription.toJSON())
}

/**
 * Stops push for this browser, before signing out: the next person to sign
 * in here must not receive the previous one's messages. Best effort — a
 * failure must not stop the sign-out itself.
 *
 * Tắt push cho trình duyệt này, trước khi đăng xuất: người đăng nhập kế tiếp
 * ở đây không được nhận tin nhắn của người trước. Cố gắng hết mức — hỏng thì
 * cũng không được chặn việc đăng xuất.
 */
export async function disablePush(): Promise<void> {
  try {
    const subscription = await currentSubscription()
    if (!subscription) return
    await del(`/v1/push/subscriptions?endpoint=${encodeURIComponent(subscription.endpoint)}`).catch(() => {})
    await subscription.unsubscribe()
  } catch {
    // Bỏ qua: đăng xuất vẫn phải tiếp tục.
    // Ignored: signing out has to carry on.
  }
}
