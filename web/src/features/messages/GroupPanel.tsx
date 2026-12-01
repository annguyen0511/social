import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Crown, Loader2, LogOut, Pencil, UserMinus, UserPlus } from 'lucide-react'
import {
  AlertDialog,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogDescription,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
} from '@/components/ui/alert-dialog'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { del, get, patch, post } from '../../api/client'
import type { Conversation, Member, MentionedUser } from '../../api/types'
import { UserAvatar } from '../users/UserAvatar'
import { membersKey } from './cache'
import { OnlineDot } from './OnlineDot'
import { PeoplePicker } from './PeoplePicker'

const MAX_MEMBERS = 20

/**
 * Everything about a group that is not its messages: the name, who is in it,
 * adding and removing people, and leaving.
 *
 * The buttons follow the server's rules rather than invent their own: anyone
 * renames and adds, only the owner removes. The server checks all of it again
 * — hiding a button is a matter of interface, not of security.
 *
 * Mọi thứ của một nhóm ngoài tin nhắn: tên, ai đang ở trong, thêm và xoá
 * người, và rời nhóm.
 *
 * Các nút đi theo đúng luật của server chứ không tự đặt luật riêng: ai cũng
 * đổi tên và thêm người được, chỉ trưởng nhóm mới xoá người. Server vẫn kiểm
 * lại tất cả — giấu một cái nút là chuyện giao diện, không phải chuyện bảo
 * mật.
 */
