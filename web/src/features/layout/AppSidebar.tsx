import type { ComponentType } from 'react'
import { Link, NavLink } from 'react-router-dom'
import {
  Compass,
  Heart,
  House,
  LogOut,
  MessageCircle,
  Settings,
  SquarePlus,
} from 'lucide-react'
import { Skeleton } from '@/components/ui/skeleton'
import { cn } from 'cn'
import type { User } from '../../api/types'
import { useUnreadMessages } from '../messages/useUnreadMessages'
import { useUnreadCount } from '../notifications/useUnreadCount'
import { useComposer } from '../posts/ComposerProvider'
import { useSettings } from '../settings/SettingsProvider'
import { UserAvatar } from '../users/UserAvatar'

type NavItem = {
  label: string
  icon: ComponentType<{ className?: string }>
  // A missing `to` is a section that does not exist yet. It is rendered
  // disabled rather than left out, so the shape of the app is visible and
  // adding the page later is one line here plus one route.
  //
  // Thiếu `to` nghĩa là phần đó chưa tồn tại. Nó được vẽ ở trạng thái vô hiệu
  // chứ không bị bỏ đi, để hình dáng của ứng dụng nhìn thấy được, và sau này
  // thêm trang chỉ là một dòng ở đây cộng một route.
  to?: string
}

const items: NavItem[] = [
  { label: 'Trang chủ', icon: House, to: '/' },
  { label: 'Khám phá', icon: Compass },
  { label: 'Tin nhắn', icon: MessageCircle, to: '/messages' },
  { label: 'Thông báo', icon: Heart, to: '/notifications' },
]

const row = 'flex h-11 w-full items-center gap-4 rounded-lg px-2.5 transition-colors'

// The label stays in the document at all times and only fades, rather than
// being added on hover. Two reasons: a screen reader can read it whether or
// not a pointer is anywhere near, and there is nothing to lay out when it
// appears, so the icons do not twitch as the rail opens.
//
// Nhãn luôn nằm trong tài liệu và chỉ mờ đi, chứ không phải tới lúc hover mới
// được thêm vào. Hai lý do: trình đọc màn hình đọc được nó bất kể con trỏ có
// ở gần hay không, và khi nó hiện ra thì không có gì phải dàn lại, nên các
// icon không bị giật lúc thanh mở.
const labelText =
  'truncate text-sm whitespace-nowrap opacity-0 transition-opacity duration-200 group-hover/rail:opacity-100 group-focus-within/rail:opacity-100'

