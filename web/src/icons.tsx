import { useId, type ReactNode } from 'react'

// The icons of the UI: strokes on a 24 by 24 grid, in the color of the text
// around them. Modules draw their own with Icon.

export function Icon({ size = 16, children }: { size?: number; children: ReactNode }) {
  return (
    <svg
      viewBox="0 0 24 24"
      width={size}
      height={size}
      aria-hidden="true"
      className="icon"
      fill="none"
      stroke="currentColor"
      strokeWidth="2"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      {children}
    </svg>
  )
}

export type Size = { size?: number }

export const PlusIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M12 5v14M5 12h14" />
  </Icon>
)

export const CloseIcon = ({ size = 18 }: Size) => (
  <Icon size={size}>
    <path d="M6 6l12 12M18 6L6 18" />
  </Icon>
)

export const GearIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path
      strokeWidth="1.7"
      d="M12 15.5a3.5 3.5 0 1 0 0-7 3.5 3.5 0 0 0 0 7Z M19.4 13.5l1.6 1.2-2 3.4-1.9-.7a7.6 7.6 0 0 1-2.1 1.2L14.7 21h-4l-.3-2.4a7.6 7.6 0 0 1-2.1-1.2l-1.9.7-2-3.4 1.6-1.2a7.7 7.7 0 0 1 0-2.4L3.4 9.9l2-3.4 1.9.7a7.6 7.6 0 0 1 2.1-1.2L9.7 3.6h4l.3 2.4a7.6 7.6 0 0 1 2.1 1.2l1.9-.7 2 3.4-1.6 1.2a7.7 7.7 0 0 1 0 2.4Z"
    />
  </Icon>
)

export const OfficeIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M12 3l9 5-9 5-9-5 9-5z" />
    <path d="M3 8v8l9 5 9-5V8" />
  </Icon>
)

export const MemoryIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M9 18h6M10 21h4" />
    <path d="M12 3a6 6 0 0 0-3.6 10.8c.7.5 1.1 1.3 1.1 2.1v.1h5v-.1c0-.8.4-1.6 1.1-2.1A6 6 0 0 0 12 3z" />
  </Icon>
)

export const UsersIcon = ({ size }: Size) => (
  <Icon size={size}>
    <circle cx="9" cy="8" r="3.5" />
    <path d="M2.5 20a6.5 6.5 0 0 1 13 0M16 4.5a3.5 3.5 0 0 1 0 7M18 14a6.5 6.5 0 0 1 3.5 6" />
  </Icon>
)

export const UserIcon = ({ size }: Size) => (
  <Icon size={size}>
    <circle cx="12" cy="8" r="4" />
    <path d="M4.5 21a7.5 7.5 0 0 1 15 0" />
  </Icon>
)

export const KeyIcon = ({ size }: Size) => (
  <Icon size={size}>
    <circle cx="8" cy="15" r="4" />
    <path d="M10.8 12.2L20 3M16 7l3 3M14 9l2 2" />
  </Icon>
)

export const BuildingIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M4 21V5.5A1.5 1.5 0 0 1 5.5 4h8A1.5 1.5 0 0 1 15 5.5V21M15 10h3.5a1.5 1.5 0 0 1 1.5 1.5V21M2.5 21h19M8 8h3M8 12h3M8 16h3" />
  </Icon>
)

export const AlertIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M12 3 2 20h20L12 3z" />
    <path d="M12 10v4M12 17h0" />
  </Icon>
)

export const CheckIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M5 12.5l4.5 4.5L19 7.5" />
  </Icon>
)

export const ChevronIcon = ({ size = 14 }: Size) => (
  <Icon size={size}>
    <path d="M6 9l6 6 6-6" />
  </Icon>
)

export const ChevronLeftIcon = ({ size = 16 }: Size) => (
  <Icon size={size}>
    <path d="M15 6l-6 6 6 6" />
  </Icon>
)

export const ChevronRightIcon = ({ size = 16 }: Size) => (
  <Icon size={size}>
    <path d="M9 6l6 6-6 6" />
  </Icon>
)

export const FileIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M14 3H7.5A2.5 2.5 0 0 0 5 5.5v13A2.5 2.5 0 0 0 7.5 21h9a2.5 2.5 0 0 0 2.5-2.5V8zM14 3v5h5M9 13h6M9 17h4" />
  </Icon>
)

export const NoteIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M5 4.5A1.5 1.5 0 0 1 6.5 3h11A1.5 1.5 0 0 1 19 4.5v15a1.5 1.5 0 0 1-1.5 1.5h-11A1.5 1.5 0 0 1 5 19.5zM8.5 8h7M8.5 12h7M8.5 16h4" />
  </Icon>
)

