import { cn } from 'cn'

// Chấm xanh ở góc avatar khi người đó đang mở trang. Viền cùng màu nền để nó
// tách khỏi ảnh, như mọi ứng dụng chat vẫn làm.
//
// The green dot on an avatar's corner while that person has the site open.
// Ringed in the background colour so it stands apart from the picture, the
// way every chat app draws it.
export function OnlineDot({ className }: { className?: string }) {
  return (
    <span
      aria-label="Đang hoạt động"
      className={cn('absolute right-0 bottom-0 size-3 rounded-full bg-emerald-500 ring-2 ring-background', className)}
    />
  )
}
