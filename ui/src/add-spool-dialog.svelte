<!--
  Adds one spool of a filament profile. The profile's weight is the full
  spool unless another is typed, and a new spool is full unless the weight
  left is typed. A place comes from the backend's list; the built-in stock
  also takes a new one by name.
-->
<script lang="ts">
  import {
    Alert,
    AlertDescription,
    Button,
    Dialog,
    DialogContent,
    DialogDescription,
    DialogFooter,
    DialogHeader,
    DialogTitle,
    Input,
    Label,
    Select,
    SelectContent,
    SelectItem,
    SelectTrigger,
    SelectValue,
    toast,
  } from '@prusa/connect-ui/primitives';
  import { untrack } from 'svelte';

  import { heldHost } from './host';
  import { OWN_MODULE } from './own-module';
  import { reasonOf, typedNumber } from './reason';
  import { type Catalog, heldStock, type NewSpool } from './stock.svelte';

  let {
    open,
    builtin,
    onclose,
    onfilaments,
  }: {
    open: boolean;
    builtin: boolean;
    onclose: () => void;
    /** Opens the filament profiles, for a profile that is not there yet. */
    onfilaments: () => void;
  } = $props();

  const t = heldHost().t;
  const store = heldStock();
  const uid = $props.id();
  const NONE = '*';
  const OTHER = '+';

  let catalog = $state.raw<Catalog | undefined>(undefined);
  let failed = $state(false);
  let filament = $state('');
  let initial = $state('');
  let remaining = $state('');
  let place = $state(NONE);
  let newPlace = $state('');
  let sending = $state(false);
  let problem = $state<string | undefined>(undefined);

  $effect(() => {
    if (!open) return;
    untrack(() => {
      catalog = undefined;
      failed = false;
      filament = '';
      initial = '';
      remaining = '';
      place = NONE;
      newPlace = '';
      problem = undefined;
      store.catalog().then(
        (read) => {
          catalog = read;
          if (read.filaments.length === 1)
            filament = String(read.filaments[0]?.id);
        },
        () => {
          failed = true;
        },
      );
    });
  });

  const chosen = $derived(
    catalog?.filaments.find((one) => String(one.id) === filament),
  );
  const filamentItems = $derived(
    (catalog?.filaments ?? []).map((one) => ({
      value: String(one.id),
      label: [one.vendor, one.name, one.material].filter(Boolean).join(' · '),
    })),
  );
  const placeItems = $derived([
    { value: NONE, label: t('ji-filager.manage.noPlace') },
    ...(catalog?.places ?? [])
      .filter((one) => one.free === null || one.free > 0)
      .map((one) => ({
        value: one.key,
        label:
          one.free === null
            ? one.name
            : t('ji-filager.manage.placeFree', {
                name: one.name,
                free: one.free,
              }),
      })),
    ...(builtin
      ? [{ value: OTHER, label: t('ji-filager.manage.newPlace') }]
      : []),
  ]);

  const full = $derived(typedNumber(initial) ?? chosen?.weight ?? undefined);
  const left = $derived(typedNumber(remaining) ?? full);
  const valid = $derived(
    chosen !== undefined &&
      full !== undefined &&
      Number.isFinite(full) &&
      full > 0 &&
      left !== undefined &&
      Number.isFinite(left) &&
      left >= 0 &&
      left <= full &&
      (place !== OTHER || newPlace.trim() !== ''),
  );

  const submit = async (event: SubmitEvent) => {
    event.preventDefault();
    if (!valid || !chosen || sending) return;
    sending = true;
    problem = undefined;
    try {
      // Not named location: the name reads as the browser's own location.
      let where: string | undefined = place;
      if (place === OTHER) where = newPlace.trim();
      if (place === NONE) where = undefined;
      const body: NewSpool = { filament_id: chosen.id };
      if (typedNumber(initial) !== undefined && full !== undefined)
        body.initial = full;
      if (typedNumber(remaining) !== undefined && left !== undefined)
        body.remaining = left;
      if (where !== undefined) body.location = where;
      const made = await store.addSpool(body);
      toast.success(
        t('ji-filager.manage.spoolAdded', { name: made.name, id: made.id }),
      );
      onclose();
    } catch (error) {
      problem = reasonOf(error, t) ?? t('ji-filager.manage.failed');
    } finally {
      sending = false;
    }
  };
