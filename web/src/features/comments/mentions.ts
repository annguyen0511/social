import type { MentionedUser } from '../../api/types'

// Khớp từng ký tự với model.UsernamePattern phía server. Lệch nhau thì sẽ
// có cái tên gửi lên thành mention thật mà ở đây không vẽ ra đường dẫn, hoặc
// ngược lại — cả hai đều là lỗi câm.
//
// Matches model.UsernamePattern on the server, character for character.
// Drift and a name will become a real mention on the way up while drawing no
// link here, or the other way round — both silent bugs.
export const USERNAME_PATTERN = '[A-Za-z0-9._]{2,30}'

// (^|[^\w.@]) giữ cho a@b.com không đọc thành nhắc "b.com". Nhóm bọc ngoài
// được giữ lại trong kết quả split, nên phần ký tự đứng trước không bị nuốt
// mất khi tách chuỗi.
//
// (^|[^\w.@]) keeps a@b.com from reading as a mention of "b.com". The outer
// group is captured so the character before it survives the split instead of
// being swallowed.
const tokenRe = new RegExp(`(^|[^\\w.@])@(${USERNAME_PATTERN})`, 'g')

export type Piece = { text: string; mention?: MentionedUser }

/**
 * Splits a body into plain runs and the mentions inside it.
 *
 * Only names the server actually resolved become links. A name typed by hand
 * that nobody may mention stays plain text, exactly as the author wrote it,
 * because that is what the server stored — and a link to a person who was
 * never really mentioned would be a lie about who is in the conversation.
 *
 * Cắt một đoạn nội dung thành các khúc chữ thường và những lần nhắc tên bên
 * trong nó.
 *
 * Chỉ những cái tên mà server đã thật sự tra ra mới thành đường dẫn. Một cái
 * tên gõ tay mà không ai được nhắc thì vẫn là chữ thường, đúng như tác giả
 * đã viết, vì đó là thứ server đã lưu — mà một đường dẫn tới người chưa từng
 * thật sự được nhắc là một lời nói dối về việc ai đang có mặt trong cuộc trò
 * chuyện.
 */
export function splitMentions(content: string, mentions: MentionedUser[]): Piece[] {
  if (mentions.length === 0) return [{ text: content }]

  const byName = new Map(mentions.map((m) => [m.username, m]))
  const pieces: Piece[] = []
  let at = 0

  for (const match of content.matchAll(tokenRe)) {
    const [, before, raw] = match

    // Cắt dấu chấm ở cuối, y như parseMentions phía server: "cảm ơn @bob."
    // là nhắc bob chứ không phải "bob.". Thiếu bước này thì server lưu một
    // lần nhắc mà màn hình không bao giờ vẽ ra đường dẫn cho nó.
    //
    // Trailing dots are trimmed exactly as the server's parseMentions does:
    // "cảm ơn @bob." mentions bob, not "bob.". Without this the server
    // stores a mention the screen never draws a link for.
    const name = raw.replace(/\.+$/, '')
    const mention = name.length >= 2 ? byName.get(name) : undefined
    if (!mention) continue

    const start = (match.index ?? 0) + before.length
    if (start > at) pieces.push({ text: content.slice(at, start) })
    pieces.push({ text: `@${name}`, mention })
    // Dừng ngay sau cái tên, không phải sau cả khúc khớp: những dấu chấm
    // vừa cắt bỏ vẫn là chữ của câu và phải hiện ra.
    //
    // Stops right after the name rather than after the whole match: the
    // dots just trimmed are still part of the sentence and must appear.
    at = start + 1 + name.length
  }

  if (at < content.length) pieces.push({ text: content.slice(at) })
  return pieces
}

/**
 * Finds the @word the caret is sitting in, if any.
 *
 * Read backwards from the caret rather than scanning the whole string,
 * because people edit in the middle of a sentence as often as they type at
 * the end — a regex over the whole body would offer suggestions for a name
 * written three lines ago.
 *
 * Tìm cái @từ mà con trỏ đang nằm trong, nếu có.
 *
 * Dò ngược từ vị trí con trỏ chứ không quét cả chuỗi, vì người ta sửa ở giữa
 * câu cũng nhiều như gõ ở cuối — một regex trên cả nội dung sẽ gợi ý cho một
 * cái tên viết từ ba dòng trước.
 */
export function mentionAtCaret(
  value: string,
  caret: number,
): { query: string; from: number } | null {
  let i = caret
  while (i > 0 && /[A-Za-z0-9._]/.test(value[i - 1])) i--

  // Phải có dấu @ ngay trước khúc đó, và trước dấu @ phải là đầu chuỗi hoặc
  // một ký tự không thuộc tên — nếu không thì đây là phần đuôi của địa chỉ
  // email chứ không phải một lần nhắc.
  //
  // There has to be an @ immediately before that run, and before the @
  // either the start of the string or a character no name may contain —
  // otherwise this is the tail of an email address, not a mention.
  if (i === 0 || value[i - 1] !== '@') return null
  const before = i >= 2 ? value[i - 2] : ''
  if (before !== '' && /[\w.@]/.test(before)) return null

  const query = value.slice(i, caret)
  if (query.length > 30) return null
  return { query, from: i - 1 }
}

/**
 * Replaces the @word under the caret with a chosen username, and says where
 * the caret should land afterwards.
 *
 * Thay cái @từ dưới con trỏ bằng username đã chọn, và cho biết con trỏ nên
 * dừng ở đâu sau đó.
 */
export function applyMention(
  value: string,
  caret: number,
  from: number,
  username: string,
): { value: string; caret: number } {
  // Khoảng trắng đi kèm là có chủ đích: chọn xong là gõ tiếp được ngay,
  // không phải tự bấm dấu cách, mà thiếu nó thì chữ tiếp theo sẽ dính vào
  // tên và làm hỏng chính lần nhắc vừa chọn.
  //
  // Nhưng chỉ thêm khi phía sau chưa có sẵn khoảng trắng — chọn một cái tên
  // ở giữa câu mà cứ thêm thì sẽ để lại hai dấu cách dính nhau.
  //
  // The trailing space is deliberate: picking a name leaves you able to keep
  // typing, and without it the next character would run into the name and
  // break the very mention that was just chosen.
  //
  // It is only added when nothing follows or what follows is not already a
  // space — picking a name mid-sentence would otherwise leave a double gap.
  const next = value.slice(caret)
  const hasSpace = /^[^\S\n]/.test(next)
  const inserted = hasSpace ? `@${username}` : `@${username} `

  return {
    value: value.slice(0, from) + inserted + next,
    // Con trỏ phải đứng SAU khoảng trắng, dù khoảng trắng đó là mới chèn hay
    // vốn đã có. Dừng ngay sau cái tên thì ký tự gõ tiếp sẽ dính vào nó và
    // phá chính lần nhắc vừa chọn.
    //
    // The caret goes AFTER the space, whether it was just inserted or was
    // already there. Stopping right after the name would let the next
    // keystroke run into it and break the very mention just chosen.
    caret: from + inserted.length + (hasSpace ? 1 : 0),
  }
}