export function GroupPanel({
  conversation,
  meID,
  open,
  onOpenChange,
}: {
  conversation: Conversation
  meID?: number
  open: boolean
  onOpenChange: (open: boolean) => void
}) {
  const queryClient = useQueryClient()
  const navigate = useNavigate()
  const [renaming, setRenaming] = useState(false)
  const [name, setName] = useState(conversation.name)
  const [adding, setAdding] = useState(false)
  const [people, setPeople] = useState<MentionedUser[]>([])
  const [leaving, setLeaving] = useState(false)

  const members = useQuery({
    queryKey: membersKey(conversation.id),
    queryFn: ({ signal }) => get<Member[]>(`/v1/conversations/${conversation.id}/members`, signal),
    enabled: open,
  })

  // Mọi thay đổi đều để lại một dòng hệ thống trong khung chat và đổi hộp
  // thư, nên làm mới cả cây ['conversations'] thay vì vá từng chỗ.
  //
  // Every change leaves a system line in the chat and moves the inbox, so the
  // whole ['conversations'] tree is refreshed rather than patched piecemeal.
  const refresh = () => queryClient.invalidateQueries({ queryKey: ['conversations'] })

  const rename = useMutation({
    mutationFn: () => patch<Conversation>(`/v1/conversations/${conversation.id}`, { name: name.trim() }),
    onSuccess: () => {
      setRenaming(false)
      void refresh()
    },
  })

  const add = useMutation({
    mutationFn: () =>
      post(`/v1/conversations/${conversation.id}/members`, { user_ids: people.map((p) => p.id) }),
    onSuccess: () => {
      setAdding(false)
      setPeople([])
      void refresh()
    },
  })

  const remove = useMutation({
    mutationFn: (userID: number) => del(`/v1/conversations/${conversation.id}/members/${userID}`),
    onSuccess: () => void refresh(),
  })

  const leave = useMutation({
    mutationFn: () => post(`/v1/conversations/${conversation.id}/leave`),
    onSuccess: () => {
      // Xoá luôn cache của nhóm này: từ giờ không còn đọc được nó nữa.
      // Drop this group's cache too: it can no longer be read from now on.
      queryClient.removeQueries({ queryKey: ['conversations', conversation.id] })
      queryClient.removeQueries({ queryKey: ['messages', conversation.id] })
      void refresh()
      onOpenChange(false)
      navigate('/messages')
    },
  })

  const owner = conversation.my_role === 'owner'
  const list = members.data ?? []
  const room = MAX_MEMBERS - list.length

  return (
    <>
      <Dialog open={open} onOpenChange={onOpenChange}>
        <DialogContent className="max-h-[85dvh] overflow-y-auto">
          <DialogHeader>
            <DialogTitle>Thông tin nhóm</DialogTitle>
            <DialogDescription>
              {conversation.member_count}/{MAX_MEMBERS} thành viên
            </DialogDescription>
          </DialogHeader>

          {renaming ? (
            <form
              className="flex gap-2"
              onSubmit={(event) => {
                event.preventDefault()
                if (name.trim()) rename.mutate()
              }}
            >
              <Input value={name} onChange={(e) => setName(e.target.value)} maxLength={100} autoFocus aria-label="Tên nhóm" />
              <Button type="submit" size="sm" disabled={!name.trim() || rename.isPending}>
                {rename.isPending && <Loader2 className="animate-spin" />}
                Lưu
              </Button>
              <Button type="button" size="sm" variant="ghost" onClick={() => setRenaming(false)}>
                Huỷ
              </Button>
            </form>
          ) : (
            <div className="flex items-center justify-between gap-2">
              <p className="truncate font-semibold">{conversation.name}</p>
              <Button
                variant="ghost"
                size="sm"
                onClick={() => {
                  setName(conversation.name)
                  setRenaming(true)
                }}
              >
                <Pencil />
                Đổi tên
              </Button>
            </div>
          )}
          {rename.isError && <p className="text-sm text-destructive">{rename.error.message}</p>}

          {adding ? (
            <div className="space-y-3 rounded-lg border border-border p-3">
              <PeoplePicker selected={people} onChange={setPeople} exclude={list.map((m) => m.id)} max={room} />
              {add.isError && <p className="text-sm text-destructive">{add.error.message}</p>}
              <div className="flex justify-end gap-2">
                <Button variant="ghost" size="sm" onClick={() => setAdding(false)}>
                  Huỷ
                </Button>
                <Button size="sm" disabled={people.length === 0 || add.isPending} onClick={() => add.mutate()}>
                  {add.isPending && <Loader2 className="animate-spin" />}
                  Thêm {people.length > 0 && people.length}
                </Button>
              </div>
            </div>
          ) : (
            <Button variant="outline" size="sm" disabled={room <= 0} onClick={() => setAdding(true)}>
              <UserPlus />
              {room > 0 ? 'Thêm thành viên' : 'Nhóm đã đủ 20 người'}
            </Button>
          )}

          <ul className="space-y-1">
            {list.map((m) => (
              <li key={m.id} className="flex items-center gap-3 rounded-lg p-1.5">
                <span className="relative shrink-0">
                  <UserAvatar user={m} className="size-9" />
                  {m.online && <OnlineDot className="size-2.5" />}
                </span>
                <div className="min-w-0 flex-1">
                  <p className="flex items-center gap-1.5 truncate text-sm font-medium">
                    {m.first_name} {m.last_name}
                    {m.id === meID && <span className="text-muted-foreground">(bạn)</span>}
                    {m.role === 'owner' && (
                      <Crown className="size-3.5 text-amber-500" aria-label="Trưởng nhóm" />
                    )}
                  </p>
                  <p className="truncate text-xs text-muted-foreground">@{m.username}</p>
                </div>
                {owner && m.id !== meID && (
                  <Button
                    variant="ghost"
                    size="icon-sm"
                    aria-label={`Xoá ${m.username} khỏi nhóm`}
                    disabled={remove.isPending}
                    onClick={() => remove.mutate(m.id)}
                  >
                    <UserMinus />
                  </Button>
                )}
              </li>
            ))}
          </ul>
          {remove.isError && <p className="text-sm text-destructive">{remove.error.message}</p>}

          <Button variant="destructive" size="sm" onClick={() => setLeaving(true)}>
            <LogOut />
            Rời nhóm
          </Button>
        </DialogContent>
      </Dialog>

      <AlertDialog open={leaving} onOpenChange={setLeaving}>
        <AlertDialogContent>
          <AlertDialogHeader>
            <AlertDialogTitle>Rời nhóm “{conversation.name}”?</AlertDialogTitle>
            <AlertDialogDescription>
              Sau khi rời, bạn sẽ không đọc lại được tin nhắn của nhóm, kể cả tin cũ.
              {owner && ' Quyền trưởng nhóm sẽ chuyển cho người đã ở trong nhóm lâu nhất.'}
            </AlertDialogDescription>
          </AlertDialogHeader>
          {leave.isError && <p className="text-sm text-destructive">{leave.error.message}</p>}
          <AlertDialogFooter>
            <AlertDialogCancel disabled={leave.isPending}>Huỷ</AlertDialogCancel>
            <Button variant="destructive" disabled={leave.isPending} onClick={() => leave.mutate()}>
              {leave.isPending && <Loader2 className="animate-spin" />}
              Rời nhóm
            </Button>
          </AlertDialogFooter>
        </AlertDialogContent>
      </AlertDialog>
    </>
  )
}
