import { useFormContext, useWatch } from 'react-hook-form';
import { FormControl, FormField, FormItem, FormLabel, FormMessage } from '@/components/ui/form';
import { Input } from '@/components/ui/input';
import { Label } from '@/components/ui/label';
import { Tabs, TabsContent, TabsList, TabsTrigger } from '@/components/ui/tabs';
import { RpsControl } from './RpsControl';

function NumberField({ name, label, placeholder }) {
  const { control } = useFormContext();
  return (
    <FormField
      control={control}
      name={name}
      render={({ field }) => (
        <FormItem>
          <FormLabel>{label}</FormLabel>
          <FormControl>
            <Input
              type="number"
              min={0}
              step="any"
              placeholder={placeholder}
              className="tabular-nums"
              {...field}
            />
          </FormControl>
          <FormMessage />
        </FormItem>
      )}
    />
  );
}

export function PatternTabs() {
  const { control, setValue } = useFormContext();
  const patternType = useWatch({ control, name: 'patternType' });

  return (
    <div className="space-y-3">
      <Label>Load pattern</Label>
      <Tabs
        value={patternType}
        onValueChange={(value) => setValue('patternType', value, { shouldDirty: true })}
      >
        <TabsList className="grid w-full grid-cols-5">
          <TabsTrigger value="constant">Constant</TabsTrigger>
          <TabsTrigger value="ramp">Ramp</TabsTrigger>
          <TabsTrigger value="step">Step</TabsTrigger>
          <TabsTrigger value="spike">Spike</TabsTrigger>
          <TabsTrigger value="breakpoint">Breakpoint</TabsTrigger>
        </TabsList>

        <TabsContent value="constant" className="pt-4">
          <RpsControl name="constant.rps" label="Target RPS" />
        </TabsContent>

        <TabsContent value="ramp" className="space-y-4 pt-4">
          <RpsControl name="ramp.start_rps" label="Start RPS" />
          <RpsControl name="ramp.end_rps" label="End RPS" />
        </TabsContent>

        <TabsContent value="step" className="space-y-4 pt-4">
          <RpsControl name="step.start_rps" label="Start RPS" />
          <RpsControl
            name="step.step_rps"
            label="Step increment (RPS)"
            sliderMax={1000}
            step={10}
          />
          <NumberField name="step.step_duration_s" label="Step duration (s)" placeholder="10" />
        </TabsContent>

        <TabsContent value="spike" className="space-y-4 pt-4">
          <RpsControl name="spike.base_rps" label="Baseline RPS" />
          <RpsControl name="spike.spike_rps" label="Spike RPS" sliderMax={5000} step={25} />
          <div className="grid grid-cols-2 gap-4">
            <NumberField name="spike.spike_at_s" label="Spike at (s)" placeholder="20" />
            <NumberField name="spike.spike_duration_s" label="Spike duration (s)" placeholder="5" />
          </div>
        </TabsContent>

        <TabsContent value="breakpoint" className="space-y-4 pt-4">
          <RpsControl name="breakpoint.start_rps" label="Start RPS" />
          <RpsControl
            name="breakpoint.step_rps"
            label="Step increment (RPS)"
            sliderMax={1000}
            step={10}
          />
          <div className="grid grid-cols-2 gap-4">
            <NumberField
              name="breakpoint.step_duration_s"
              label="Step duration (s)"
              placeholder="10"
            />
            <NumberField name="breakpoint.max_rps" label="Max RPS" placeholder="5000" />
          </div>
        </TabsContent>
      </Tabs>
    </div>
  );
}
