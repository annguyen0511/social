import { useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from 'react'
import { Link } from 'react-router-dom'
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, Loader2, RotateCw, SendHorizontal } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Skeleton } from '@/components/ui/skeleton'
import { Textarea } from '@/components/ui/textarea'
import { cn } from 'cn'
import { HttpError, del, get, post, put } from '../../api/client'
import type { Conversation, Member, Message, MessagePage, User } from '../../api/types'
import { formatDateTime } from '../../lib/format'
import { useRealtime } from '../realtime/RealtimeProvider'
import { UserAvatar } from '../users/UserAvatar'
import {
  PAGE_SIZE,
  appendMessages,
  catchUp,
  conversationTitle,
  flatten,
  membersKey,
  messagesKey,
  newClientID,
  replaceMessage,
} from './cache'
import { GroupAvatar } from './GroupAvatar'
import { GroupPanel } from './GroupPanel'
import { ReactionPicker } from './ReactionPicker'

const MAX_LENGTH = 4000

// Nhịp bắt kịp khi luồng sự kiện không tới nơi. Nhanh hơn hộp thư vì đây là
// cuộc đang được nhìn, và mỗi lần chỉ hỏi phần mới sau tin cuối.
//
// The catch-up pace when the event stream is not getting through. Faster
// than the inbox because this is the chat being looked at, and each call
// only asks for what came after the last message.
const FALLBACK_CATCH_UP_MS = 4_000

// Một tin đã bấm gửi mà server chưa xác nhận. Giữ ngoài cache của query vì
// nó chưa có id, mà mọi thứ trong cache đều được sắp và khử trùng theo id.
//
// A message sent but not yet confirmed. Kept out of the query cache because
// it has no id yet, and everything in the cache is ordered and deduplicated
// by id.
type Pending = {
  clientID: string
  content: string
  error?: string
}

