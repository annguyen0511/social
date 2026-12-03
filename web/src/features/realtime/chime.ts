/**
 * The "ting" for a message that arrives while you are looking elsewhere.
 *
 * The sound is made with the Web Audio API rather than an audio file: two
 * short sine notes need no download, and nothing can fail to load.
 *
 * Tiếng "ting" cho tin nhắn tới khi bạn đang nhìn chỗ khác.
 *
 * Âm thanh tạo bằng Web Audio API chứ không dùng file: hai nốt sine ngắn
 * không phải tải gì, và không có gì có thể tải hỏng.
 */

let audio: AudioContext | null = null

/**
 * Browsers keep sound locked until the person has interacted with the page,
 * and an AudioContext made before that starts out silenced. So it is made on
 * the first click or key press, and from then on it may play even while the
 * tab is in the background — which is exactly when it is needed.
 *
 * Trình duyệt khoá âm thanh cho tới khi người dùng tương tác với trang, và
 * một AudioContext tạo trước lúc đó sẽ bị câm. Nên nó được tạo ở cú bấm hay
 * phím đầu tiên, và từ đó nó được phát cả khi tab đang ở nền — đúng lúc cần.
 */
export function unlockChime(): () => void {
  const unlock = () => {
    if (!audio && typeof AudioContext !== 'undefined') audio = new AudioContext()
    void audio?.resume()
  }
  window.addEventListener('pointerdown', unlock)
  window.addEventListener('keydown', unlock)
  return () => {
    window.removeEventListener('pointerdown', unlock)
    window.removeEventListener('keydown', unlock)
  }
}

async function play() {
  if (!audio) return
  // Máy ngủ dậy hay hệ điều hành đổi thiết bị âm thanh có thể làm nó tạm
  // dừng. Trang đã từng được tương tác nên được phép bật lại mà không cần
  // thêm cú bấm nào.
  //
  // Waking from sleep or the OS switching audio devices can suspend it. The
  // page has already been interacted with, so it may resume without another
  // click.
  if (audio.state !== 'running') {
    try {
      await audio.resume()
    } catch {
      return
    }
  }
  const now = audio.currentTime
  // Hai nốt đi lên (A5 rồi E6): đủ để nghe ra là tin nhắn, đủ ngắn để không phiền.
  // Two rising notes (A5 then E6): enough to tell it is a message, short enough not to grate.
  for (const [frequency, at] of [
    [880, 0],
    [1318.5, 0.11],
  ]) {
    const osc = audio.createOscillator()
    const gain = audio.createGain()
    osc.type = 'sine'
    osc.frequency.value = frequency
    gain.gain.setValueAtTime(0.0001, now + at)
    gain.gain.exponentialRampToValueAtTime(0.2, now + at + 0.01)
    gain.gain.exponentialRampToValueAtTime(0.0001, now + at + 0.3)
    osc.connect(gain).connect(audio.destination)
    osc.start(now + at)
    osc.stop(now + at + 0.32)
  }
}

// Tin cuối cùng đã được "nhận" bởi một tab nào đó, dùng chung giữa các tab.
// The last message some tab has claimed, shared between tabs.
const CLAIM_KEY = 'chime.last'

// Tab không được nhìn chờ chừng này trước khi kêu, để tab đang được nhìn kịp nhận trước.
// A tab not being looked at waits this long before chiming, so one that is can claim first.
const AWAY_DELAY_MS = 300

// "Đang được nhìn" là vừa hiện vừa có focus. Chỉ xét hiện thôi là chưa đủ: một
// cửa sổ trình duyệt để cạnh một ứng dụng khác vẫn "hiện", dù bạn đang làm
// việc ở ứng dụng kia.
//
// "Being looked at" is visible and focused. Visible alone is not enough: a
// browser window left beside another app is still "visible" while you are
// working in that other app.
const attended = () => document.visibilityState === 'visible' && document.hasFocus()

// Đọc rồi ghi id đã nhận; trả về true nếu tab này là tab nhận được. Ghi đè số
// lớn hơn mới tính, nên tin cũ tới muộn không làm kêu lại.
// Reads then writes the claimed id; true if this tab got it. Only a larger id
// counts, so a late old message cannot chime again.
function claim(messageID: number): boolean {
  try {
    if (Number(localStorage.getItem(CLAIM_KEY)) >= messageID) return false
    localStorage.setItem(CLAIM_KEY, String(messageID))
  } catch {
    // Không có localStorage thì mỗi tab tự quyết; tệ nhất là kêu hai lần.
    // Without localStorage each tab decides alone; at worst it chimes twice.
  }
  return true
}

/**
 * Chimes once for a new message from someone else, unless one of your tabs
 * is being looked at — visible and focused.
 *
 * Every open tab receives the same event. A tab being looked at claims the
 * message silently — you are already there, and the inbox updates in front
 * of you. Any other tab waits a moment, then claims and chimes only if
 * nobody has.
 * The Web Locks API makes the read-then-write of the claim one step across
 * tabs, so two hidden tabs cannot both win.
 *
 * Kêu một lần cho tin mới từ người khác, trừ khi có một tab của bạn đang được
 * nhìn — vừa hiện vừa có focus.
 *
 * Mọi tab đang mở đều nhận cùng một sự kiện. Tab đang được nhìn nhận tin đó
 * trong im lặng — bạn đang ở đó rồi, hộp thư cập nhật ngay trước mắt. Các tab
 * khác chờ một chút, rồi chỉ nhận và kêu nếu chưa ai nhận. Web Locks API biến việc đọc
 * rồi ghi thành một bước duy nhất giữa các tab, nên hai tab ẩn không thể cùng
 * thắng.
 */
export function chimeFor(messageID: number) {
  const decide = () => {
    const mine = claim(messageID)
    if (mine && !attended()) void play()
  }
  const locked = () =>
    navigator.locks ? void navigator.locks.request('chime', decide).catch(() => {}) : decide()

  if (attended()) locked()
  else setTimeout(locked, AWAY_DELAY_MS)
}
