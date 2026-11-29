import { HistoryIcon, PanelLeftIcon, PlusIcon, SettingsIcon, SunMoonIcon } from 'lucide-react';
import { useEffect, useState } from 'react';
import { useNavigate } from 'react-router';
import { useTheme } from '@/components/theme-provider';
import {
  CommandDialog,
  CommandEmpty,
  CommandGroup,
  CommandInput,
  CommandItem,
  CommandList,
} from '@/components/ui/command';
import { DialogTitle } from '@/components/ui/dialog';
import { useSidebar } from '@/components/ui/sidebar';

const NEXT_THEME = { system: 'dark', dark: 'light', light: 'system' };

export function CommandPalette() {
  const [open, setOpen] = useState(false);
  const navigate = useNavigate();
  const { theme, setTheme } = useTheme();
  const { toggleSidebar } = useSidebar();

  useEffect(() => {
    const onKeyDown = (event) => {
      if (event.key.toLowerCase() === 'k' && (event.metaKey || event.ctrlKey)) {
        event.preventDefault();
        setOpen((prev) => !prev);
      }
    };
    window.addEventListener('keydown', onKeyDown);
    return () => window.removeEventListener('keydown', onKeyDown);
  }, []);

  const runAction = (fn) => {
    setOpen(false);
    fn();
  };

  return (
    <CommandDialog open={open} onOpenChange={setOpen}>
      <DialogTitle className="sr-only">Command palette</DialogTitle>
      <CommandInput placeholder="Type a command or search..." />
      <CommandList>
        <CommandEmpty>No results found.</CommandEmpty>
        <CommandGroup heading="Navigation">
          <CommandItem onSelect={() => runAction(() => navigate('/'))}>
            <PlusIcon aria-hidden="true" />
            <span>New Test</span>
          </CommandItem>
          <CommandItem onSelect={() => runAction(() => navigate('/history'))}>
            <HistoryIcon aria-hidden="true" />
            <span>History</span>
          </CommandItem>
          <CommandItem onSelect={() => runAction(() => navigate('/settings'))}>
            <SettingsIcon aria-hidden="true" />
            <span>Settings</span>
          </CommandItem>
        </CommandGroup>
        <CommandGroup heading="Actions">
          <CommandItem onSelect={() => runAction(() => setTheme(NEXT_THEME[theme] ?? 'system'))}>
            <SunMoonIcon aria-hidden="true" />
            <span>Toggle theme</span>
          </CommandItem>
          <CommandItem onSelect={() => runAction(() => toggleSidebar())}>
            <PanelLeftIcon aria-hidden="true" />
            <span>Toggle sidebar</span>
          </CommandItem>
        </CommandGroup>
      </CommandList>
    </CommandDialog>
  );
}

