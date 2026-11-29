import { useFormContext } from 'react-hook-form';
import { FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/components/ui/form';
import { Input } from '@/components/ui/input';
import { Slider } from '@/components/ui/slider';

/**
 * Paired Slider + numeric Input for RPS fields.
 * Allows typing values above `sliderMax` while keeping the slider responsive.
 */
export function RpsControl({ name, label, sliderMin = 1, sliderMax = 2000, step = 10 }) {
  const { control } = useFormContext();

  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => {
        const numeric = Number(field.value);
        const clamped = Number.isFinite(numeric)
          ? Math.min(sliderMax, Math.max(sliderMin, numeric))
          : sliderMin;

        return (
          <FormItem>
            <div className="flex items-center justify-between gap-4">
              <FormLabel>{label}</FormLabel>
              <FormControl>
                <Input
                  type="number"
                  min={1}
                  step="any"
                  className="h-8 w-28 text-right tabular-nums"
                  name={field.name}
                  ref={field.ref}
                  onBlur={field.onBlur}
                  value={field.value ?? ''}
                  onChange={(e) => field.onChange(e.target.value)}
                />
              </FormControl>
            </div>
            <Slider
              aria-label={label}
              min={sliderMin}
              max={sliderMax}
              step={step}
              value={[clamped]}
              onValueChange={([val]) => field.onChange(val)}
            />
            <FormMessage />
          </FormItem>
        );
      }}
    />
  );
}

