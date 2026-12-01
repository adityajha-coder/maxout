import { Loader2Icon, SquareIcon } from 'lucide-react';
import {
  AlertDialog,
  AlertDialogAction,
  AlertDialogCancel,
  AlertDialogContent,
  AlertDialogFooter,
  AlertDialogHeader,
  AlertDialogTitle,
  AlertDialogTrigger,
} from '@/components/ui/alert-dialog';
import { Button } from '@/components/ui/button';
import { useSettingsStore } from '@/store/settings-store';

export function StopRunDialog({ status, isPending, onConfirm, className }) {
  const confirmStop = useSettingsStore((s) => s.confirmStop);
  const isStopping = status === 'stopping' || isPending;

  const triggerButton = (
    <Button
      type="button"
      variant="destructive"
      size="sm"
      disabled={isStopping}
      className={className}
      onClick={confirmStop ? undefined : onConfirm}
    >
      {isStopping ? (
        <Loader2Icon className="animate-spin" aria-hidden="true" />
      ) : (
        <SquareIcon className="h-3.5 w-3.5" aria-hidden="true" />
      )}
      {isStopping ? 'Stopping' : 'Stop'}
    </Button>
  );

  if (!confirmStop) {
    return triggerButton;
  }

  return (
    <AlertDialog>
      <AlertDialogTrigger asChild>{triggerButton}</AlertDialogTrigger>
      <AlertDialogContent>
        <AlertDialogHeader>
          <AlertDialogTitle>Stop running test?</AlertDialogTitle>
        </AlertDialogHeader>
        <p className="text-sm text-muted-foreground">Metrics collected so far will be saved.</p>
        <AlertDialogFooter>
          <AlertDialogCancel>Cancel</AlertDialogCancel>
          <AlertDialogAction onClick={onConfirm}>Stop</AlertDialogAction>
        </AlertDialogFooter>
      </AlertDialogContent>
    </AlertDialog>
  );
}
