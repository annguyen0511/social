import { BrowserRouter, Navigate, Route, Routes } from 'react-router-dom'
import { MessagesPage } from './features/messages/MessagesPage'
import { NotificationsPage } from './features/notifications/NotificationsPage'
import { ConfirmPage } from './features/auth/ConfirmPage'
import { ForgotPasswordPage } from './features/auth/ForgotPasswordPage'
import { ResetPasswordPage } from './features/auth/ResetPasswordPage'
import { LoginPage } from './features/auth/LoginPage'
import { RegisterPage } from './features/auth/RegisterPage'
import { FeedPage } from './features/feed/FeedPage'
import { AppLayout } from './features/layout/AppLayout'
import { PostDetailPage } from './features/posts/PostDetailPage'
import { ProfilePage } from './features/users/ProfilePage'

export function App() {
  return (
    <BrowserRouter>
      <Routes>
        {/* Các trang cần đăng nhập dùng chung một khung: thanh header mount
            một lần và sống qua các lần chuyển trang.

            The signed-in pages share one frame: the header mounts once and
            survives navigation between them. */}
        <Route element={<AppLayout />}>
          <Route path="/" element={<FeedPage />} />
          <Route path="/users/:userID" element={<ProfilePage />} />
          <Route path="/posts/:postID" element={<PostDetailPage />} />
          <Route path="/notifications" element={<NotificationsPage />} />
          <Route path="/messages" element={<MessagesPage />} />
          <Route path="/messages/:conversationID" element={<MessagesPage />} />
        </Route>
        <Route path="/login" element={<LoginPage />} />
        <Route path="/register" element={<RegisterPage />} />
        {/* Phải khớp với FRONTEND_URL của API: {FRONTEND_URL}/confirm/{token} */}
        <Route path="/forgot-password" element={<ForgotPasswordPage />} />
        <Route path="/reset/:token" element={<ResetPasswordPage />} />

        <Route path="/confirm/:token" element={<ConfirmPage />} />
        <Route path="*" element={<Navigate to="/" replace />} />
      </Routes>
    </BrowserRouter>
  )
}