export function ChatThread({ conversationID }: { conversationID: number }) {
  const queryClient = useQueryClient()
  const [pending, setPending] = useState<Pending[]>([])
  const [panelOpen, setPanelOpen] = useState(false)

  const me = useQuery({
    queryKey: ['users', 'me'],
    queryFn: ({ signal }) => get<User>('/v1/users/me', signal),
  })

  const conversation = useQuery({
    queryKey: ['conversations', conversationID],
    queryFn: ({ signal }) => get<Conversation>(`/v1/conversations/${conversationID}`, signal),
    retry: (count, error) => !(error instanceof HttpError && error.status === 404) && count < 2,
  })

  const thread = useInfiniteQuery({
    queryKey: messagesKey(conversationID),
    queryFn: ({ pageParam, signal }) =>
      get<MessagePage>(
        `/v1/conversations/${conversationID}/messages?limit=${PAGE_SIZE}${pageParam ? `&before=${pageParam}` : ''}`,
        signal,
      ),
    initialPageParam: undefined as number | undefined,
    // Trang sau là trang cũ hơn, bắt đầu ngay trước tin cũ nhất đang có.
    // The next page is an older one, starting just before the oldest held.
    getNextPageParam: (last) => (last.has_more ? last.items[0]?.id : undefined),
    enabled: conversation.isSuccess,
  })

  const messages = flatten(thread.data)

  // Tên của từng thành viên, để hàng reaction nói được ai đã bấm. Người đã
  // rời nhóm không còn trong danh sách và hiện thành "ai đó".
  //
  // Each member's name, so a reaction row can say who pressed it. Someone who
  // has left is no longer listed and shows as "someone".
  const members = useQuery({
    queryKey: membersKey(conversationID),
    queryFn: ({ signal }) => get<Member[]>(`/v1/conversations/${conversationID}/members`, signal),
    enabled: conversation.isSuccess,
  })
  const names = new Map((members.data ?? []).map((m) => [m.id, `${m.first_name} ${m.last_name}`]))
  const meID = me.data?.id
  const group = conversation.data?.type === 'group'

  // Bấm lại đúng emoji mình đã chọn là gỡ nó đi; bấm emoji khác là đổi.
  // Pressing the emoji you already chose takes it back; another one swaps.
  const react = async (message: Message, emoji: string) => {
    const mine = message.reactions.find((r) => meID !== undefined && r.user_ids.includes(meID))
    const path = `/v1/conversations/${conversationID}/messages/${message.id}/reaction`
    try {
      const updated =
        mine?.emoji === emoji ? await del<Message>(path) : await put<Message>(path, { emoji })
      replaceMessage(queryClient, conversationID, updated)
    } catch {
      // Hỏng thì không đổi gì trên màn hình; bấm lại là được.
      // A failure changes nothing on screen; pressing again is enough.
    }
  }

  // Một tin đang chờ mà đã có trong cache — vì cú huých của luồng sự kiện về
  // trước phản hồi của chính lần gửi — thì không vẽ lần thứ hai.
  //
  // A pending message already in the cache — because the event stream's
  // nudge beat the reply to the send itself — is not drawn a second time.
  const delivered = new Set(messages.map((m) => m.client_message_id).filter(Boolean))
  const waiting = pending.filter((p) => !delivered.has(p.clientID))

  useMarkRead(conversationID, conversation.data, messages.at(-1)?.id)

  const { live } = useRealtime()
  useEffect(() => {
    if (live || !thread.isSuccess) return
    const timer = setInterval(() => {
      if (document.visibilityState === 'visible') {
        catchUp(queryClient, conversationID).catch(() => {})
      }
    }, FALLBACK_CATCH_UP_MS)
    return () => clearInterval(timer)
  }, [live, thread.isSuccess, conversationID, queryClient])

  const send = async (p: Pending) => {
    setPending((list) => list.map((x) => (x.clientID === p.clientID ? { ...x, error: undefined } : x)))
    try {
      const sent = await post<Message>(`/v1/conversations/${conversationID}/messages`, {
        content: p.content,
        client_message_id: p.clientID,
      })
      appendMessages(queryClient, conversationID, [sent])
      setPending((list) => list.filter((x) => x.clientID !== p.clientID))
      // Luồng sự kiện cũng sẽ báo việc này, nhưng nếu nó đang chết thì hộp
      // thư vẫn phải đưa cuộc này lên đầu.
      // The event stream reports this too, but if it is down the inbox
      // still has to move this chat to the top.
      void queryClient.invalidateQueries({ queryKey: ['conversations', 'list'] })
    } catch (error) {
      const message = error instanceof Error ? error.message : 'Không gửi được'
      setPending((list) => list.map((x) => (x.clientID === p.clientID ? { ...x, error: message } : x)))
      // 403 nghĩa là quan hệ đã đổi kể từ lúc tải trang. Tải lại phần đầu để
      // ô soạn tin đóng lại và nói lý do.
      //
      // A 403 means the relationship changed since the page loaded. Reload
      // the header so the composer closes and says why.
      if (error instanceof HttpError && error.status === 403) {
        void queryClient.invalidateQueries({ queryKey: ['conversations', conversationID] })
      }
    }
  }

  if (conversation.isError) {
    return (
      <div className="grid flex-1 place-items-center p-6 text-center text-sm text-muted-foreground">
        {conversation.error instanceof HttpError && conversation.error.status === 404
          ? 'Không tìm thấy cuộc trò chuyện này.'
          : conversation.error.message}
      </div>
    )
  }

  return (
    <div className="flex min-h-0 flex-1 flex-col">
      <Header conversation={conversation.data} onOpenPanel={() => setPanelOpen(true)} />
      {conversation.data && group && (
        <GroupPanel
          conversation={conversation.data}
          meID={meID}
          open={panelOpen}
          onOpenChange={setPanelOpen}
        />
      )}

      {/* column-reverse giữ khung cuộn neo ở đáy: mở ra là thấy tin mới
          nhất, tin mới tới thì vẫn ở đáy, và nạp thêm tin cũ ở phía trên
          không làm đoạn đang đọc trôi đi — trình duyệt tính vị trí cuộn từ
          đáy chứ không từ đỉnh.

          column-reverse anchors the scroller at the bottom: it opens on the
          newest message, stays there as new ones arrive, and loading older
          ones above does not shove the part being read away — the browser
          measures the scroll position from the bottom rather than the top. */}
      <div className="flex min-h-0 flex-1 flex-col-reverse overflow-y-auto px-4 py-3">
        <div>
          {thread.hasNextPage && (
            <div className="mb-3 flex justify-center">
              <Button
                variant="ghost"
                size="sm"
                onClick={() => void thread.fetchNextPage()}
                disabled={thread.isFetchingNextPage}
              >
                {thread.isFetchingNextPage ? 'Đang tải' : 'Xem tin cũ hơn'}
              </Button>
            </div>
          )}

          {thread.isPending ? (
            <div className="space-y-3">
              <Skeleton className="h-9 w-48 rounded-2xl" />
              <Skeleton className="ml-auto h-9 w-40 rounded-2xl" />
              <Skeleton className="h-9 w-56 rounded-2xl" />
            </div>
          ) : thread.isError ? (
            <p className="text-sm text-destructive">{thread.error.message}</p>
          ) : messages.length === 0 && waiting.length === 0 ? (
            <p className="py-10 text-center text-sm text-muted-foreground">
              Chưa có tin nhắn nào. Gửi lời chào đầu tiên.
            </p>
          ) : (
            <ol className="space-y-1">
              {messages.map((m, i) => {
                if (m.type === 'system') return <SystemLine key={m.id} message={m} />

                // Một "chuỗi" là các tin liền nhau của cùng một người, ngắt bởi
                // người khác hoặc bởi một dòng hệ thống.
                // A "run" is consecutive messages from one person, broken by
                // someone else or by a system line.
                const prev = messages[i - 1]
                const next = messages[i + 1]
                const sameAsPrev = prev?.type === 'text' && prev.sender?.id === m.sender?.id
                const sameAsNext = next?.type === 'text' && next.sender?.id === m.sender?.id
                return (
                  <Bubble
                    key={m.id}
                    message={m}
                    mine={!!m.sender && m.sender.id === meID}
                    // Giờ chỉ hiện ở tin cuối của một chuỗi. Hiện ở mọi tin thì
                    // khung chat thành một cột giờ.
                    //
                    // The time shows only under the last of a run. On every
                    // message the chat becomes a column of timestamps.
                    lastOfRun={!sameAsNext}
                    // Trong nhóm, tên người gửi hiện ở tin đầu của chuỗi — chat
                    // 1-1 thì ai cũng biết người kia là ai.
                    // In a group the sender's name heads each run; in a direct
                    // chat everyone knows who the other person is.
                    showSender={group && !sameAsPrev}
                    meID={meID}
                    names={names}
                    onReact={(emoji) => void react(m, emoji)}
                  />
                )
              })}
              {waiting.map((p) => (
                <PendingBubble key={p.clientID} pending={p} onRetry={() => void send(p)} />
              ))}
            </ol>
          )}
        </div>
      </div>

      <Composer
        conversation={conversation.data}
        onSend={(content) => {
          const p = { clientID: newClientID(), content }
          setPending((list) => [...list, p])
          void send(p)
        }}
      />
    </div>
  )
}

