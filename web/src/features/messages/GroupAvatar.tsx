import { Users } from 'lucide-react'
import { cn } from 'cn'

// Nhóm không có ảnh riêng, nên dùng một biểu tượng chung để phân biệt với
// chat 1-1 ngay trong hộp thư.
//
// A group has no picture of its own, so a shared mark tells it apart from a
// direct chat at a glance in the inbox.
export function GroupAvatar({ className }: { className?: string }) {
  return (
    <span className={cn('grid shrink-0 place-items-center rounded-full bg-primary/15 text-primary', className)}>
      <Users className="size-1/2" />
    </span>
  )
}
