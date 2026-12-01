import { useState } from 'react'
import { useNavigate } from 'react-router-dom'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Loader2 } from 'lucide-react'
import { Button } from '@/components/ui/button'
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
} from '@/components/ui/dialog'
import { Input } from '@/components/ui/input'
import { post } from '../../api/client'
import type { Conversation, MentionedUser } from '../../api/types'
import { PeoplePicker } from './PeoplePicker'

// Tính cả người tạo. / The creator counts too.
const MAX_MEMBERS = 20

export function CreateGroupDialog({ open, onOpenChange }: { open: boolean; onOpenChange: (open: boolean) => void }) {
  const navigate = useNavigate()
  const queryClient = useQueryClient()
  const [name, setName] = useState('')
  const [people, setPeople] = useState<MentionedUser[]>([])

  const create = useMutation({
    mutationFn: () =>
      post<Conversation>('/v1/conversations/group', {
        name: name.trim(),
        member_ids: people.map((p) => p.id),
      }),
    onSuccess: (conversation) => {
      void queryClient.invalidateQueries({ queryKey: ['conversations'] })
      onOpenChange(false)
      setName('')
      setPeople([])
      navigate(`/messages/${conversation.id}`)
    },
  })

  const ready = name.trim().length > 0 && name.trim().length <= 100 && people.length > 0

  return (
    <Dialog open={open} onOpenChange={onOpenChange}>
      <DialogContent>
        <DialogHeader>
          <DialogTitle>Tạo nhóm</DialogTitle>
          <DialogDescription>
            Chỉ thêm được những người theo dõi nhau với bạn. Tối đa {MAX_MEMBERS} người, tính cả bạn.
          </DialogDescription>
        </DialogHeader>

        <form
          className="space-y-4"
          onSubmit={(event) => {
            event.preventDefault()
            if (ready) create.mutate()
          }}
        >
          <Input
            value={name}
            onChange={(event) => setName(event.target.value)}
            maxLength={100}
            placeholder="Tên nhóm"
            aria-label="Tên nhóm"
            autoFocus
          />

          <PeoplePicker selected={people} onChange={setPeople} max={MAX_MEMBERS - 1} />

          {create.isError && <p className="text-sm text-destructive">{create.error.message}</p>}

          <DialogFooter>
            <Button type="button" variant="ghost" onClick={() => onOpenChange(false)}>
              Huỷ
            </Button>
            <Button type="submit" disabled={!ready || create.isPending}>
              {create.isPending && <Loader2 className="animate-spin" />}
              Tạo nhóm{people.length > 0 && ` (${people.length + 1} người)`}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  )
}
