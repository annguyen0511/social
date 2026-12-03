import { EmojiPicker } from 'frimousse'
import { cn } from 'cn'

/**
 * The full emoji picker, shared by reactions and the message composer: a
 * search box, every emoji by category, and a skin-tone switch.
 *
 * It draws the reader's own system emoji, so a picked one looks the way
 * every other emoji on their device does. Its data — names, keywords in
 * Vietnamese, categories — is fetched once from a CDN the first time it
 * opens, and then kept by the browser.
 *
 * Bảng chọn emoji đầy đủ, dùng chung cho reaction và ô soạn tin: ô tìm kiếm,
 * mọi emoji theo danh mục, và nút đổi màu da.
 *
 * Nó vẽ bằng emoji của chính hệ điều hành người xem, nên emoji được chọn trông
 * y như mọi emoji khác trên máy họ. Dữ liệu của nó — tên, từ khoá tiếng Việt,
 * danh mục — được tải một lần từ CDN ở lần mở đầu tiên, rồi trình duyệt giữ
 * lại.
 */
export function EmojiGrid({ onPick, autoFocus = true }: { onPick: (emoji: string) => void; autoFocus?: boolean }) {
  return (
    <EmojiPicker.Root
      locale="vi"
      columns={8}
      onEmojiSelect={({ emoji }) => onPick(emoji)}
      className="isolate flex h-80 w-fit flex-col"
    >
      <EmojiPicker.Search
        placeholder="Tìm emoji"
        className="z-10 mx-2 mt-2 appearance-none rounded-md bg-muted px-2.5 py-1.5 text-sm outline-none"
        autoFocus={autoFocus}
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
                className={cn('grid size-8 place-items-center rounded-md text-xl', emoji.isActive && 'bg-muted')}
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
  )
}