export const FolderIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M3 7.5A2.5 2.5 0 0 1 5.5 5H9l2 2.5h7.5A2.5 2.5 0 0 1 21 10v7.5a2.5 2.5 0 0 1-2.5 2.5h-13A2.5 2.5 0 0 1 3 17.5z" />
  </Icon>
)

export const DownloadIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M12 4v11M7 10.5l5 5 5-5M5 20h14" />
  </Icon>
)

export const UploadIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M12 16V5M7 9.5l5-5 5 5M5 20h14" />
  </Icon>
)

export const TrashIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M4 7h16M10 11v6M14 11v6M6 7l1 12a2 2 0 0 0 2 2h6a2 2 0 0 0 2-2l1-12M9 7V4.5A1.5 1.5 0 0 1 10.5 3h3A1.5 1.5 0 0 1 15 4.5V7" />
  </Icon>
)

export const ClipIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M20 11.5l-7.6 7.6a5 5 0 0 1-7.1-7.1l8-8a3.3 3.3 0 0 1 4.7 4.7l-7.6 7.6a1.7 1.7 0 0 1-2.4-2.4L15 7" />
  </Icon>
)

export const CopyIcon = ({ size }: Size) => (
  <Icon size={size}>
    <rect x="8" y="8" width="12" height="12" rx="2" />
    <path d="M16 8V6a2 2 0 0 0-2-2H6a2 2 0 0 0-2 2v8a2 2 0 0 0 2 2h2" />
  </Icon>
)

export const SignOutIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M14 4h4.5A1.5 1.5 0 0 1 20 5.5v13a1.5 1.5 0 0 1-1.5 1.5H14M10 16l-4-4 4-4M6 12h10" />
  </Icon>
)

export const ZoomInIcon = ({ size }: Size) => (
  <Icon size={size}>
    <circle cx="10.5" cy="10.5" r="6.5" />
    <path d="M20 20l-4.8-4.8M10.5 7.5v6M7.5 10.5h6" />
  </Icon>
)

export const ZoomOutIcon = ({ size }: Size) => (
  <Icon size={size}>
    <circle cx="10.5" cy="10.5" r="6.5" />
    <path d="M20 20l-4.8-4.8M7.5 10.5h6" />
  </Icon>
)

export const FitIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M4 9V5.5A1.5 1.5 0 0 1 5.5 4H9M15 4h3.5A1.5 1.5 0 0 1 20 5.5V9M20 15v3.5a1.5 1.5 0 0 1-1.5 1.5H15M9 20H5.5A1.5 1.5 0 0 1 4 18.5V15" />
  </Icon>
)

export const ServerIcon = ({ size }: Size) => (
  <Icon size={size}>
    <rect x="3.5" y="4" width="17" height="7" rx="1.5" />
    <rect x="3.5" y="13" width="17" height="7" rx="1.5" />
    <path d="M7 7.5h0M7 16.5h0" />
  </Icon>
)

export const HomeIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M4 10.5 12 4l8 6.5V19a1 1 0 0 1-1 1h-4.5v-5.5h-5V20H5a1 1 0 0 1-1-1z" />
  </Icon>
)

export const CommentIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M5 5h14a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1h-8l-4 3.5V16H5a1 1 0 0 1-1-1V6a1 1 0 0 1 1-1z" />
  </Icon>
)

export const LockIcon = ({ size }: Size) => (
  <Icon size={size}>
    <rect x="5" y="11" width="14" height="9" rx="2" />
    <path d="M8 11V8a4 4 0 0 1 8 0v3" />
  </Icon>
)

export const BranchIcon = ({ size }: Size) => (
  <Icon size={size}>
    <circle cx="6" cy="6" r="2" />
    <circle cx="6" cy="18" r="2" />
    <circle cx="18" cy="8" r="2" />
    <path d="M6 8v8M18 10c0 4-6 3-11 6.5" />
  </Icon>
)

export const PlugIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M9 2v5M15 2v5M6 7h12v4a6 6 0 0 1-12 0V7ZM12 17v5" />
  </Icon>
)

export const ShieldIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M12 3l7 3v5c0 4.5-3 8-7 10-4-2-7-5.5-7-10V6z" />
    <path d="M9 12l2 2 4-4" />
  </Icon>
)

export const PlayIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M8 5.5v13l10-6.5z" />
  </Icon>
)

export const PauseIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M9 5.5v13M15 5.5v13" />
  </Icon>
)

export const ClockIcon = ({ size }: Size) => (
  <Icon size={size}>
    <circle cx="12" cy="12" r="8.5" />
    <path d="M12 7.5V12l3 2" />
  </Icon>
)

