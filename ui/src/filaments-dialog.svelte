<!--
  The filament profiles: each with the spools that use it, a removal for an
  unused one, and a form for a new one. A colour is one RRGGBB or several,
  comma separated. A vendor that is not there yet is created.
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
    toast,
  } from '@prusa/connect-ui/primitives';
  import { untrack } from 'svelte';

  import { heldHost } from './host';
  import { OWN_MODULE } from './own-module';
  import { reasonOf, typedNumber } from './reason';
  import { type Catalog, type Filament, heldStock } from './stock.svelte';
  import Swatch from './swatch.svelte';

  let { open, onclose }: { open: boolean; onclose: () => void } = $props();

  const t = heldHost().t;
  const store = heldStock();
  const uid = $props.id();

  let catalog = $state.raw<Catalog | undefined>(undefined);
  let failed = $state(false);
  let busy = $state(false);
  let problem = $state<string | undefined>(undefined);
  let removing = $state<number | undefined>(undefined);

  const blank = () => ({
    name: '',
    vendor: '',
    material: '',
    color: '',
    weight: '1000',
    spool_weight: '',
    diameter: '1.75',
    density: '',
  });
  let form = $state(blank());

  const load = () => {
    store.catalog().then(
      (read) => {
        catalog = read;
        failed = false;
      },
      () => {
        failed = true;
      },
    );
  };

  $effect(() => {
    if (!open) return;
    untrack(() => {
      catalog = undefined;
      problem = undefined;
      form = blank();
      load();
    });
  });

  const numbers = $derived({
    weight: typedNumber(form.weight),
    spool_weight: typedNumber(form.spool_weight),
    diameter: typedNumber(form.diameter),
    density: typedNumber(form.density),
  });
  const valid = $derived(
    form.name.trim() !== '' &&
      form.material.trim() !== '' &&
      Object.values(numbers).every(
        (one) => one === undefined || Number.isFinite(one),
      ),
  );
  // A colour picker beside the text field fills a single colour.
  const picked = $derived(
    /^#?[0-9a-f]{6}$/i.test(form.color.trim())
      ? `#${form.color.trim().replace('#', '')}`
      : '#888888',
  );

  const label = (one: Filament) =>
    [one.vendor, one.name, one.material].filter(Boolean).join(' · ');

  const add = async (event: SubmitEvent) => {
    event.preventDefault();
    if (!valid || busy) return;
    busy = true;
    problem = undefined;
    try {
      const made = await store.addFilament({
        name: form.name.trim(),
        material: form.material.trim(),
        ...(form.vendor.trim() ? { vendor: form.vendor.trim() } : {}),
        ...(form.color.trim() ? { color: form.color.trim() } : {}),
        ...Object.fromEntries(
          Object.entries(numbers).filter(([, value]) => value !== undefined),
        ),
      });
      toast.success(t('ji-filager.manage.filamentAdded', { name: made.name }));
      form = blank();
      load();
    } catch (error) {
      problem = reasonOf(error, t) ?? t('ji-filager.manage.failed');
    } finally {
      busy = false;
    }
  };

  const remove = async (one: Filament) => {
    if (busy) return;
    busy = true;
    removing = one.id;
    problem = undefined;
    try {
      await store.removeFilament(one.id);
      toast.success(t('ji-filager.manage.filamentRemoved', { name: one.name }));
      load();
    } catch (error) {
      problem = reasonOf(error, t) ?? t('ji-filager.manage.failed');
    } finally {
      busy = false;
      removing = undefined;
    }
  };
</script>

{#snippet field(key: keyof typeof form, inputmode: 'text' | 'decimal' = 'text')}
  <div class="flex flex-col gap-1">
    <Label for="{uid}-{key}">{t(`ji-filager.field.${key}`)}</Label>
    <Input
      id="{uid}-{key}"
      {inputmode}
      maxlength={64}
      value={form[key]}
      oninput={(event: Event) =>
        (form[key] = (event.currentTarget as HTMLInputElement).value)}
    />
  </div>
{/snippet}

<Dialog
  {open}
  onOpenChange={(next: boolean) => {
    if (!next && !busy) onclose();
  }}
>
  <DialogContent
    data-module={OWN_MODULE}
    class="max-h-dialog-height overflow-y-auto"
  >
    <DialogHeader>
      <DialogTitle>{t('ji-filager.manage.filaments')}</DialogTitle>
      <DialogDescription
        >{t('ji-filager.manage.filamentsNote')}</DialogDescription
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
      <p class="text-sm text-muted-foreground">
        {t('ji-filager.manage.noFilaments')}
      </p>
    {:else}
      <ul
        class="flex max-h-64 flex-col overflow-y-auto rounded-md border border-border text-sm"
      >
        {#each catalog.filaments as one (one.id)}
          <li
            class="flex items-center gap-2 border-b border-border px-2 py-1.5 last:border-b-0"
          >
            <Swatch spool={one} class="size-4" />
            <span class="min-w-0 flex-1 truncate">{label(one)}</span>
            <span class="whitespace-nowrap text-muted-foreground"
              >{t('ji-filager.page.count', { count: one.spools })}</span
            >
            {#if one.spools === 0}<Button
              size="sm"
              variant="ghost"
              disabled={busy}
              aria-label={t('ji-filager.manage.removeFilamentLabel', {
                name: label(one),
              })}
              onclick={() => void remove(one)}
              >{removing === one.id
                ? '…'
                : t('ji-filager.manage.remove')}</Button
            >{/if}
          </li>
        {/each}
      </ul>
    {/if}

    <form class="grid gap-3" onsubmit={add}>
      <h3 class="text-sm font-bold">{t('ji-filager.manage.newFilament')}</h3>
      <div class="grid grid-cols-2 gap-3">
        {@render field('name')}
        {@render field('vendor')}
        {@render field('material')}
        <div class="flex flex-col gap-1">
          <Label for="{uid}-color">{t('ji-filager.field.color')}</Label>
          <div class="flex items-center gap-2">
            <div class="w-12 shrink-0">
              <Input
                type="color"
                aria-label={t('ji-filager.manage.pickColor')}
                class="cursor-pointer p-1"
                value={picked}
                oninput={(event: Event) => {
                  form.color = (event.currentTarget as HTMLInputElement).value
                    .replace('#', '')
                    .toUpperCase();
                }}
              />
            </div>
            <div class="min-w-0 flex-1">
              <Input
                id="{uid}-color"
                maxlength={80}
                placeholder={t('ji-filager.manage.colorPlaceholder')}
                aria-describedby="{uid}-color-note"
                value={form.color}
                oninput={(event: Event) =>
                  (form.color = (
                    event.currentTarget as HTMLInputElement
                  ).value)}
              />
            </div>
          </div>
          <p id="{uid}-color-note" class="text-xs text-muted-foreground">
            {t('ji-filager.manage.colorHint')}
          </p>
        </div>
        {@render field('weight', 'decimal')}
        {@render field('spool_weight', 'decimal')}
        {@render field('diameter', 'decimal')}
        {@render field('density', 'decimal')}
      </div>
      {#if problem}
        <Alert variant="destructive"
          ><AlertDescription>{problem}</AlertDescription></Alert
        >
      {/if}
      <DialogFooter>
        <Button type="button" variant="secondary" onclick={onclose}
          >{t('ji-filager.manage.close')}</Button
        >
        <Button type="submit" disabled={!valid || busy}
          >{t('ji-filager.manage.addFilament')}</Button
        >
      </DialogFooter>
    </form>
  </DialogContent>
</Dialog>
