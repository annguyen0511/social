import { Fragment, type ComponentType, type ReactNode } from 'react'
import { Link, NavLink } from 'react-router-dom'
import { Compass, Heart, House, LogOut, MessageCircle, Settings, SquarePlus } from 'lucide-react'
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

const row = 'flex h-11 w-full items-center gap-4 rounded-lg px-3 text-left text-sm transition-colors'

// Icon luôn ở đó; mở thanh thì tên hiện ra bên cạnh. Tên luôn nằm trong DOM
// và chỉ đổi độ mờ, nên trình đọc màn hình lúc nào cũng đọc được, và không
// có gì phải dàn lại khi thanh mở.
//
// The icon is always there; opening the rail brings the name in beside it.
// The name stays in the DOM and only changes opacity, so a screen reader can
// always read it, and nothing has to be laid out again as the rail opens.
const fadeOut =
  'transition-opacity duration-200 group-hover/rail:opacity-0 group-focus-within/rail:opacity-0'
const fadeIn =
  'opacity-0 transition-opacity duration-200 group-hover/rail:opacity-100 group-focus-within/rail:opacity-100'

/**
 * One rail entry: the icon, with the count hanging off it so it shows on the
 * closed rail too, and the name for the open one.
 *
 * 99+ because past that point the exact figure says nothing more, and a pill
 * that grows with it would shove the icon column sideways.
 *
 * Một mục trên thanh: icon, với con số treo trên icon để thanh đóng cũng thấy,
 * và tên cho lúc thanh mở.
 *
 * 99+ vì sau khoảng ấy con số chính xác không nói thêm được gì, mà một ô phình
 * theo con số sẽ xô lệch cột icon.
 */
function Entry({ icon, label, badge = 0 }: { icon: ReactNode; label: string; badge?: number }) {
  return (
    <>
      <span className="relative grid size-6 shrink-0 place-items-center">
        {icon}
        {badge > 0 && (
          <span className="absolute -top-1 -right-2 grid h-4 min-w-4 place-items-center rounded-full bg-destructive px-1 text-[10px] font-semibold text-white">
            {badge > 99 ? '99+' : badge}
          </span>
        )}
      </span>
      <span className={cn('truncate whitespace-nowrap', fadeIn)}>{label}</span>
    </>
  )
}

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
    // Thanh nở ra khi rê chuột, và cả khi focus-within, để đi bằng Tab cũng
    // mở được.
    //
    // Nó dùng position: fixed và trang chỉ chừa đúng bề rộng lúc thu gọn, nên
    // khi mở thanh đè lên nội dung chứ không đẩy nội dung đi. Chừa sẵn chỗ
    // cho bề rộng lúc mở sẽ khiến cả trang dàn lại mỗi lần con trỏ đi ngang
    // qua mép màn hình.
    //
    // The rail widens on hover, and on focus-within as well so that reaching
    // it with Tab opens it too.
    //
    // It is position: fixed and the page reserves only the collapsed width,
    // so opening lays the rail over the content instead of pushing it. Making
    // room for the open width would reflow the whole page every time the
    // pointer crossed the edge of the screen.
    <aside
      className={cn(
        'group/rail fixed inset-y-0 left-0 z-30 flex w-16 flex-col gap-1 overflow-hidden',
        'border-r border-border bg-background px-2 py-4 text-foreground',
        'transition-[width,box-shadow] duration-200 hover:w-60 hover:shadow-lg',
        'focus-within:w-60 focus-within:shadow-lg',
      )}
    >
      {/* Thanh đóng là dấu hiệu, thanh mở là cả logo chữ. Logo chữ bắt đầu
          bằng chính dấu hiệu đó và hai ảnh cùng cao 24px, cùng mép trái với
          cột icon bên dưới, nên lúc chuyển chỉ thấy phần chữ hiện ra.

          Mỗi ảnh có hai bản, đen cho giao diện sáng và trắng cho giao diện
          tối, vì logo là ảnh chứ không phải chữ nên không tự đổi màu theo.

          The closed rail shows the mark, the open one the full lockup. The
          lockup starts with that same mark, and both are 24px tall on the
          icon column's left edge, so the swap reads as the words appearing.

          Each comes in two, black for the light theme and white for the dark
          one, since a picture does not follow the text colour on its own. */}
      <Link to="/" aria-label="kanu-social" className="relative mb-4 block h-11 shrink-0 rounded-lg">
        {(['black', 'white'] as const).map((ink) => (
          <Fragment key={ink}>
            <img
              src={`/brand-icon-${ink}.png`}
              alt=""
              width={24}
              height={25}
              className={cn('absolute top-2.5 left-3 h-6 w-auto', ink === 'black' ? 'dark:hidden' : 'hidden dark:block', fadeOut)}
            />
            <img
              src={`/brand-lockup-${ink}.png`}
              alt=""
              width={178}
              height={24}
              className={cn(
                'absolute top-2.5 left-3 h-6 w-auto max-w-none',
                ink === 'black' ? 'dark:hidden' : 'hidden dark:block',
                fadeIn,
              )}
            />
          </Fragment>
        ))}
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
              <Entry icon={<Icon className="size-6" />} label={label} badge={badges[to]} />
            </NavLink>
          ) : (
            <button
              key={label}
              type="button"
              disabled
              title={`${label} — sắp có`}
              className={cn(row, 'cursor-not-allowed text-muted-foreground opacity-50')}
            >
              <Entry icon={<Icon className="size-6" />} label={label} />
            </button>
          ),
        )}

        {/* "Tạo" mở hộp thoại chứ không chuyển trang, nên nó không nằm trong
            mảng items vốn chỉ mô tả các đích điều hướng.

            "Tạo" opens a dialog instead of navigating, so it is not in the
            items array, which only describes navigation targets. */}
        <button type="button" onClick={openComposer} className={cn(row, 'hover:bg-muted')}>
          <Entry icon={<SquarePlus className="size-6" />} label="Tạo bài viết" />
        </button>
      </nav>

      <div className="flex flex-col gap-1">
        {me ? (
          <NavLink
            to={`/users/${me.id}`}
            className={({ isActive }) => cn(row, 'hover:bg-muted', isActive && 'bg-muted font-semibold')}
          >
            <Entry icon={<UserAvatar user={me} className="size-6 text-[10px]" />} label="Trang cá nhân" />
          </NavLink>
        ) : (
          <div className={row}>
            <Skeleton className="size-6 shrink-0 rounded-full" />
          </div>
        )}

        <button type="button" onClick={() => openSettings()} className={cn(row, 'hover:bg-muted')}>
          <Entry icon={<Settings className="size-6" />} label="Cài đặt" />
        </button>

        <button
          type="button"
          onClick={onLogout}
          disabled={loggingOut}
          className={cn(row, 'hover:bg-muted disabled:opacity-40')}
        >
          <Entry icon={<LogOut className="size-6" />} label="Đăng xuất" />
        </button>
      </div>
    </aside>
  )
}