export const CalendarIcon = ({ size }: Size) => (
  <Icon size={size}>
    <rect x="4" y="5" width="16" height="15" rx="2.5" />
    <path d="M4 10h16M8.5 3v4M15.5 3v4M8 14h2.5M13.5 14H16M8 17h2.5" />
  </Icon>
)

export const ChipIcon = ({ size }: Size) => (
  <Icon size={size}>
    <rect x="6" y="6" width="12" height="12" rx="2" />
    <path d="M10 10h4v4h-4zM9 3v3M15 3v3M9 18v3M15 18v3M3 9h3M3 15h3M18 9h3M18 15h3" />
  </Icon>
)

export const RefreshIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M20 11a8 8 0 0 0-14.5-4.5L4 8M4 4v4h4M4 13a8 8 0 0 0 14.5 4.5L20 16M20 20v-4h-4" />
  </Icon>
)

export const SearchIcon = ({ size }: Size) => (
  <Icon size={size}>
    <circle cx="11" cy="11" r="6.5" />
    <path d="M20 20l-4.2-4.2" />
  </Icon>
)

export const PenIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M4 20h4L19 9a2.83 2.83 0 0 0-4-4L4 16zM13.5 6.5l4 4" />
  </Icon>
)

// The logo: an agent's ID badge on its lanyard, as Swarble is an office
// where agents work. web/public/favicon.svg is the same drawing.
export function Logo({ size = 28 }: Size) {
  const bg = useId()
  return (
    <svg viewBox="0 0 100 100" width={size} height={size} aria-hidden="true" className="logo">
      <defs>
        <linearGradient id={bg} x1="0" y1="0" x2="1" y2="1">
          <stop offset="0" stopColor="#3a6cf0" />
          <stop offset="1" stopColor="#2449b8" />
        </linearGradient>
      </defs>
      <rect width="100" height="100" rx="24" fill={`url(#${bg})`} />
      <path d="M41 0h18v20H41z" fill="#f5a83a" />
      <rect x="24" y="22" width="52" height="66" rx="11" fill="#fff" />
      <rect x="40" y="17" width="20" height="11" rx="4" fill="#1d3a92" />
      <circle cx="50" cy="38.5" r="3.2" fill="#f5a83a" />
      <rect x="48.9" y="40" width="2.2" height="6" rx="1.1" fill="#2d5bd7" />
      <rect x="38.5" y="45" width="23" height="19" rx="8" fill="#2d5bd7" />
      <circle cx="45" cy="54.5" r="2.6" fill="#fff" />
      <circle cx="55" cy="54.5" r="2.6" fill="#fff" />
      <path d="M34 80c0-8.5 7-12.5 16-12.5S66 71.5 66 80z" fill="#2d5bd7" />
    </svg>
  )
}

// An artifact: a page with a chart on it.
export const ArtifactIcon = ({ size }: Size) => (
  <Icon size={size}>
    <rect x="3" y="4" width="18" height="16" rx="2.5" />
    <path d="M3 8.5h18M7.5 16.5v-3M11.5 16.5v-5M15.5 16.5v-2" />
  </Icon>
)

// Earlier versions of something.
export const HistoryIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M3.5 12a8.5 8.5 0 1 0 2.5-6M3.5 4v4h4M12 7.5V12l3 2" />
  </Icon>
)

// Opens on its own, in a new tab.
export const ExternalIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M14 4h6v6M20 4l-9 9M18 14v4.5A1.5 1.5 0 0 1 16.5 20h-11A1.5 1.5 0 0 1 4 18.5v-11A1.5 1.5 0 0 1 5.5 6H10" />
  </Icon>
)

export const PuzzleIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M10 4a2 2 0 1 1 4 0v2h4v4h-2a2 2 0 1 0 0 4h2v4h-4v-2a2 2 0 1 0-4 0v2H6v-4h2a2 2 0 1 0 0-4H6V6h4z" />
  </Icon>
)

export const SoundIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M11 5L6 9H3v6h3l5 4V5z" />
    <path d="M15.5 8.5a5 5 0 0 1 0 7M18.5 5.5a9 9 0 0 1 0 13" />
  </Icon>
)

export const MutedIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M11 5L6 9H3v6h3l5 4V5z" />
    <path d="M16 9.5l5 5M21 9.5l-5 5" />
  </Icon>
)

export const ChatIcon = ({ size }: Size) => (
  <Icon size={size}>
    <path d="M21 12a8 8 0 0 1-11.6 7.1L4 20l1.1-4.4A8 8 0 1 1 21 12z" />
  </Icon>
)
