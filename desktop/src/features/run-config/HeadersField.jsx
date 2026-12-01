import { PlusIcon, XIcon } from 'lucide-react';
import { useFieldArray, useFormContext } from 'react-hook-form';
import { Button } from '@/components/ui/button';
import { FormControl, FormField, FormItem, FormMessage } from '@/components/ui/form';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Tooltip, TooltipContent, TooltipTrigger } from '@/components/ui/tooltip';

export function HeadersField({ disabled = false }) {
  const { control } = useFormContext();
  const { fields, append, remove } = useFieldArray({
    control,
    name: 'target.headers',
  });

  return (
    <div className="space-y-2">
      <div className="flex items-center justify-between">
        <Label>Headers</Label>
        <Button
          type="button"
          variant="ghost"
          size="sm"
          className="h-7 px-2 text-xs"
          disabled={disabled}
          onClick={() => append({ key: '', value: '' })}
        >
          <PlusIcon className="h-3.5 w-3.5" aria-hidden="true" />
          Add
        </Button>
      </div>

      {fields.length > 0 && (
        <div className="space-y-2">
          {fields.map((item, index) => (
            <div key={item.id} className="flex items-start gap-2">
              <FormField
                control={control}
                name={`target.headers.${index}.key`}
                render={({ field }) => (
                  <FormItem className="flex-1 space-y-1">
                    <FormControl>
                      <Input
                        placeholder="Header name"
                        aria-label="Header name"
                        disabled={disabled}
                        {...field}
                      />
                    </FormControl>
                    <FormMessage />
                  </FormItem>
                )}
              />
              <FormField
                control={control}
                name={`target.headers.${index}.value`}
                render={({ field }) => (
                  <FormItem className="flex-1 space-y-1">
                    <FormControl>
                      <Input
                        placeholder="Value"
                        aria-label="Header value"
                        disabled={disabled}
                        {...field}
                      />
                    </FormControl>
                  </FormItem>
                )}
              />
              <Tooltip>
                <TooltipTrigger asChild>
                  <Button
                    type="button"
                    variant="ghost"
                    size="icon"
                    className="h-9 w-9 shrink-0"
                    aria-label="Remove header"
                    disabled={disabled}
                    onClick={() => remove(index)}
                  >
                    <XIcon className="h-4 w-4" aria-hidden="true" />
                  </Button>
                </TooltipTrigger>
                <TooltipContent>Remove</TooltipContent>
              </Tooltip>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}
