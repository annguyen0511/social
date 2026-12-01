import { useState } from 'react'
import { EmojiPicker } from 'frimousse'
import { Plus, SmilePlus } from 'lucide-react'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { cn } from 'cn'
import { QUICK_REACTIONS } from '../../api/types'

const RECENT_KEY = 'reactions.recent'

// Hàng nhanh luôn đủ sáu ô: emoji dùng gần đây trước, phần còn lại lấp bằng
// bộ mặc định. Đọc hỏng — tab ẩn danh, bị chặn lưu trữ — thì cứ dùng mặc định.
//
// The quick row always has six: recent ones first, topped up from the
// defaults. A failed read — a private window, storage blocked — just falls
// back to the defaults.
function quickRow(): string[] {
  let recent: string[] = []
  try {
    recent = JSON.parse(localStorage.getItem(RECENT_KEY) ?? '[]')
  } catch {
    recent = []
  }
  return [...new Set([...recent, ...QUICK_REACTIONS])].slice(0, QUICK_REACTIONS.length)
}

function remember(emoji: string) {
  try {
    const recent = [emoji, ...quickRow().filter((e) => e !== emoji)]
    localStorage.setItem(RECENT_KEY, JSON.stringify(recent.slice(0, QUICK_REACTIONS.length)))
  } catch {
    // Không lưu được thì lần sau hàng nhanh vẫn là bộ mặc định.
    // If it cannot be saved, the quick row is the defaults next time.
  }
}

/**
 * The reaction button beside a message: six quick emoji, and a full picker
 * behind the "+" for everything else.
 *
 * The full picker draws the reader's own system emoji, so a reaction looks
 * the way every other emoji on their device does. Its data — names, keywords
 * in Vietnamese, categories — is fetched once from a CDN the first time it
 * opens, and then kept by the browser.
 *
 * Nút reaction cạnh một tin nhắn: sáu emoji nhanh, và một bảng chọn đầy đủ
 * sau nút "+" cho mọi thứ còn lại.
 *
 * Bảng chọn đầy đủ vẽ bằng emoji của chính hệ điều hành người xem, nên một
 * reaction trông y như mọi emoji khác trên máy họ. Dữ liệu của nó — tên, từ
 * khoá tiếng Việt, danh mục — được tải một lần từ CDN ở lần mở đầu tiên, rồi
 * trình duyệt giữ lại.
 */
export function ReactionPicker({
  myEmoji,
  align,
  onPick,
}: {
  myEmoji?: string
  align: 'start' | 'end'
  onPick: (emoji: string) => void
}) {
  const [open, setOpen] = useState(false)
  const [full, setFull] = useState(false)

  const pick = (emoji: string) => {
    remember(emoji)
    onPick(emoji)
    setOpen(false)
  }

  return (
    <Popover
      open={open}
      onOpenChange={(next) => {
        setOpen(next)
        if (!next) setFull(false)
      }}
    >
      {/* Chỉ hiện khi rê chuột hay focus, để khung chat không thành một hàng
          nút. Màn hình cảm ứng không có hover nên ở đó nó luôn hiện, chỉ mờ.

          Only on hover or focus, so the chat is not a column of buttons. A
          touch screen has no hover, so there it always shows, only faded. */}
      <PopoverTrigger asChild>
        <button
          type="button"
          aria-label="Thả cảm xúc"
          className={cn(
            'grid size-7 shrink-0 place-items-center rounded-full text-muted-foreground transition-opacity hover:bg-muted',
            'opacity-0 group-hover/bubble:opacity-100 focus-visible:opacity-100 data-[state=open]:opacity-100',
            '[@media(hover:none)]:opacity-50',
          )}
        >
          <SmilePlus className="size-4" />
        </button>
      </PopoverTrigger>

      <PopoverContent align={align} side="top" className={cn(full ? 'w-auto p-0' : 'w-auto rounded-full px-1.5 py-1')}>
        {full ? (
          <EmojiPicker.Root
            locale="vi"
            columns={8}
            onEmojiSelect={({ emoji }) => pick(emoji)}
            className="isolate flex h-80 w-fit flex-col"
          >
            <EmojiPicker.Search
              placeholder="Tìm emoji"
              className="z-10 mx-2 mt-2 appearance-none rounded-md bg-muted px-2.5 py-1.5 text-sm outline-none"
              autoFocus
            />
            <EmojiPicker.Viewport className="relative flex-1 outline-none">
              <EmojiPicker.Loading className="absolute inset-0 grid place-items-center text-sm text-muted-foreground">
                Đang tải emoji
              </EmojiPicker.Loading>
              <EmojiPicker.Empty className="absolute inset-0 grid place-items-center text-sm text-muted-foreground">
                Không tìm thấy emoji
              </EmojiPicker.Empty>
              <EmojiPicker.List
                className="pb-1.5 select-none"
                components={{
                  CategoryHeader: ({ category, ...props }) => (
                    <div {...props} className="bg-popover px-3 pt-3 pb-1.5 text-xs font-medium text-muted-foreground">
                      {category.label}
                    </div>
                  ),
                  Row: ({ children, ...props }) => (
                    <div {...props} className="scroll-my-1.5 px-1.5">
                      {children}
                    </div>
                  ),
                  Emoji: ({ emoji, ...props }) => (
                    <button
                      {...props}
                      className={cn(
                        'grid size-8 place-items-center rounded-md text-xl',
                        emoji.isActive && 'bg-muted',
                      )}
                    >
                      {emoji.emoji}
                    </button>
                  ),
                }}
              />
            </EmojiPicker.Viewport>
            <div className="flex items-center justify-end border-t border-border px-2 py-1.5">
              <EmojiPicker.SkinToneSelector
                aria-label="Đổi màu da"
                className="grid size-7 place-items-center rounded-md text-base hover:bg-muted"
              />
            </div>
          </EmojiPicker.Root>
        ) : (
          <div className="flex items-center gap-0.5">
            {quickRow().map((emoji) => (
              <button
                key={emoji}
                type="button"
                onClick={() => pick(emoji)}
                aria-label={emoji}
                aria-pressed={myEmoji === emoji}
                className={cn(
                  'grid size-9 place-items-center rounded-full text-2xl transition-transform hover:scale-125',
                  myEmoji === emoji && 'bg-muted',
                )}
              >
                {emoji}
              </button>
            ))}
            <button
              type="button"
              onClick={() => setFull(true)}
              aria-label="Thêm emoji"
              className="grid size-9 place-items-center rounded-full text-muted-foreground hover:bg-muted"
            >
              <Plus className="size-5" />
            </button>
          </div>
        )}
      </PopoverContent>
    </Popover>
  )
}
