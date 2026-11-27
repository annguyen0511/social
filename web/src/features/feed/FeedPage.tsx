import { useQueryClient } from '@tanstack/react-query'
import { ArrowUp } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { NewPostButton } from '../posts/NewPostButton'
import { PostList } from '../posts/PostList'
import { useRealtime } from '../realtime/RealtimeProvider'

/**
 * The feed: the reader's own posts plus everyone they follow.
 *
 * The paging, the skeleton and the empty state all live in PostList, which a
 * profile uses too. Only the URL and the cache key differ.
 *
 * Bảng tin: bài của chính người dùng cộng với bài của những người họ theo dõi.
 *
 * Phần phân trang, khung chờ và trạng thái rỗng đều nằm trong PostList, thứ mà
 * trang cá nhân cũng dùng. Chỉ khác URL và key cache.
 */
export function FeedPage() {
  const { newPosts, clearNewPosts } = useRealtime()
  const queryClient = useQueryClient()

  // Bài mới không tự chen vào danh sách. Server đã báo là có, nhưng việc
  // nạp lại do người đọc quyết: chèn thẳng vào đầu một danh sách đang cuộn
  // sẽ đẩy đoạn họ đang đọc dở trôi xuống.
  //
  // New posts do not insert themselves. The server has said there are some,
  // but reloading is the reader's call: splicing them onto the top of a
  // list being scrolled shoves whatever they were reading down the page.
  const catchUp = () => {
    clearNewPosts()
    void queryClient.invalidateQueries({ queryKey: ['feed'] })
    window.scrollTo({ top: 0, behavior: 'smooth' })
  }

  return (
    <main className="mx-auto max-w-2xl p-6">
      <div className="mb-6 flex items-center justify-between gap-4">
        <h1 className="text-xl font-semibold">Bảng tin</h1>
        <NewPostButton />
      </div>

      {newPosts > 0 && (
        <div className="mb-4 flex justify-center">
          <Button variant="outline" size="sm" onClick={catchUp}>
            <ArrowUp />
            {newPosts === 1 ? 'Có bài mới' : `${newPosts} bài mới`}
          </Button>
        </div>
      )}

      <PostList
        queryKey={['feed']}
        path="/v1/users/feed"
        empty="Chưa có bài nào. Dùng ô tìm kiếm ở trên để theo dõi vài người, hoặc bấm Tạo để viết bài đầu tiên."
      />
    </main>
  )
}