/**
 * Tells the server how far the reader has got, once they can actually see it.
 *
 * Only while the tab is visible: a chat left open in a background tab must
 * not swallow the unread count for messages nobody has looked at. The ref
 * keeps one id from being reported twice while the header query catches up.
 *
 * Báo cho server người đọc đã đọc tới đâu, khi họ thật sự nhìn thấy được.
 *
 * Chỉ khi tab đang hiện: một khung chat để mở ở tab nền không được nuốt mất số
 * chưa đọc của những tin chưa ai nhìn. ref giữ cho một id không bị báo hai lần
 * trong lúc query phần đầu còn đang cập nhật.
 */
function useMarkRead(conversationID: number, conversation: Conversation | undefined, newestID: number | undefined) {
  const queryClient = useQueryClient()
  const reported = useRef(0)
  const [visible, setVisible] = useState(() => document.visibilityState === 'visible')

  useEffect(() => {
    const onChange = () => setVisible(document.visibilityState === 'visible')
    document.addEventListener('visibilitychange', onChange)
    return () => document.removeEventListener('visibilitychange', onChange)
  }, [])

  useEffect(() => {
    if (!conversation || !newestID || !visible) return
    if (newestID <= Math.max(conversation.last_read_message_id, reported.current)) return

    reported.current = newestID
    void put(`/v1/conversations/${conversationID}/read`, { message_id: newestID }).then(() =>
      queryClient.invalidateQueries({ queryKey: ['conversations'] }),
    )
  }, [conversationID, conversation, newestID, visible, queryClient])
}