export function AppSidebar({
  me,
  onLogout,
  loggingOut,
}: {
  me?: User
  onLogout: () => void
  loggingOut: boolean
}) {
  const openComposer = useComposer()
  const openSettings = useSettings()
  const unreadNotifications = useUnreadCount()
  const unreadMessages = useUnreadMessages()

  // Con số trên từng mục, theo đích của nó. Tin nhắn đếm số cuộc chưa đọc,
  // thông báo đếm số dòng — hai thứ khác nhau, mỗi bên tự hỏi server.
  //
  // The number on each item, by where it leads. Messages count unread
  // conversations, notifications count rows — two different things, each
  // asked of the server on its own.
  const badges: Record<string, number> = {
    '/messages': unreadMessages.data?.count ?? 0,
    '/notifications': unreadNotifications.data?.count ?? 0,
  }

  return (
    // The rail widens on hover, and on focus-within as well so that reaching
    // it with Tab opens it too — otherwise the names would be reachable only
    // with a pointer.
    //
    // It is position: fixed and the page reserves only the collapsed width,
    // so opening lays the rail over the content instead of pushing it. Making
    // room for the open width would reflow the whole page every time the
    // pointer crossed the edge of the screen.
    //
    // Thanh nở ra khi rê chuột, và cả khi focus-within, để đi bằng Tab cũng
    // mở được — nếu không thì chỉ có chuột mới đọc được tên các mục.
    //
    // Nó dùng position: fixed và trang chỉ chừa đúng bề rộng lúc thu gọn, nên
    // khi mở thanh đè lên nội dung chứ không đẩy nội dung đi. Chừa sẵn chỗ
    // cho bề rộng lúc mở sẽ khiến cả trang dàn lại mỗi lần con trỏ đi ngang
    // qua mép màn hình.
    <aside
      className={cn(
        'group/rail fixed inset-y-0 left-0 z-30 flex w-16 flex-col gap-1 overflow-hidden',
        'border-r border-border bg-background px-2 py-4',
        'transition-[width,box-shadow] duration-200 hover:w-60 hover:shadow-lg',
        'focus-within:w-60 focus-within:shadow-lg',

        // `dark` cùng `rail-surface`: cái thứ nhất bật các biến thể dark:
        // cho mọi thứ bên trong, cái thứ hai thay bảng màu xám trung tính
        // bằng xanh navy. Thiếu `dark` thì những component dùng dark: — như
        // Skeleton — sẽ vẽ phiên bản dành cho nền sáng lên một mặt tối.
        //
        // `isolate` tạo ngữ cảnh xếp lớp để hoa văn ::after lùi được ra sau
        // nội dung bằng -z-10 mà không chui xuống dưới cả nền của thanh.
        //
        // `dark` together with `rail-surface`: the first switches on the
        // dark: variants for everything inside, the second swaps the
        // neutral greys for navy. Without `dark`, components that use
        // dark: — Skeleton among them — would draw their light-surface
        // version on top of a dark one.
        //
        // `isolate` opens a stacking context so the ::after pattern can sit
        // behind the content with -z-10 without dropping below the rail's
        // own background.
        'dark rail-surface isolate',

        // Hoa văn lát kín cả thanh, như giấy dán tường.
        //
        // Phủ kín thì độ mờ phải thấp hơn nhiều so với một hoạ tiết lẻ ở
        // góc: 6% ở đây đọc ra đậm bằng khoảng 11% khi nó chỉ nằm một chỗ,
        // vì giờ nó nằm sau mọi dòng chữ chứ không riêng khoảng trống. Dựng
        // thử ở 5%, 6% và 8% thì 8% bắt đầu tranh chấp với nhãn.
        //
        // Ô lát rộng cố định 110px chứ không tính theo bề rộng thanh. Lấy
        // theo bề rộng thì hoạ tiết phình gấp gần bốn lần lúc thanh mở từ
        // 64px ra 240px, và một hoa văn đổi cỡ giữa chừng trông như lỗi.
        //
        // The motif tiles across the whole rail, like wallpaper.
        //
        // Covering everything needs a far lower opacity than a single
        // corner motif did: 6% here reads about as strong as 11% did when
        // it sat alone, because it is now behind every line of text rather
        // than only the empty space. Mocked at 5%, 6% and 8%; at 8% it
        // starts competing with the labels.
        //
        // The tile is a fixed 110px rather than a share of the rail. Tied
        // to the width it would swell almost fourfold as the rail opens
        // from 64px to 240px, and a pattern that changes size mid-gesture
        // looks like a fault.
        'after:pointer-events-none after:absolute after:-z-10 after:inset-0',
        'after:bg-[url(/rail-pattern.png)] after:bg-[length:110px_auto]',
        'after:bg-repeat after:opacity-[0.06]',
      )}
    >
      {/* Khối thương hiệu đổi hình khi thanh mở: thu gọn là dấu hiệu tròn
          nhỏ, mở rộng là cả tấm banner, thay luôn cho chữ "Social".

          Hai tấm ảnh cùng nằm trong DOM và chuyển bằng độ mờ chứ không
          bằng hidden/block. Đổi hiển thị là đổi tức thì, nên trong 200ms
          thanh đang giãn ra người dùng sẽ thấy banner bị kẹp trong một cột
          64px. Mờ dần thì hai bên giao nhau đúng lúc bề rộng đang chạy.

          Chiều cao chuyển cùng 200ms với bề rộng của thanh, nên cả hai là
          một động tác chứ không phải hai.

          The brand block changes shape as the rail opens: the small round
          mark when collapsed, the full banner when expanded, standing in
          for the "Social" wordmark as well.

          Both images stay in the DOM and swap by opacity rather than
          hidden/block. A display swap is instant, so for the 200ms the
          rail spends widening the banner would be seen crushed into a
          64px column. Fading crosses the two over while the width runs.

          The height transitions over the same 200ms as the rail's width,
          so the two read as one movement. */}
      <Link
        to="/"
        aria-label="Trang chủ"
        className={cn(
          'relative mb-3 block h-11 shrink-0 overflow-hidden rounded-lg',
          'transition-[height] duration-200',
          'group-hover/rail:h-32 group-focus-within/rail:h-32',
        )}
      >
        {/* Căn khớp với các icon bên dưới: px-2.5 của `row` cộng nửa chênh
            lệch giữa 28px và 24px.

            Lined up with the icons below: `row`'s px-2.5 plus half the
            difference between 28px and 24px. */}
        <img
          src="/logo.png"
          width={28}
          height={28}
          alt=""
          className={cn(
            'absolute top-2 left-2 size-7 transition-opacity duration-200',
            'group-hover/rail:opacity-0 group-focus-within/rail:opacity-0',
          )}
        />

        {/* object-cover chứ không phải contain: lúc thanh còn hẹp, khung
            này cao mà chưa rộng, nên contain sẽ bóp tấm ảnh lại thành một
            dải mỏng rồi mới bung ra. cover thì cắt bớt hai bên — một cú cắt
            trong lúc chuyển động dễ chịu hơn nhiều so với một cú bóp méo.

            alt mang tên trang vì banner này thay cho chữ "Social"; dấu hiệu
            nhỏ phía trên để alt rỗng để trình đọc màn hình không đọc hai
            lần.

            object-cover rather than contain: while the rail is still
            narrow this box is tall but not yet wide, so contain would
            squeeze the picture into a thin band before letting it out.
            cover crops the sides instead — a crop mid-movement is far
            easier on the eye than a squash.

            The alt carries the site name because this banner stands in for
            the "Social" wordmark; the small mark above is alt="" so a
            screen reader does not read it twice. */}
        <img
          src="/logo-banner.png"
          width={224}
          height={126}
          alt="Social"
          className={cn(
            'absolute inset-0 size-full object-cover opacity-0',
            'transition-opacity duration-200',
            'group-hover/rail:opacity-100 group-focus-within/rail:opacity-100',
          )}
        />
      </Link>

      <nav className="flex flex-1 flex-col gap-1">
        {items.map(({ label, icon: Icon, to }) =>
          to ? (
            <NavLink
              key={label}
              to={to}
              // Chỉ trang chủ cần khớp chính xác. /messages phải vẫn sáng khi
              // đang mở /messages/12.
              //
              // Only home needs an exact match. /messages has to stay lit
              // while /messages/12 is open.
              end={to === '/'}
              className={({ isActive }) => cn(row, 'hover:bg-muted', isActive && 'bg-muted font-semibold')}
            >
              <span className="relative grid size-6 shrink-0 place-items-center">
                <Icon className="size-6" />
                {/* Huy hiệu gắn vào icon chứ không gắn vào hàng: thanh bên
                    thu gọn chỉ còn mỗi icon, nên con số phải đi theo icon
                    thì mới nhìn thấy lúc thanh đang đóng.

                    99+ vì một ô tròn phình ra theo con số sẽ xô lệch cả hàng
                    icon, mà sau khoảng ấy thì con số chính xác cũng không
                    nói thêm được gì.

                    The badge hangs off the icon rather than the row: the
                    rail collapses to icons only, so the number has to travel
                    with the icon to be visible while it is closed.

                    99+ because a pill that grows with the number would shove
                    the icon column sideways, and past that point the exact
                    figure says nothing more. */}
                {(badges[to] ?? 0) > 0 && (
                  <span className="absolute -top-1 -right-2 grid h-4 min-w-4 place-items-center rounded-full bg-destructive px-1 text-[10px] font-semibold text-white">
                    {badges[to] > 99 ? '99+' : badges[to]}
                  </span>
                )}
              </span>
              <span className={labelText}>{label}</span>
            </NavLink>
          ) : (
            <button
              key={label}
              type="button"
              disabled
              title={`${label} — sắp có`}
              className={cn(row, 'cursor-not-allowed text-muted-foreground opacity-50')}
            >
              <Icon className="size-6 shrink-0" />
              <span className={labelText}>{label}</span>
            </button>
          ),
        )}

        {/* "Tạo" mở hộp thoại chứ không chuyển trang, nên nó không nằm trong
            mảng items vốn chỉ mô tả các đích điều hướng.

            "Tạo" opens a dialog instead of navigating, so it is not in the
            items array, which only describes navigation targets. */}
        <button type="button" onClick={openComposer} className={cn(row, 'hover:bg-muted')}>
          <SquarePlus className="size-6 shrink-0" />
          <span className={labelText}>Tạo bài viết</span>
        </button>
      </nav>

      <div className="flex flex-col gap-1">
        {me ? (
          <NavLink
            to={`/users/${me.id}`}
            className={({ isActive }) => cn(row, 'hover:bg-muted', isActive && 'bg-muted font-semibold')}
          >
            <UserAvatar user={me} className="size-6 shrink-0 text-[10px]" />
            <span className={labelText}>Trang cá nhân</span>
          </NavLink>
        ) : (
          <div className={row}>
            <Skeleton className="size-6 shrink-0 rounded-full" />
            <Skeleton className={cn(labelText, 'h-4 w-24')} />
          </div>
        )}

        <button type="button" onClick={() => openSettings()} className={cn(row, 'hover:bg-muted')}>
          <Settings className="size-6 shrink-0" />
          <span className={labelText}>Cài đặt</span>
        </button>

        <button
          type="button"
          onClick={onLogout}
          disabled={loggingOut}
          className={cn(row, 'hover:bg-muted disabled:opacity-40')}
        >
          <LogOut className="size-6 shrink-0" />
          <span className={labelText}>Đăng xuất</span>
        </button>
      </div>
    </aside>
  )
}
