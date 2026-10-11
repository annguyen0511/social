import { useRef, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Textarea } from '@/components/ui/textarea'
import { get } from '../../api/client'
import type { MentionedUser } from '../../api/types'
import { UserAvatar } from '../users/UserAvatar'
import { applyMention, mentionAtCaret } from './mentions'
import { cn } from 'cn'

/**
 * A comment box that offers names after an @.
 *
 * The list only ever holds people who follow each other with the author —
 * that rule lives on the server, and this box simply shows what it returns.
 * Nothing stops someone typing a name by hand; it just stays plain text when
 * the server declines to resolve it.
 *
 * The suggestion list is driven by the caret, not by the text: people edit
 * in the middle of a sentence, and a box that suggested names for whatever
 * @word appeared first would fight them the whole way.
 *
 * Ô bình luận có gợi ý tên sau dấu @.
 *
 * Danh sách chỉ chứa những người theo dõi lẫn nhau với tác giả — luật đó nằm
 * ở server, còn ô này chỉ hiển thị thứ server trả về. Không có gì ngăn người
 * dùng gõ tay một cái tên; nó chỉ đơn giản là vẫn ở dạng chữ thường khi
 * server không chịu tra ra ai.
 *
 * Danh sách gợi ý chạy theo con trỏ chứ không theo nội dung: người ta sửa ở
 * giữa câu, mà một ô cứ gợi ý theo cái @từ xuất hiện đầu tiên sẽ chống lại
 * họ suốt.
 */
export function MentionTextarea({
  value,
  onChange,
  rows = 3,
  maxLength,
  placeholder,
  ariaLabel,
  autoFocus,
}: {
  value: string
  onChange: (next: string) => void
  rows?: number
  maxLength?: number
  placeholder?: string
  ariaLabel?: string
  autoFocus?: boolean
}) {
  const ref = useRef<HTMLTextAreaElement>(null)
  const [token, setToken] = useState<{ query: string; from: number } | null>(null)
  const [highlight, setHighlight] = useState(0)

  const suggestions = useQuery({
    queryKey: ['mentionable', token?.query ?? ''],
    queryFn: ({ signal }) =>
      get<MentionedUser[]>(
        `/v1/users/mentionable?q=${encodeURIComponent(token?.query ?? '')}`,
        signal,
      ),
    enabled: token !== null,
    // Danh sách bạn bè đổi theo ngày chứ không theo giây. Giữ lại giúp gõ
    // lùi một ký tự không bắn thêm một request nữa.
    //
    // Who follows you back changes by the day, not the second. Keeping it
    // means deleting one character does not fire another request.
    staleTime: 60_000,
  })

  const people = token ? (suggestions.data ?? []) : []

  const sync = (next: string, caret: number) => {
    onChange(next)
    const found = mentionAtCaret(next, caret)
    setToken(found)
    setHighlight(0)
  }

  const choose = (person: MentionedUser) => {
    const box = ref.current
    if (!box || !token) return
    const { value: next, caret } = applyMention(value, box.selectionStart, token.from, person.username)
    onChange(next)
    setToken(null)

    // Đặt lại con trỏ sau khi React vẽ xong giá trị mới. Gọi ngay bây giờ
    // thì trình duyệt sẽ đẩy con trỏ về cuối ô khi value thay đổi.
    //
    // The caret is restored after React has painted the new value. Doing it
    // now would see the browser move it to the end of the box when value
    // changes underneath.
    requestAnimationFrame(() => {
      box.focus()
      box.setSelectionRange(caret, caret)
    })
  }

  return (
    <div className="relative">
      <Textarea
        ref={ref}
        value={value}
        rows={rows}
        maxLength={maxLength}
        placeholder={placeholder}
        aria-label={ariaLabel}
        autoFocus={autoFocus}
        onChange={(event) => sync(event.target.value, event.target.selectionStart)}
        // Di chuyển con trỏ bằng phím mũi tên hay bằng chuột cũng đổi cái
        // @từ đang được gõ, chứ không chỉ việc nhập chữ.
        //
        // Moving the caret with the arrows or the mouse changes which @word
        // is being typed just as much as typing does.
        onKeyUp={(event) => {
          if (people.length > 0) return
          sync(event.currentTarget.value, event.currentTarget.selectionStart)
        }}
        onClick={(event) => sync(event.currentTarget.value, event.currentTarget.selectionStart)}
        onBlur={() => {
          // Chậm một nhịp, nếu không thì blur sẽ gỡ danh sách trước khi cú
          // bấm chuột lên một dòng kịp chạy.
          //
          // One beat late, or the blur tears the list down before the click
          // on one of its rows has a chance to run.
          window.setTimeout(() => setToken(null), 120)
        }}
        onKeyDown={(event) => {
          if (people.length === 0) return
          if (event.key === 'ArrowDown') {
            event.preventDefault()
            setHighlight((at) => (at + 1) % people.length)
          } else if (event.key === 'ArrowUp') {
            event.preventDefault()
            setHighlight((at) => (at - 1 + people.length) % people.length)
          } else if (event.key === 'Enter' || event.key === 'Tab') {
            event.preventDefault()
            choose(people[highlight])
          } else if (event.key === 'Escape') {
            setToken(null)
          }
        }}
      />

      {people.length > 0 && (
        <ul className="absolute z-20 mt-1 max-h-56 w-full overflow-y-auto rounded-lg border border-border bg-popover p-1 shadow-md">
          {people.map((person, index) => (
            <li key={person.id}>
              <button
                type="button"
                // onMouseDown chứ không phải onClick: onClick chạy sau blur,
                // mà blur thì đã gỡ danh sách này đi rồi.
                //
                // onMouseDown rather than onClick: onClick runs after blur,
                // and blur has already taken this list away.
                onMouseDown={(event) => {
                  event.preventDefault()
                  choose(person)
                }}
                onMouseEnter={() => setHighlight(index)}
                className={cn(
                  'flex w-full items-center gap-2 rounded-md px-2 py-1.5 text-left text-sm',
                  index === highlight && 'bg-muted',
                )}
              >
                <UserAvatar
                  user={{
                    first_name: person.first_name ?? '',
                    last_name: person.last_name ?? '',
                    avatar_url: person.avatar_url ?? '',
                  }}
                  className="size-6 text-[10px]"
                />
                <span className="font-medium">@{person.username}</span>
                <span className="truncate text-muted-foreground">
                  {person.first_name} {person.last_name}
                </span>
              </button>
            </li>
          ))}
        </ul>
      )}
    </div>
  )
}
