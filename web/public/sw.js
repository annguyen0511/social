// Service worker for push notifications. It is the one piece of the app that
// runs with no tab open, which is the only time a push is sent: the server
// skips anyone it can see connected.
//
// Service worker cho thông báo đẩy. Đây là phần duy nhất của ứng dụng chạy
// được khi không có tab nào mở, và đó cũng là lúc duy nhất push được gửi:
// server bỏ qua bất kỳ ai nó thấy đang kết nối.

self.addEventListener('push', (event) => {
  let data = {}
  try {
    data = event.data ? event.data.json() : {}
  } catch {
    data = { title: 'Tin nhắn mới', body: event.data ? event.data.text() : '' }
  }

  // tag gộp các thông báo của cùng một cuộc trò chuyện thành một, thay vì
  // xếp chồng hai mươi cái khi ai đó nhắn liền hai mươi câu. renotify để cái
  // mới vẫn rung/kêu thay vì lặng lẽ thay cái cũ.
  //
  // tag folds one conversation's notifications into one rather than stacking
  // twenty when someone sends twenty lines. renotify makes the new one still
  // alert instead of silently replacing the old.
  event.waitUntil(
    self.registration.showNotification(data.title || 'Tin nhắn mới', {
      body: data.body || '',
      tag: data.tag,
      renotify: Boolean(data.tag),
      icon: '/logo.png',
      badge: '/favicon.png',
      data: { url: data.url || '/messages' },
    }),
  )
})

// Bấm vào thông báo: dùng lại một tab đang mở của trang nếu có, nếu không thì
// mở tab mới, rồi đưa tới đúng cuộc trò chuyện.
//
// Clicking a notification reuses an open tab of the site if there is one,
// opens a new one otherwise, and takes it to the right conversation.
self.addEventListener('notificationclick', (event) => {
  event.notification.close()
  const url = new URL(event.notification.data?.url || '/messages', self.location.origin).href

  event.waitUntil(
    self.clients.matchAll({ type: 'window', includeUncontrolled: true }).then((windows) => {
      for (const client of windows) {
        if (new URL(client.url).origin === self.location.origin && 'focus' in client) {
          return client.focus().then((focused) => (focused && 'navigate' in focused ? focused.navigate(url) : null))
        }
      }
      return self.clients.openWindow(url)
    }),
  )
})
