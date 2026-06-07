import { cn } from "@/lib/utils";
import { canonicalTicketStatus } from "@/lib/ticketWorkflow";

type Props = {
  status: string;
  className?: string;
  size?: "sm" | "md";
};

/** Linear-style status indicator (circle / progress ring). */
export function TicketStatusIcon({ status, className, size = "sm" }: Props) {
  const key = canonicalTicketStatus(status);
  const dim = size === "sm" ? 14 : 16;

  return (
    <span
      className={cn("wb-status-icon inline-flex shrink-0 items-center justify-center", className)}
      aria-hidden
    >
      {key === "BACKLOG" ? (
        <svg width={dim} height={dim} viewBox="0 0 16 16" fill="none">
          <circle cx="8" cy="8" r="6.25" stroke="currentColor" strokeWidth="1.25" strokeDasharray="2.5 2.5" />
        </svg>
      ) : key === "TO_DO" ? (
        <svg width={dim} height={dim} viewBox="0 0 16 16" fill="none">
          <circle cx="8" cy="8" r="6.25" stroke="currentColor" strokeWidth="1.25" />
        </svg>
      ) : key === "IN_PROGRESS" ? (
        <svg width={dim} height={dim} viewBox="0 0 16 16" fill="none">
          <circle cx="8" cy="8" r="6.25" stroke="currentColor" strokeWidth="1.25" />
          <path d="M8 8V2.5A5.75 5.75 0 0 1 13.75 8H8Z" fill="#ca8a04" />
        </svg>
      ) : key === "IN_REVIEW" ? (
        <svg width={dim} height={dim} viewBox="0 0 16 16" fill="none">
          <circle cx="8" cy="8" r="6.75" fill="#16a34a" />
          <path
            d="M5.25 8.1 7.1 9.95 10.85 6.2"
            stroke="#fff"
            strokeWidth="1.35"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      ) : key === "BLOCKED" ? (
        <svg width={dim} height={dim} viewBox="0 0 16 16" fill="none">
          <circle cx="8" cy="8" r="6.25" stroke="#dc2626" strokeWidth="1.25" />
          <path d="M5.5 5.5l5 5M10.5 5.5l-5 5" stroke="#dc2626" strokeWidth="1.25" strokeLinecap="round" />
        </svg>
      ) : key === "DONE" || key === "DELIVERED" ? (
        <svg width={dim} height={dim} viewBox="0 0 16 16" fill="none">
          <circle cx="8" cy="8" r="6.75" fill="#64748b" />
          <path
            d="M5.25 8.1 7.1 9.95 10.85 6.2"
            stroke="#fff"
            strokeWidth="1.35"
            strokeLinecap="round"
            strokeLinejoin="round"
          />
        </svg>
      ) : key === "CANCELLED" ? (
        <svg width={dim} height={dim} viewBox="0 0 16 16" fill="none">
          <circle cx="8" cy="8" r="6.25" stroke="currentColor" strokeWidth="1.25" opacity="0.45" />
          <path d="M5.5 5.5l5 5M10.5 5.5l-5 5" stroke="currentColor" strokeWidth="1.25" strokeLinecap="round" opacity="0.65" />
        </svg>
      ) : (
        <svg width={dim} height={dim} viewBox="0 0 16 16" fill="none">
          <circle cx="8" cy="8" r="6.25" stroke="currentColor" strokeWidth="1.25" />
        </svg>
      )}
    </span>
  );
}
