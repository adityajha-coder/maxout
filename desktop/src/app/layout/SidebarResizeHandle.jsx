import { useCallback, useEffect, useRef } from 'react';
import { useSidebar } from '@/components/ui/sidebar';
import { cn } from '@/lib/utils';

export const DEFAULT_SIDEBAR_WIDTH = 240;
export const MIN_SIDEBAR_WIDTH = 180;
export const MAX_SIDEBAR_WIDTH = 420;
const COLLAPSE_THRESHOLD = 110;

function clampWidth(px) {
  return Math.min(MAX_SIDEBAR_WIDTH, Math.max(MIN_SIDEBAR_WIDTH, Math.round(px)));
}

export function SidebarResizeHandle({ width, onWidthChange, isResizing, onResizingChange }) {
  const { open, setOpen, isMobile } = useSidebar();
  const dragActiveRef = useRef(false);

  const stopDragging = useCallback(() => {
    if (!dragActiveRef.current) return;
    dragActiveRef.current = false;
    onResizingChange(false);
    document.body.style.userSelect = '';
    document.body.style.cursor = '';
  }, [onResizingChange]);

  useEffect(() => {
    const onPointerMove = (event) => {
      if (!dragActiveRef.current) return;
      const x = event.clientX;
      if (x < COLLAPSE_THRESHOLD) {
        if (open) setOpen(false);
        return;
      }
      if (!open) setOpen(true);
      onWidthChange(clampWidth(x));
    };

    const onPointerUp = () => stopDragging();

    window.addEventListener('pointermove', onPointerMove);
    window.addEventListener('pointerup', onPointerUp);
    window.addEventListener('pointercancel', onPointerUp);
    return () => {
      window.removeEventListener('pointermove', onPointerMove);
      window.removeEventListener('pointerup', onPointerUp);
      window.removeEventListener('pointercancel', onPointerUp);
      stopDragging();
    };
  }, [open, setOpen, onWidthChange, stopDragging]);

  if (isMobile) return null;

  const handlePointerDown = (event) => {
    if (event.button !== 0) return;
    event.preventDefault();
    dragActiveRef.current = true;
    onResizingChange(true);
    document.body.style.userSelect = 'none';
    document.body.style.cursor = 'col-resize';
  };

  const handleDoubleClick = () => {
    if (!open) setOpen(true);
    onWidthChange(DEFAULT_SIDEBAR_WIDTH);
  };

  const handleKeyDown = (event) => {
    if (event.key === 'ArrowLeft') {
      event.preventDefault();
      if (open) onWidthChange(clampWidth(width - 16));
    } else if (event.key === 'ArrowRight') {
      event.preventDefault();
      if (!open) setOpen(true);
      onWidthChange(clampWidth(width + 16));
    } else if (event.key === 'Home') {
      event.preventDefault();
      if (!open) setOpen(true);
      onWidthChange(DEFAULT_SIDEBAR_WIDTH);
    }
  };

  return (
    <div
      role="separator"
      aria-orientation="vertical"
      aria-label="Resize sidebar"
      aria-valuemin={MIN_SIDEBAR_WIDTH}
      aria-valuemax={MAX_SIDEBAR_WIDTH}
      aria-valuenow={open ? width : 0}
      tabIndex={0}
      onPointerDown={handlePointerDown}
      onDoubleClick={handleDoubleClick}
      onKeyDown={handleKeyDown}
      className={cn(
        'absolute inset-y-0 -right-[3px] z-20 hidden w-1.5 cursor-col-resize select-none md:block',
        'after:absolute after:inset-y-0 after:left-[2px] after:w-[2px] after:transition-colors after:duration-150',
        'hover:after:bg-primary/60 focus-visible:outline-none focus-visible:after:bg-primary',
        isResizing && 'after:bg-primary',
      )}
    />
  );
}
