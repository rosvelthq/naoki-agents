import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";

import type { WorkbenchSeedUser } from "@/data/workbenchSeedUsers";
import {
  Command,
  CommandEmpty,
  CommandInput,
  CommandItem,
  CommandList,
} from "@/components/ui/command";
import { fetchIdnAccountsFromWorkbenchDev, type IdnAccountDevRow } from "@/lib/workbenchPgDev";
import { Popover, PopoverAnchor, PopoverContent } from "@/components/ui/popover";
import { cn } from "@/lib/utils";

type WorkbenchSeedEmailComboboxProps = {
  value: string;
  onChange: (email: string) => void;
  /** Click or Enter on a suggestion: clear the field and run login with this email. */
  onPickAccount?: (email: string) => void;
  id?: string;
  disabled?: boolean;
  className?: string;
};

/** Label = `idn_accounts.name`; login email = `auth.users.email` when `rid` links, else `name` if it contains `@`. */
function idnRowsToSuggestions(rows: IdnAccountDevRow[]): WorkbenchSeedUser[] {
  const seen = new Set<string>();
  const out: WorkbenchSeedUser[] = [];
  for (const r of rows) {
    const fromAuth = (r.email?.trim() ?? "") || "";
    const fromName = r.name.trim().includes("@") ? r.name.trim() : "";
    const loginEmail = fromAuth || fromName;
    if (!loginEmail.includes("@")) {
      continue;
    }
    const k = loginEmail.toLowerCase();
    if (seen.has(k)) {
      continue;
    }
    seen.add(k);
    const label = r.name.trim() || loginEmail;
    out.push({ email: loginEmail, label });
  }
  return out.sort((a, b) => a.email.localeCompare(b.email));
}

export function WorkbenchSeedEmailCombobox({
  value,
  onChange,
  onPickAccount,
  id,
  disabled,
  className,
}: WorkbenchSeedEmailComboboxProps) {
  const [open, setOpen] = useState(false);
  const anchorRef = useRef<HTMLDivElement>(null);
  const [anchorWidth, setAnchorWidth] = useState<number>();
  const [suggestions, setSuggestions] = useState<WorkbenchSeedUser[]>([]);

  useEffect(() => {
    void (async () => {
      const rows = await fetchIdnAccountsFromWorkbenchDev();
      if (rows === null) {
        setSuggestions([]);
        return;
      }
      setSuggestions(idnRowsToSuggestions(rows));
    })();
  }, []);

  useLayoutEffect(() => {
    const el = anchorRef.current;
    if (!el) {
      return;
    }
    const apply = () => setAnchorWidth(el.getBoundingClientRect().width);
    apply();
    const ro = new ResizeObserver(apply);
    ro.observe(el);
    return () => ro.disconnect();
  }, []);

  const filtered = useMemo(() => {
    const q = value.trim().toLowerCase();
    if (!q) {
      return suggestions;
    }
    return suggestions.filter(
      (u) =>
        u.email.toLowerCase().includes(q) || u.label.toLowerCase().includes(q),
    );
  }, [value, suggestions]);

  function commitSelection(raw: string) {
    const lower = raw.toLowerCase().trim();
    const match = suggestions.find((u) => u.email.toLowerCase() === lower);
    const resolved = match ? match.email : raw.trim();
    setOpen(false);
    if (onPickAccount && resolved.includes("@")) {
      onChange("");
      onPickAccount(resolved);
      return;
    }
    onChange(resolved);
  }

  function targetIsInsideAnchor(target: EventTarget | null) {
    if (!anchorRef.current || !(target instanceof Node)) {
      return false;
    }
    return anchorRef.current.contains(target);
  }

  return (
    <Popover open={open} onOpenChange={setOpen}>
      <Command
        shouldFilter={false}
        loop
        aria-label="Account emails"
        className={cn(
          "!h-auto flex !w-full max-w-none min-h-0 flex-col gap-0 !overflow-visible rounded-none border-0 bg-transparent !p-0 text-foreground shadow-none",
          // Drop default palette popover styling from Command used as combobox chrome.
          "!rounded-none !bg-transparent",
        )}
      >
        <PopoverAnchor asChild>
          <div ref={anchorRef} className={cn("w-full min-w-0", className)}>
            <CommandInput
              showSearchAddon={false}
              id={id}
              disabled={disabled}
              value={value}
              autoComplete="email"
              onValueChange={(v) => {
                onChange(v);
                setOpen(true);
              }}
              onFocus={() => setOpen(true)}
              placeholder="Type email…"
              aria-expanded={open}
              aria-haspopup="listbox"
              aria-autocomplete="list"
            />
          </div>
        </PopoverAnchor>

        <PopoverContent
          side="bottom"
          align="start"
          sideOffset={4}
          style={anchorWidth ? { width: anchorWidth } : undefined}
          className="z-[70] max-h-[min(18rem,40vh)] max-w-none overflow-hidden p-0 shadow-md"
          onOpenAutoFocus={(e) => e.preventDefault()}
          onInteractOutside={(event) => {
            if (targetIsInsideAnchor(event.target)) {
              event.preventDefault();
            }
          }}
          onFocusOutside={(event) => {
            if (targetIsInsideAnchor(event.target)) {
              event.preventDefault();
            }
          }}
        >
          <CommandList className="max-h-[min(18rem,40vh)]">
            <CommandEmpty className="px-3 py-2.5 text-left text-xs leading-snug text-muted-foreground">
              No rows from Postgres idn_accounts (dev server + DATABASE_URL). You can still type any
              email.
            </CommandEmpty>
            {filtered.map((u) => (
              <CommandItem
                key={u.email}
                value={u.email}
                onSelect={() => commitSelection(u.email)}
                className="cursor-pointer"
              >
                <span className="min-w-0 flex-1 truncate font-medium">{u.label}</span>
                <span className="shrink-0 font-mono text-[11px] text-muted-foreground">{u.email}</span>
              </CommandItem>
            ))}
          </CommandList>
        </PopoverContent>
      </Command>
    </Popover>
  );
}