function Header({ conversation, onOpenPanel }: { conversation?: Conversation; onOpenPanel: () => void }) {
  return (
    <div className="flex items-center gap-3 border-b border-border px-4 py-3">
      {/* Màn hình hẹp chỉ hiện một cột, nên cần đường quay về hộp thư.
          A narrow screen shows one column, so it needs a way back to the inbox. */}
      <Button asChild variant="ghost" size="icon-sm" className="md:hidden">
        <Link to="/messages" aria-label="Quay lại hộp thư">
          <ArrowLeft />
        </Link>
      </Button>

      {!conversation ? (
        <>
          <Skeleton className="size-9 rounded-full" />
          <Skeleton className="h-4 w-32" />
        </>
      ) : conversation.peer ? (
        <Link to={`/users/${conversation.peer.id}`} className="flex min-w-0 items-center gap-3 hover:opacity-80">
          <UserAvatar user={conversation.peer} className="size-9" />
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold">{conversationTitle(conversation)}</p>
            <p className="truncate text-xs text-muted-foreground">@{conversation.peer.username}</p>
          </div>
        </Link>
      ) : conversation.type === 'group' ? (
        <button
          type="button"
          onClick={onOpenPanel}
          className="flex min-w-0 items-center gap-3 text-left hover:opacity-80"
        >
          <GroupAvatar className="size-9" />
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold">{conversationTitle(conversation)}</p>
            <p className="truncate text-xs text-muted-foreground">
              {conversation.member_count} thành viên · Xem thông tin nhóm
            </p>
          </div>
        </button>
      ) : (
        <p className="text-sm font-semibold text-muted-foreground">{conversationTitle(conversation)}</p>
      )}
    </div>
  )
}

function SystemLine({ message }: { message: Message }) {
  return (
    <li className="my-3 px-6 text-center text-xs text-muted-foreground" title={formatDateTime(message.created_at)}>
      {message.content}
    </li>
  )
}

function Bubble({
  message,
  mine,
  lastOfRun,
  showSender,
  meID,
  names,
  onReact,
}: {
  message: Message
  mine: boolean
  lastOfRun: boolean
  showSender: boolean
  meID?: number
  names: Map<number, string>
  onReact: (emoji: string) => void
}) {
  const sender = message.sender
  const myEmoji = message.reactions.find((r) => meID !== undefined && r.user_ids.includes(meID))?.emoji

  return (
    <li className={cn('group/bubble flex flex-col', mine ? 'items-end' : 'items-start', lastOfRun && 'mb-2')}>
      {showSender && !mine && (
        <span className="mt-2 mb-0.5 flex items-center gap-1.5 px-1 text-xs text-muted-foreground">
          {sender && <UserAvatar user={sender} className="size-4 text-[8px]" />}
          {sender ? `${sender.first_name} ${sender.last_name}` : 'Người dùng đã bị xóa'}
        </span>
      )}

      <div className={cn('flex max-w-[75%] items-center gap-1', mine && 'flex-row-reverse')}>
        <p
          title={formatDateTime(message.created_at)}
          className={cn(
            'min-w-0 rounded-2xl px-3.5 py-2 text-sm break-words whitespace-pre-wrap',
            mine ? 'bg-primary text-primary-foreground' : 'bg-muted text-foreground',
          )}
        >
          {message.content}
        </p>

        <ReactionPicker myEmoji={myEmoji} align={mine ? 'end' : 'start'} onPick={onReact} />
      </div>

      {message.reactions.length > 0 && (
        <ul className={cn('-mt-1 flex flex-wrap gap-1 px-1', mine ? 'justify-end' : 'justify-start')}>
          {message.reactions.map((r) => {
            const reacted = meID !== undefined && r.user_ids.includes(meID)
            const who = r.user_ids
              .map((id) => (id === meID ? 'Bạn' : (names.get(id) ?? 'ai đó')))
              .join(', ')
            return (
              <li key={r.emoji}>
                <button
                  type="button"
                  onClick={() => onReact(r.emoji)}
                  title={who}
                  aria-label={`${r.emoji} ${r.count}: ${who}`}
                  aria-pressed={reacted}
                  className={cn(
                    'flex items-center gap-1 rounded-full border bg-background px-1.5 py-0.5 text-xs shadow-sm',
                    reacted ? 'border-primary text-primary' : 'border-border text-muted-foreground',
                  )}
                >
                  <span className="text-sm leading-none">{r.emoji}</span>
                  {r.count > 1 && r.count}
                </button>
              </li>
            )
          })}
        </ul>
      )}

      {lastOfRun && (
        <span className="mt-1 px-1 text-[11px] text-muted-foreground">
          {!mine && !message.sender && 'Người dùng đã bị xóa · '}
          {formatDateTime(message.created_at)}
        </span>
      )}
    </li>
  )
}

