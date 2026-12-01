import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Check, Search, X } from 'lucide-react'
import { Input } from '@/components/ui/input'
import { cn } from 'cn'
import { get } from '../../api/client'
import type { MentionedUser } from '../../api/types'
import { useDebounced } from '../../hooks/useDebounced'
import { UserAvatar } from '../users/UserAvatar'

/**
 * Picks people to put into a group.
 *
 * It searches the same list a mention does: people you follow who follow you
 * back. That is exactly who the server will accept into a group, so offering
 * anyone else would only lead to a refusal after pressing the button.
 *
 * Chọn người để đưa vào nhóm.
 *
 * Nó tìm trong đúng danh sách mà phần nhắc tên dùng: những người bạn theo dõi
 * và theo dõi lại bạn. Đó chính xác là những ai server chịu nhận vào nhóm, nên
 * gợi ý thêm người khác chỉ dẫn tới một lời từ chối sau khi bấm nút.
 */
export function PeoplePicker({
  selected,
  onChange,
  exclude = [],
  max,
}: {
  selected: MentionedUser[]
  onChange: (people: MentionedUser[]) => void
  // Những người đã ở trong nhóm, không gợi ý lại.
  // People already in the group, not offered again.
  exclude?: number[]
  max: number
}) {
  const [query, setQuery] = useState('')
  const debounced = useDebounced(query.trim())

  const results = useQuery({
    queryKey: ['mentionable', debounced],
    queryFn: ({ signal }) =>
      get<MentionedUser[]>(`/v1/users/mentionable?q=${encodeURIComponent(debounced)}`, signal),
  })

  const chosen = new Set(selected.map((p) => p.id))
  const hidden = new Set(exclude)
  const people = (results.data ?? []).filter((p) => !hidden.has(p.id))
  const full = selected.length >= max

  const toggle = (person: MentionedUser) => {
    if (chosen.has(person.id)) onChange(selected.filter((p) => p.id !== person.id))
    else if (!full) onChange([...selected, person])
  }

  return (
    <div className="space-y-3">
      {selected.length > 0 && (
        <ul className="flex flex-wrap gap-1.5">
          {selected.map((p) => (
            <li key={p.id}>
              <button
                type="button"
                onClick={() => toggle(p)}
                className="flex items-center gap-1 rounded-full bg-muted py-1 pr-2 pl-1 text-xs hover:bg-muted/70"
                aria-label={`Bỏ chọn ${p.username}`}
              >
                <UserAvatar
                  user={{ first_name: p.first_name ?? '', last_name: p.last_name ?? '', avatar_url: p.avatar_url ?? '' }}
                  className="size-5 text-[9px]"
                />
                {p.first_name} {p.last_name}
                <X className="size-3" />
              </button>
            </li>
          ))}
        </ul>
      )}

      <div className="relative">
        <Search className="absolute top-1/2 left-2.5 size-4 -translate-y-1/2 text-muted-foreground" />
        <Input
          value={query}
          onChange={(event) => setQuery(event.target.value)}
          placeholder="Tìm người theo dõi nhau với bạn"
          aria-label="Tìm người"
          className="pl-8"
        />
      </div>

      <ul className="max-h-60 space-y-0.5 overflow-y-auto">
        {results.isPending ? (
          <li className="p-2 text-sm text-muted-foreground">Đang tìm</li>
        ) : people.length === 0 ? (
          <li className="p-2 text-sm text-muted-foreground">
            {debounced ? 'Không tìm thấy ai.' : 'Chưa có ai theo dõi nhau với bạn.'}
          </li>
        ) : (
          people.map((p) => {
            const on = chosen.has(p.id)
            return (
              <li key={p.id}>
                <button
                  type="button"
                  onClick={() => toggle(p)}
                  disabled={!on && full}
                  aria-pressed={on}
                  className={cn(
                    'flex w-full items-center gap-3 rounded-lg p-2 text-left text-sm transition-colors hover:bg-muted/60 disabled:opacity-40',
                    on && 'bg-muted',
                  )}
                >
                  <UserAvatar
                    user={{ first_name: p.first_name ?? '', last_name: p.last_name ?? '', avatar_url: p.avatar_url ?? '' }}
                    className="size-8"
                  />
                  <span className="min-w-0 flex-1">
                    <span className="block truncate font-medium">
                      {p.first_name} {p.last_name}
                    </span>
                    <span className="block truncate text-xs text-muted-foreground">@{p.username}</span>
                  </span>
                  <span
                    className={cn(
                      'grid size-5 place-items-center rounded-full border border-border',
                      on && 'border-primary bg-primary text-primary-foreground',
                    )}
                  >
                    {on && <Check className="size-3" />}
                  </span>
                </button>
              </li>
            )
          })
        )}
      </ul>

      {full && <p className="text-xs text-muted-foreground">Nhóm đã đủ 20 người.</p>}
    </div>
  )
}