</script>

<Dialog
  {open}
  onOpenChange={(next: boolean) => {
    if (!next && !sending) onclose();
  }}
>
  <DialogContent
    data-module={OWN_MODULE}
    class="max-h-dialog-height overflow-y-auto"
  >
    <DialogHeader>
      <DialogTitle>{t('ji-filager.manage.addSpool')}</DialogTitle>
      <DialogDescription
        >{t('ji-filager.manage.addSpoolNote')}</DialogDescription
      >
    </DialogHeader>
    {#if failed}
      <p class="text-sm text-destructive">
        {t('ji-filager.manage.catalogFailed')}
      </p>
    {:else if !catalog}
      <p class="text-sm text-muted-foreground">
        {t('ji-filager.page.loading')}
      </p>
    {:else if catalog.filaments.length === 0}
      <p class="text-sm">{t('ji-filager.manage.noFilaments')}</p>
      <DialogFooter>
        <Button type="button" variant="secondary" onclick={onclose}
          >{t('ji-filager.manage.cancel')}</Button
        >
        <Button type="button" onclick={onfilaments}
          >{t('ji-filager.manage.filaments')}</Button
        >
      </DialogFooter>
    {:else}
      <form class="grid gap-4" onsubmit={submit}>
        <div class="flex flex-col gap-2">
          <Label for="{uid}-filament">{t('ji-filager.field.filament_id')}</Label
          >
          <Select
            value={filament}
            onValueChange={(next: string) => (filament = next)}
            items={filamentItems}
          >
            <SelectTrigger id="{uid}-filament" class="w-full">
              <SelectValue placeholder={t('ji-filager.manage.pickFilament')} />
            </SelectTrigger>
            <SelectContent>
              {#each filamentItems as item (item.value)}
                <SelectItem value={item.value} label={item.label}
                  >{item.label}</SelectItem
                >
              {/each}
            </SelectContent>
          </Select>
        </div>
        <div class="grid grid-cols-2 gap-3">
          <div class="flex flex-col gap-2">
            <Label for="{uid}-initial">{t('ji-filager.field.initial')}</Label>
            <Input
              id="{uid}-initial"
              inputmode="decimal"
              placeholder={chosen?.weight == null ? '' : String(chosen.weight)}
              value={initial}
              oninput={(event: Event) =>
                (initial = (event.currentTarget as HTMLInputElement).value)}
            />
          </div>
          <div class="flex flex-col gap-2">
            <Label for="{uid}-remaining"
              >{t('ji-filager.field.remaining')}</Label
            >
            <Input
              id="{uid}-remaining"
              inputmode="decimal"
              placeholder={full === undefined || Number.isNaN(full)
                ? ''
                : String(full)}
              value={remaining}
              oninput={(event: Event) =>
                (remaining = (event.currentTarget as HTMLInputElement).value)}
            />
          </div>
        </div>
        <div class="flex flex-col gap-2">
          <Label for="{uid}-place">{t('ji-filager.field.location')}</Label>
          <Select
            value={place}
            onValueChange={(next: string) => (place = next)}
            items={placeItems}
          >
            <SelectTrigger id="{uid}-place" class="w-full">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {#each placeItems as item (item.value)}
                <SelectItem value={item.value} label={item.label}
                  >{item.label}</SelectItem
                >
              {/each}
            </SelectContent>
          </Select>
          {#if place === OTHER}
            <Input
              aria-label={t('ji-filager.manage.newPlace')}
              maxlength={64}
              value={newPlace}
              oninput={(event: Event) =>
                (newPlace = (event.currentTarget as HTMLInputElement).value)}
            />
          {/if}
        </div>
        {#if problem}
          <Alert variant="destructive"
            ><AlertDescription>{problem}</AlertDescription></Alert
          >
        {/if}
        <DialogFooter>
          <Button type="button" variant="secondary" onclick={onclose}
            >{t('ji-filager.manage.cancel')}</Button
          >
          <Button type="submit" disabled={!valid || sending}
            >{t('ji-filager.manage.add')}</Button
          >
        </DialogFooter>
      </form>
    {/if}
  </DialogContent>
</Dialog>
