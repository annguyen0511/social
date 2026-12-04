import { useEffect, useRef, useState, type ChangeEvent, type ClipboardEvent, type FormEvent, type KeyboardEvent, type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import { useInfiniteQuery, useQuery, useQueryClient } from '@tanstack/react-query'
import { ArrowLeft, CornerUpLeft, ImagePlus, Loader2, RotateCw, SendHorizontal, Smile, X } from 'lucide-react'
import { Button } from '@/components/ui/button'
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover'
import { Skeleton } from '@/components/ui/skeleton'
import { Textarea } from '@/components/ui/textarea'
import { cn } from 'cn'
import { HttpError, assetUrl, del, get, post, postForm, put } from '../../api/client'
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
import { EmojiGrid } from './EmojiGrid'
import { GroupAvatar } from './GroupAvatar'
import { GroupPanel } from './GroupPanel'
import { OnlineDot } from './OnlineDot'
import { ReactionPicker } from './ReactionPicker'

const MAX_LENGTH = 4000

// Nhịp bắt kịp khi luồng sự kiện không tới nơi. Nhanh hơn hộp thư vì đây là
// cuộc đang được nhìn, và mỗi lần chỉ hỏi phần mới sau tin cuối.
//
// The catch-up pace when the event stream is not getting through. Faster
// than the inbox because this is the chat being looked at, and each call
// only asks for what came after the last message.
const FALLBACK_CATCH_UP_MS = 4_000

// "Đang gõ" được gửi tối đa một lần mỗi chừng này trong lúc còn gõ.
// "Typing" is sent at most once per this long while typing goes on.
const TYPING_EVERY_MS = 3_000

// Một tin đã bấm gửi mà server chưa xác nhận. Giữ ngoài cache của query vì
// nó chưa có id, mà mọi thứ trong cache đều được sắp và khử trùng theo id.
//
// A message sent but not yet confirmed. Kept out of the query cache because
// it has no id yet, and everything in the cache is ordered and deduplicated
// by id.
type Pending = {
  clientID: string
  content: string
  replyTo?: Message
  file?: File
  // URL tạm để xem trước ảnh trước khi server trả về bản thật.
  // A temporary URL to preview a picture before the server returns the real one.
  preview?: string
  error?: string
}

// Đoạn trích ngắn của một tin, dùng chung cho ô "đang trả lời" và phần trích
// dẫn trong bong bóng.
//
// A short excerpt of a message, shared by the "replying to" bar and the quote
// inside a bubble.
function snippet(content: string, hasImage: boolean) {
  if (content) return content
  return hasImage ? '📷 Ảnh' : ''
}

const displayName = (u: Pick<User, 'first_name' | 'last_name'> | null) =>
  u ? `${u.first_name} ${u.last_name}` : 'Người dùng đã bị xóa'

/**
 * `onBack` and `actions` are for the quick-message box: a back button that
 * returns to its own list instead of the inbox page, and its buttons placed
 * in this header rather than in a second bar above it.
 *
 * `onBack` và `actions` dành cho khung nhắn nhanh: nút quay lại về danh sách
 * của chính nó thay vì trang hộp thư, và các nút của nó đặt trong phần đầu
 * này thay vì một thanh thứ hai chồng lên trên.
 */
export function ChatThread({
  conversationID,
  onBack,
  actions,
}: {
  conversationID: number
  onBack?: () => void
  actions?: ReactNode
}) {
  const queryClient = useQueryClient()
  const [pending, setPending] = useState<Pending[]>([])
  const [panelOpen, setPanelOpen] = useState(false)
  const [replyTo, setReplyTo] = useState<Message | null>(null)

  const me = useQuery({
    queryKey: ['users', 'me'],
    queryFn: ({ signal }) => get<User>('/v1/users/me', signal),
  })

  const conversation = useQuery({
    queryKey: ['conversations', conversationID],
    queryFn: ({ signal }) => get<Conversation>(`/v1/conversations/${conversationID}`, signal),
    retry: (count, error) => !(error instanceof HttpError && error.status === 404) && count < 2,
    // Trạng thái online không có sự kiện riêng: hỏi lại mỗi phút là đủ cho
    // một dấu chấm xanh, và rẻ hơn nhiều so với báo mỗi lần ai đó mở/đóng tab.
    //
    // Being online has no event of its own: asking once a minute is enough
    // for a green dot, and far cheaper than announcing every tab opened or
    // closed.
    refetchInterval: 60_000,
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

  // Danh sách thành viên cho hai việc: tên của ai đã react, và mỗi người đã
  // đọc tới đâu. Người đã rời nhóm không còn trong danh sách và hiện thành
  // "ai đó".
  //
  // The member list serves two things: the names behind reactions, and how
  // far each person has read. Someone who has left is no longer listed and
  // shows as "someone".
  const members = useQuery({
    queryKey: membersKey(conversationID),
    queryFn: ({ signal }) => get<Member[]>(`/v1/conversations/${conversationID}/members`, signal),
    enabled: conversation.isSuccess,
  })
  const names = new Map((members.data ?? []).map((m) => [m.id, `${m.first_name} ${m.last_name}`]))
  const meID = me.data?.id
  const group = conversation.data?.type === 'group'
  const seen = seenMarks(messages, members.data ?? [], meID, group)

  const { live, typing } = useRealtime()
  const typers = (typing[conversationID] ?? []).filter((id) => id !== meID)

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
      let sent: Message
      if (p.file) {
        const form = new FormData()
        form.append('image', p.file)
        form.append('client_message_id', p.clientID)
        if (p.content) form.append('content', p.content)
        if (p.replyTo) form.append('reply_to_id', String(p.replyTo.id))
        sent = await postForm<Message>(`/v1/conversations/${conversationID}/messages/image`, form)
      } else {
        sent = await post<Message>(`/v1/conversations/${conversationID}/messages`, {
          content: p.content,
          client_message_id: p.clientID,
          ...(p.replyTo ? { reply_to_id: p.replyTo.id } : {}),
        })
      }
      appendMessages(queryClient, conversationID, [sent])
      setPending((list) => list.filter((x) => x.clientID !== p.clientID))
      if (p.preview) URL.revokeObjectURL(p.preview)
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

  const enqueue = (p: Omit<Pending, 'clientID'>) => {
    const full = { ...p, clientID: newClientID(), replyTo: replyTo ?? undefined }
    setPending((list) => [...list, full])
    setReplyTo(null)
    void send(full)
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
      <Header
        conversation={conversation.data}
        onOpenPanel={() => setPanelOpen(true)}
        onBack={onBack}
        actions={actions}
      />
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
                if (m.type === 'system') {
                  return <SystemLine key={m.id} message={m} seenBy={seen.get(m.id)} />
                }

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
                    seenBy={seen.get(m.id)}
                    direct={!group}
                    onReact={(emoji) => void react(m, emoji)}
                    onReply={() => setReplyTo(m)}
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

      <TypingLine typers={typers} names={names} />

      <Composer
        conversationID={conversationID}
        conversation={conversation.data}
        replyTo={replyTo}
        onCancelReply={() => setReplyTo(null)}
        onSend={(content) => enqueue({ content })}
        onSendImage={(file, content) => enqueue({ content, file, preview: URL.createObjectURL(file) })}
      />
    </div>
  )
}

/**
 * Works out under which message each person's "seen" mark goes.
 *
 * Everyone's mark sits under the newest loaded message they have read. In a
 * direct chat only the other person's mark is drawn, and only under one's
 * own latest message — "Đã xem", the way every chat app says it. In a group
 * each reader gets a small avatar at their position, except under their own
 * message, where it would say nothing.
 *
 * Tính xem dấu "đã xem" của từng người nằm dưới tin nào.
 *
 * Dấu của mỗi người nằm dưới tin mới nhất (trong số đã tải) mà họ đã đọc.
 * Trong chat 1-1 chỉ vẽ dấu của người kia, và chỉ dưới tin mới nhất của chính
 * mình — "Đã xem", như mọi ứng dụng chat. Trong nhóm, mỗi người đã đọc có một
 * avatar nhỏ ở vị trí của họ, trừ dưới tin của chính họ, nơi nó chẳng nói lên
 * điều gì.
 */
function seenMarks(messages: Message[], members: Member[], meID: number | undefined, group: boolean) {
  const marks = new Map<number, Member[]>()
  if (meID === undefined || messages.length === 0) return marks

  if (!group) {
    const peer = members.find((m) => m.id !== meID)
    const mine = [...messages].reverse().find((m) => m.sender?.id === meID)
    // Chỉ khi tin của mình là tin cuối cùng: có tin của người kia sau đó thì
    // việc họ đã xem là hiển nhiên.
    // Only when one's own message is the last: a reply from the other person
    // after it makes "seen" obvious.
    if (peer && mine && mine.id === messages.at(-1)?.id && peer.last_read_message_id >= mine.id) {
      marks.set(mine.id, [peer])
    }
    return marks
  }

  for (const member of members) {
    if (member.id === meID) continue
    let at: Message | undefined
    for (let i = messages.length - 1; i >= 0; i--) {
      if (messages[i].id <= member.last_read_message_id) {
        at = messages[i]
        break
      }
    }
    if (!at || at.sender?.id === member.id) continue
    marks.set(at.id, [...(marks.get(at.id) ?? []), member])
  }
  return marks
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

function Header({
  conversation,
  onOpenPanel,
  onBack,
  actions,
}: {
  conversation?: Conversation
  onOpenPanel: () => void
  onBack?: () => void
  actions?: ReactNode
}) {
  return (
    <div className="flex items-center gap-3 border-b border-border px-4 py-3">
      {/* Màn hình hẹp chỉ hiện một cột, nên cần đường quay về hộp thư. Khung
          nhắn nhanh thì luôn cần, và quay về danh sách của chính nó.

          A narrow screen shows one column, so it needs a way back to the
          inbox. The quick-message box always needs one, back to its own list. */}
      {onBack ? (
        <Button variant="ghost" size="icon-sm" onClick={onBack} aria-label="Quay lại danh sách">
          <ArrowLeft />
        </Button>
      ) : (
        <Button asChild variant="ghost" size="icon-sm" className="md:hidden">
          <Link to="/messages" aria-label="Quay lại hộp thư">
            <ArrowLeft />
          </Link>
        </Button>
      )}

      {!conversation ? (
        <>
          <Skeleton className="size-9 rounded-full" />
          <Skeleton className="h-4 w-32" />
        </>
      ) : conversation.peer ? (
        <Link to={`/users/${conversation.peer.id}`} className="flex min-w-0 items-center gap-3 hover:opacity-80">
          <span className="relative shrink-0">
            <UserAvatar user={conversation.peer} className="size-9" />
            {conversation.peer_online && <OnlineDot />}
          </span>
          <div className="min-w-0">
            <p className="truncate text-sm font-semibold">{conversationTitle(conversation)}</p>
            <p className="truncate text-xs text-muted-foreground">
              {conversation.peer_online ? 'Đang hoạt động' : `@${conversation.peer.username}`}
            </p>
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

      {actions && <div className="ml-auto flex shrink-0 items-center gap-1">{actions}</div>}
    </div>
  )
}

function SystemLine({ message, seenBy }: { message: Message; seenBy?: Member[] }) {
  return (
    <li className="my-3 px-6 text-center text-xs text-muted-foreground">
      <span title={formatDateTime(message.created_at)}>{message.content}</span>
      {seenBy && <SeenAvatars members={seenBy} className="mt-1 justify-center" />}
    </li>
  )
}

// Một tin được nhảy tới khi bấm vào phần trích dẫn của nó, rồi nháy sáng một
// chút để mắt tìm ra. Tin chưa được tải (nằm xa hơn trong lịch sử) thì thôi.
//
// The message a quote points at is scrolled to, then briefly lit so the eye
// finds it. One that is not loaded yet, further back in history, is left be.
function jumpTo(messageID: number) {
  const el = document.getElementById(`message-${messageID}`)
  if (!el) return
  el.scrollIntoView({ behavior: 'smooth', block: 'center' })
  el.classList.add('animate-pulse')
  setTimeout(() => el.classList.remove('animate-pulse'), 1500)
}

function Bubble({
  message,
  mine,
  lastOfRun,
  showSender,
  meID,
  names,
  seenBy,
  direct,
  onReact,
  onReply,
}: {
  message: Message
  mine: boolean
  lastOfRun: boolean
  showSender: boolean
  meID?: number
  names: Map<number, string>
  seenBy?: Member[]
  direct: boolean
  onReact: (emoji: string) => void
  onReply: () => void
}) {
  const sender = message.sender
  const myEmoji = message.reactions.find((r) => meID !== undefined && r.user_ids.includes(meID))?.emoji
  const reply = message.reply_to
  const image = message.image

  return (
    <li
      id={`message-${message.id}`}
      className={cn('group/bubble flex flex-col', mine ? 'items-end' : 'items-start', lastOfRun && 'mb-2')}
    >
      {showSender && !mine && (
        <span className="mt-2 mb-0.5 flex items-center gap-1.5 px-1 text-xs text-muted-foreground">
          {sender && <UserAvatar user={sender} className="size-4 text-[8px]" />}
          {displayName(sender)}
        </span>
      )}

      {reply && (
        <button
          type="button"
          onClick={() => jumpTo(reply.id)}
          className={cn(
            'mb-0.5 max-w-[70%] truncate rounded-xl border-l-2 border-primary/50 bg-muted/50 px-2.5 py-1 text-left text-xs text-muted-foreground hover:bg-muted',
          )}
          title="Xem tin gốc"
        >
          <CornerUpLeft className="mr-1 inline size-3" />
          {displayName(reply.sender)}: {snippet(reply.content, reply.has_image)}
        </button>
      )}

      <div className={cn('flex max-w-[75%] items-center gap-1', mine && 'flex-row-reverse')}>
        <div className={cn('flex min-w-0 flex-col gap-1', mine ? 'items-end' : 'items-start')}>
          {image && (
            <a href={assetUrl(image.url)} target="_blank" rel="noreferrer" title={formatDateTime(message.created_at)}>
              {/* width/height có sẵn để trình duyệt chừa đúng chỗ trước khi ảnh
                  tải xong, nên khung chat không nhảy.
                  width/height let the browser reserve the space before the
                  picture arrives, so the chat does not jump. */}
              <img
                src={assetUrl(image.url)}
                width={image.width}
                height={image.height}
                alt=""
                loading="lazy"
                className="h-auto max-h-80 w-auto max-w-[min(260px,100%)] rounded-2xl border border-border object-cover"
              />
            </a>
          )}
          {message.content && (
            <p
              title={formatDateTime(message.created_at)}
              className={cn(
                'min-w-0 rounded-2xl px-3.5 py-2 text-sm break-words whitespace-pre-wrap',
                mine ? 'bg-primary text-primary-foreground' : 'bg-muted text-foreground',
              )}
            >
              {message.content}
            </p>
          )}
        </div>

        {/* Hai nút hành động chỉ hiện khi rê chuột hay focus; màn hình cảm ứng
            không có hover nên ở đó chúng luôn hiện, chỉ mờ đi.

            The two action buttons only show on hover or focus; a touch screen
            has no hover, so there they always show, only faded. */}
        <ReactionPicker myEmoji={myEmoji} align={mine ? 'end' : 'start'} onPick={onReact} />
        <button
          type="button"
          onClick={onReply}
          aria-label="Trả lời"
          className={cn(
            'grid size-7 shrink-0 place-items-center rounded-full text-muted-foreground transition-opacity hover:bg-muted',
            'opacity-0 group-hover/bubble:opacity-100 focus-visible:opacity-100',
            '[@media(hover:none)]:opacity-50',
          )}
        >
          <CornerUpLeft className="size-4" />
        </button>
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
          {direct && seenBy && ' · Đã xem'}
        </span>
      )}
      {direct && seenBy && !lastOfRun && <span className="px-1 text-[11px] text-muted-foreground">Đã xem</span>}
      {!direct && seenBy && <SeenAvatars members={seenBy} className={mine ? 'justify-end' : 'justify-start'} />}
    </li>
  )
}

// Avatar nhỏ của những người đã đọc tới đúng tin này. Quá năm người thì gộp
// phần còn lại thành "+n" để hàng không tràn.
//
// Small avatars of those who have read up to exactly this message. Past five,
// the rest fold into "+n" so the row does not overflow.
function SeenAvatars({ members, className }: { members: Member[]; className?: string }) {
  const shown = members.slice(0, 5)
  const rest = members.length - shown.length
  return (
    <div
      className={cn('mt-0.5 flex items-center gap-0.5 px-1', className)}
      title={`Đã xem: ${members.map((m) => `${m.first_name} ${m.last_name}`).join(', ')}`}
    >
      {shown.map((m) => (
        <UserAvatar key={m.id} user={m} className="size-4 text-[7px]" />
      ))}
      {rest > 0 && <span className="text-[10px] text-muted-foreground">+{rest}</span>}
    </div>
  )
}

function PendingBubble({ pending, onRetry }: { pending: Pending; onRetry: () => void }) {
  return (
    <li className="mb-2 flex flex-col items-end gap-1">
      {pending.preview && (
        <img
          src={pending.preview}
          alt=""
          className={cn(
            'max-h-80 max-w-[min(260px,75%)] rounded-2xl border border-border object-cover',
            pending.error ? 'opacity-50' : 'opacity-70',
          )}
        />
      )}
      {pending.content && (
        <p
          className={cn(
            'max-w-[75%] rounded-2xl bg-primary px-3.5 py-2 text-sm break-words whitespace-pre-wrap text-primary-foreground',
            pending.error ? 'opacity-50' : 'opacity-70',
          )}
        >
          {pending.content}
        </p>
      )}
      {pending.error ? (
        <button
          type="button"
          onClick={onRetry}
          className="flex items-center gap-1 px-1 text-[11px] text-destructive hover:underline"
        >
          <RotateCw className="size-3" />
          {pending.error} · Thử lại
        </button>
      ) : (
        <span className="flex items-center gap-1 px-1 text-[11px] text-muted-foreground">
          <Loader2 className="size-3 animate-spin" />
          Đang gửi
        </span>
      )}
    </li>
  )
}

// "An đang nhập…", "An và Bình đang nhập…", "Nhiều người đang nhập…". Chiếm
// sẵn một dòng cố định để khung chat không nhảy lên xuống mỗi lần ai đó bắt
// đầu hay ngừng gõ.
//
// "An is typing…", "An and Bình are typing…", "Several people are typing…".
// It keeps a fixed line reserved so the chat does not jump up and down every
// time someone starts or stops.
function TypingLine({ typers, names }: { typers: number[]; names: Map<number, string> }) {
  const who = typers.map((id) => names.get(id)?.split(' ').at(-1) ?? 'Ai đó')
  const text =
    who.length === 0
      ? ''
      : who.length === 1
        ? `${who[0]} đang nhập…`
        : who.length === 2
          ? `${who[0]} và ${who[1]} đang nhập…`
          : 'Nhiều người đang nhập…'
  return (
    <p className="h-5 truncate px-4 text-xs text-muted-foreground" aria-live="polite">
      {text}
    </p>
  )
}

// Những loại ảnh server nhận cho tin nhắn.
// The picture types the server takes for a message.
const IMAGE_TYPES = ['image/jpeg', 'image/png', 'image/gif']

function Composer({
  conversationID,
  conversation,
  replyTo,
  onCancelReply,
  onSend,
  onSendImage,
}: {
  conversationID: number
  conversation?: Conversation
  replyTo: Message | null
  onCancelReply: () => void
  onSend: (content: string) => void
  onSendImage: (file: File, content: string) => void
}) {
  const [content, setContent] = useState('')
  const lastTyping = useRef(0)
  const fileInput = useRef<HTMLInputElement>(null)
  const textarea = useRef<HTMLTextAreaElement>(null)
  // Ảnh đang chờ gửi, đã chọn hoặc dán vào, kèm URL để xem trước.
  // The picture waiting to be sent, picked or pasted, with a URL to preview it.
  const [image, setImage] = useState<{ file: File; url: string } | null>(null)
  const trimmed = content.trim()
  const ready = (trimmed.length > 0 || image !== null) && trimmed.length <= MAX_LENGTH

  // Ảnh xem trước bị bỏ đi (thay, gỡ, đã gửi, hay rời cuộc) thì trả lại bộ nhớ.
  // A preview that is dropped (replaced, removed, sent, or the chat left) gives
  // its memory back.
  useEffect(() => () => {
    if (image) URL.revokeObjectURL(image.url)
  }, [image])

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
    if (image) {
      onSendImage(image.file, trimmed)
      setImage(null)
    } else {
      onSend(trimmed)
    }
    setContent('')
    lastTyping.current = 0
  }

  // Báo "đang gõ" khi nội dung đổi, nhưng tối đa một lần mỗi vài giây. Gửi
  // theo từng phím sẽ là một request mỗi ký tự cho một thứ chỉ sống năm giây.
  //
  // Says "typing" as the text changes, but at most once every few seconds.
  // Sending on every key would be a request per character for something that
  // lives five seconds.
  const onChange = (event: ChangeEvent<HTMLTextAreaElement>) => {
    setContent(event.target.value)
    const now = Date.now()
    if (event.target.value.trim() && now - lastTyping.current > TYPING_EVERY_MS) {
      lastTyping.current = now
      void post(`/v1/conversations/${conversationID}/typing`).catch(() => {})
    }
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
    if (event.key === 'Escape' && replyTo) onCancelReply()
  }

  // Emoji chèn vào đúng chỗ con trỏ đang đứng (hoặc thay phần đang bôi đen),
  // không phải luôn ở cuối. Ô soạn tin không có focus lúc bảng chọn đang mở,
  // nhưng vẫn nhớ vị trí con trỏ cuối cùng, nên đọc được từ đó.
  //
  // An emoji goes in where the cursor stands (or replaces the selection),
  // not always at the end. The composer has no focus while the picker is
  // open, but still remembers its last cursor position, so it can be read.
  const insertEmoji = (emoji: string) => {
    const el = textarea.current
    const start = el?.selectionStart ?? content.length
    const end = el?.selectionEnd ?? content.length
    const next = content.slice(0, start) + emoji + content.slice(end)
    if (next.length > MAX_LENGTH) return
    setContent(next)
    const caret = start + emoji.length
    requestAnimationFrame(() => el?.setSelectionRange(caret, caret))
  }

  // Ảnh chọn hay dán vào chưa đi ngay: nó nằm trên ô soạn tin để xem lại,
  // rồi đi khi bấm gửi, cùng chữ đang gõ làm chú thích — như các ứng dụng chat
  // khác.
  //
  // A picked or pasted picture does not go at once: it sits above the
  // composer to be looked over, then goes on send, with whatever is typed as
  // its caption — as other chat apps do.
  const stageImage = (file: File) => {
    setImage({ file, url: URL.createObjectURL(file) })
    textarea.current?.focus()
  }

  const onPickImage = (event: ChangeEvent<HTMLInputElement>) => {
    const file = event.target.files?.[0]
    event.target.value = ''
    if (file) stageImage(file)
  }

  // Dán một ảnh (ảnh chụp màn hình, ảnh copy từ trang khác) là đặt nó vào chờ
  // gửi. Nếu clipboard có cả chữ thì chữ thắng: copy từ Word hay Excel mang
  // theo cả một tấm ảnh của chính đoạn chữ đó, và người ta muốn dán chữ.
  //
  // Pasting a picture (a screenshot, an image copied from another page)
  // stages it. If the clipboard holds text too, the text wins: copying from
  // Word or Excel brings along a picture of that very text, and what is
  // wanted is the text.
  const onPaste = (event: ClipboardEvent<HTMLTextAreaElement>) => {
    if (event.clipboardData.getData('text/plain')) return
    const item = Array.from(event.clipboardData.items).find(
      (i) => i.kind === 'file' && IMAGE_TYPES.includes(i.type),
    )
    const file = item?.getAsFile()
    if (!file) return
    event.preventDefault()
    stageImage(file)
  }

  return (
    <div className="border-t border-border">
      {replyTo && (
        <div className="flex items-center gap-2 px-4 pt-2 text-xs text-muted-foreground">
          <CornerUpLeft className="size-3.5 shrink-0" />
          <span className="min-w-0 flex-1 truncate">
            Đang trả lời <span className="font-medium text-foreground">{displayName(replyTo.sender)}</span>:{' '}
            {snippet(replyTo.content, !!replyTo.image)}
          </span>
          <button type="button" onClick={onCancelReply} aria-label="Huỷ trả lời" className="rounded p-0.5 hover:bg-muted">
            <X className="size-3.5" />
          </button>
        </div>
      )}

      {image && (
        <div className="px-4 pt-3">
          <div className="relative w-fit">
            <img src={image.url} alt="Ảnh sắp gửi" className="max-h-28 max-w-48 rounded-lg border border-border object-cover" />
            <button
              type="button"
              onClick={() => setImage(null)}
              aria-label="Bỏ ảnh"
              className="absolute -top-2 -right-2 grid size-6 place-items-center rounded-full border border-border bg-background shadow hover:bg-muted"
            >
              <X className="size-3.5" />
            </button>
          </div>
        </div>
      )}

      <form onSubmit={submit} className="flex items-end gap-2 px-4 py-3">
        <input ref={fileInput} type="file" accept={IMAGE_TYPES.join(',')} hidden onChange={onPickImage} />
        <Button
          type="button"
          variant="ghost"
          size="icon-lg"
          aria-label="Gửi ảnh"
          disabled={!conversation}
          onClick={() => fileInput.current?.click()}
        >
          <ImagePlus />
        </Button>
        <Textarea
          ref={textarea}
          value={content}
          onChange={onChange}
          onKeyDown={onKeyDown}
          onPaste={onPaste}
          rows={1}
          maxLength={MAX_LENGTH}
          placeholder={image ? 'Thêm chú thích' : 'Nhập tin nhắn'}
          aria-label="Nhập tin nhắn"
          disabled={!conversation}
          className="max-h-40 min-h-9 resize-none"
          autoFocus
        />
        <EmojiButton disabled={!conversation} onPick={insertEmoji} onClose={() => textarea.current?.focus()} />
        <Button type="submit" size="icon-lg" disabled={!ready || !conversation} aria-label="Gửi">
          <SendHorizontal />
        </Button>
      </form>
    </div>
  )
}

/**
 * The emoji button in the composer. The picker stays open after each pick,
 * so several can go in one after another, and closing it hands focus back
 * to the text box rather than to the button, so typing can carry on.
 *
 * Nút emoji trong ô soạn tin. Bảng chọn vẫn mở sau mỗi lần chọn, để chèn
 * được nhiều cái liên tiếp, và khi đóng thì trả focus về ô nhập chữ chứ không
 * về nút, để gõ tiếp được ngay.
 */
function EmojiButton({
  disabled,
  onPick,
  onClose,
}: {
  disabled: boolean
  onPick: (emoji: string) => void
  onClose: () => void
}) {
  return (
    <Popover>
      <PopoverTrigger asChild>
        <Button type="button" variant="ghost" size="icon-lg" aria-label="Chèn emoji" disabled={disabled}>
          <Smile />
        </Button>
      </PopoverTrigger>
      <PopoverContent
        side="top"
        align="end"
        className="w-auto p-0"
        onCloseAutoFocus={(event) => {
          event.preventDefault()
          onClose()
        }}
      >
        <EmojiGrid onPick={onPick} />
      </PopoverContent>
    </Popover>
  )
}