function PendingBubble({ pending, onRetry }: { pending: Pending; onRetry: () => void }) {
  return (
    <li className="mb-2 flex flex-col items-end">
      <p
        className={cn(
          'max-w-[75%] rounded-2xl bg-primary px-3.5 py-2 text-sm break-words whitespace-pre-wrap text-primary-foreground',
          pending.error ? 'opacity-50' : 'opacity-70',
        )}
      >
        {pending.content}
      </p>
      {pending.error ? (
        <button
          type="button"
          onClick={onRetry}
          className="mt-1 flex items-center gap-1 px-1 text-[11px] text-destructive hover:underline"
        >
          <RotateCw className="size-3" />
          {pending.error} · Thử lại
        </button>
      ) : (
        <span className="mt-1 flex items-center gap-1 px-1 text-[11px] text-muted-foreground">
          <Loader2 className="size-3 animate-spin" />
          Đang gửi
        </span>
      )}
    </li>
  )
}

function Composer({ conversation, onSend }: { conversation?: Conversation; onSend: (content: string) => void }) {
  const [content, setContent] = useState('')
  const trimmed = content.trim()
  const ready = trimmed.length > 0 && trimmed.length <= MAX_LENGTH

  if (conversation && !conversation.can_message) {
    return (
      <p className="border-t border-border px-4 py-4 text-center text-sm text-muted-foreground">
        {conversation.type === 'direct' && !conversation.peer
          ? 'Người dùng này đã bị xóa. Bạn vẫn xem được tin nhắn cũ.'
          : conversation.type === 'group'
            ? 'Bạn không còn nhắn được trong nhóm này.'
            : 'Hai bạn cần theo dõi nhau để tiếp tục nhắn tin.'}
      </p>
    )
  }

  const submit = (event?: FormEvent) => {
    event?.preventDefault()
    if (!ready) return
    onSend(trimmed)
    setContent('')
  }

  // Enter gửi, Shift+Enter xuống dòng. isComposing là bắt buộc với tiếng
  // Việt: bộ gõ Telex hay VNI giữ chữ đang ghép, và Enter lúc đó là để chốt
  // chữ chứ không phải để gửi một tin còn dở.
  //
  // Enter sends, Shift+Enter breaks the line. isComposing is not optional for
  // Vietnamese: a Telex or VNI input method holds the word being composed,
  // and Enter at that moment commits the word rather than sending half a
  // message.
  const onKeyDown = (event: KeyboardEvent<HTMLTextAreaElement>) => {
    if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing) {
      event.preventDefault()
      submit()
    }
  }

  return (
    <form onSubmit={submit} className="flex items-end gap-2 border-t border-border px-4 py-3">
      <Textarea
        value={content}
        onChange={(event) => setContent(event.target.value)}
        onKeyDown={onKeyDown}
        rows={1}
        maxLength={MAX_LENGTH}
        placeholder="Nhập tin nhắn"
        aria-label="Nhập tin nhắn"
        disabled={!conversation}
        className="max-h-40 min-h-9 resize-none"
        autoFocus
      />
      <Button type="submit" size="icon-lg" disabled={!ready || !conversation} aria-label="Gửi">
        <SendHorizontal />
      </Button>
    </form>
  )
}
