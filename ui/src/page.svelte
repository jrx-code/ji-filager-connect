<script lang="ts">
  import {
    Button,
    Card,
    CardContent,
    ConfirmDialog,
    DropdownMenu,
    DropdownMenuContent,
    DropdownMenuItem,
    DropdownMenuTrigger,
    Input,
    PageHeader,
    PromptDialog,
    toast,
    viewModes,
    ViewModeToggle,
  } from '@prusa/connect-ui/primitives';

  import AddSpoolDialog from './add-spool-dialog.svelte';
  import { canChange } from './check';
  import FilamentsDialog from './filaments-dialog.svelte';
  import { heldHost } from './host';
  import { OWN_MODULE } from './own-module';
  import { reasonOf, typedNumber } from './reason';
  import SpoolRow from './spool-row.svelte';
  import SpoolTable from './spool-table.svelte';
  import SpoolTile from './spool-tile.svelte';
  import { heldStock, loadedSpool } from './stock.svelte';
  import {
    basesOf,
    grouped,
    type Layout,
    layoutOf,
    LOW_GRAMS,
    matching,
    type Order,
    type Spool,
  } from './view';

  const t = heldHost().t;
  const store = heldStock();

  let query = $state('');
  let base = $state('');
  let low = $state(false);
  let order = $state<Order>('location');

  // The view is the reader's, kept in this browser across visits.
  const LAYOUT_KEY = 'ji-filager.layout';
  const stored = (): string | null => {
    try {
      return localStorage.getItem(LAYOUT_KEY);
    } catch {
      return null;
    }
  };
  let layout = $state<Layout>(layoutOf(stored()));
  const pickLayout = (next: string) => {
    layout = layoutOf(next);
    try {
      localStorage.setItem(LAYOUT_KEY, layout);
    } catch {
      // A browser that keeps nothing still switches for this visit.
    }
  };
  const layouts = $derived(
    viewModes(['table', 'rows', 'cards']).map((one) => ({
      ...one,
      label: t(`ji-filager.layout.${one.value}`),
    })),
  );

  // The spool asked about, and the one the person saw on the printer then.
  let chosen = $state.raw<{ spool: Spool; expected: number } | undefined>(
    undefined,
  );
  let sending = $state(false);

  // Management: the dialogs open on these.
  let adding = $state(false);
  let cataloguing = $state(false);
  let weighing = $state.raw<Spool | undefined>(undefined);
  let weightText = $state('');
  let weightProblem = $state<string | undefined>(undefined);
  let removing = $state.raw<Spool | undefined>(undefined);
  let changing = $state(false);

  const saveWeight = async () => {
    if (!weighing || changing) return;
    const grams = typedNumber(weightText);
    if (grams === undefined || Number.isNaN(grams)) {
      weightProblem = t('ji-filager.reason.field', {
        field: t('ji-filager.field.remaining'),
      });
      return;
    }
    changing = true;
    try {
      const changed = await store.setWeight(weighing.id, grams);
      toast.success(
        t('ji-filager.manage.weightSet', {
          name: changed.name,
          grams: Math.round(grams),
        }),
      );
      weighing = undefined;
    } catch (error) {
      weightProblem = reasonOf(error, t) ?? t('ji-filager.manage.failed');
    } finally {
      changing = false;
    }
  };

  const removeSpool = async () => {
    if (!removing || changing) return;
    const spool = removing;
    changing = true;
    try {
      await store.removeSpool(spool.id);
      toast.success(
        t('ji-filager.manage.spoolRemoved', { name: spool.name, id: spool.id }),
      );
    } catch (error) {
      toast.error(t('ji-filager.manage.failed'), {
        description: reasonOf(error, t) ?? '',
      });
    } finally {
      changing = false;
      removing = undefined;
    }
  };

  $effect(() => store.watch());

  const assign = async () => {
    if (!chosen || sending) return;
    const { spool, expected } = chosen;
    sending = true;
    try {
      await store.assign(spool, expected);
      toast.success(t('ji-filager.assign.done', { name: spool.name }));
    } catch (error) {
      toast.error(t('ji-filager.assign.failed'), {
        description: reasonOf(error, t) ?? '',
      });
    } finally {
      sending = false;
      chosen = undefined;
    }
  };

  const search = (event: Event & { currentTarget: HTMLInputElement }) => {
    query = event.currentTarget.value;
  };

  const stock = $derived(store.stock);
  const loaded = $derived(stock ? loadedSpool(stock) : undefined);
  const bases = $derived(basesOf(stock?.spools ?? []));
  // The loaded spool has its own card, so the list is what stands in the rack.
  const rows = $derived(
    matching(stock?.spools ?? [], { query, base, low }).filter(
      (one) => one.id !== loaded?.id,
    ),
  );
  const groups = $derived(grouped(rows, order));
  const orders: { value: Order; label: string }[] = [
    { value: 'location', label: t('ji-filager.page.orderLocation') },
    { value: 'remaining', label: t('ji-filager.page.orderRemaining') },
    { value: 'name', label: t('ji-filager.page.orderName') },
  ];
</script>

{#snippet spoolMenu(spool: Spool)}
  {#if stock}
    <DropdownMenu>
      <DropdownMenuTrigger>
        {#snippet child({ props })}
          <Button
            {...props}
            size="sm"
            variant="ghost"
            aria-label={t('ji-filager.manage.more', {
              name: spool.name,
              id: spool.id,
            })}>⋯</Button
          >
        {/snippet}
      </DropdownMenuTrigger>
      <DropdownMenuContent data-module={OWN_MODULE} align="end">
        <DropdownMenuItem
          onSelect={() => {
            weighing = spool;
            weightText =
              spool.remaining === null
                ? ''
                : String(Math.round(spool.remaining));
            weightProblem = undefined;
          }}>{t('ji-filager.manage.setWeight')}</DropdownMenuItem
        >
        <DropdownMenuItem
          disabled={spool.id === stock.printer.spool_id}
          onSelect={() => {
            removing = spool;
          }}>{t('ji-filager.manage.removeSpool')}</DropdownMenuItem
        >
      </DropdownMenuContent>
    </DropdownMenu>
  {/if}
{/snippet}

{#snippet assignButton(spool: Spool)}
  {#if stock}
    <span class="inline-flex items-center gap-1">
      <Button
        size="sm"
        variant="secondary"
        disabled={!canChange(stock.printer, stock.backend) ||
          spool.remaining === 0}
        aria-label={t('ji-filager.assign.label', {
          name: spool.name,
          id: spool.id,
        })}
        onclick={() => {
          chosen = { spool, expected: stock.printer.spool_id ?? 0 };
        }}>{t('ji-filager.assign.button')}</Button
      >
      {@render spoolMenu(spool)}
    </span>
  {/if}
{/snippet}

{#snippet choice(
  label: string,
  on: boolean,
  pick: () => void,
  hint?: string,
)}
  <Button
    size="sm"
    class="shrink-0"
    variant={on ? 'default' : 'secondary'}
    aria-pressed={on}
    title={hint}
    onclick={pick}>{label}</Button
  >
{/snippet}

<div class="flex flex-col gap-4">
  <PageHeader title={t('ji-filager.page.title')}>
    {#snippet actions()}
      <div class="flex gap-2">
        <Button
          variant="secondary"
          disabled={!stock}
          onclick={() => {
            cataloguing = true;
          }}>{t('ji-filager.manage.filaments')}</Button
        >
        <Button
          disabled={!stock}
          onclick={() => {
            adding = true;
          }}>{t('ji-filager.manage.addSpool')}</Button
        >
      </div>
    {/snippet}
  </PageHeader>

  {#if store.failed}
    <p class="text-sm text-muted-foreground">{t('ji-filager.unavailable')}</p>
  {:else if !stock}
    <p class="text-sm text-muted-foreground">{t('ji-filager.page.loading')}</p>
  {:else}
    <Card>
      <CardContent>
        <h2 class="text-sm text-muted-foreground">
          {t('ji-filager.page.loaded')}
        </h2>
        {#if loaded}
          <div class="flex min-w-0 items-center gap-2">
            <div class="min-w-0 flex-1">
              <SpoolRow
                {stock}
                spool={loaded}
                large
                place={false}
                reel={layout === 'cards'}
              />
            </div>
            {@render spoolMenu(loaded)}
          </div>
        {:else}
          <p class="text-sm">
            {t(
              stock.printer.known
                ? 'ji-filager.page.nothing'
                : 'ji-filager.card.unknown',
            )}
          </p>
        {/if}
        {#if !canChange(stock.printer, stock.backend)}
          <p class="text-sm text-muted-foreground">
            {t('ji-filager.assign.wait')}
          </p>
        {/if}
      </CardContent>
    </Card>

    <div class="flex flex-col gap-2">
      <Input
        value={query}
        oninput={search}
        placeholder={t('ji-filager.page.search')}
        aria-label={t('ji-filager.page.search')}
      />
      <div
        class="-mx-1 flex gap-2 overflow-x-auto px-1 pb-1 sm:flex-wrap sm:overflow-visible"
      >
        {@render choice(t('ji-filager.page.all'), base === '', () => {
          base = '';
        })}
        {#each bases as one (one)}
          {@render choice(one, base === one, () => {
            base = base === one ? '' : one;
          })}
        {/each}
        <span aria-hidden="true" class="w-px shrink-0 self-stretch bg-border"
        ></span>
        {@render choice(
          t('ji-filager.page.low'),
          low,
          () => {
            low = !low;
          },
          t('ji-filager.page.lowHint', { grams: LOW_GRAMS }),
        )}
      </div>
      <div class="flex flex-wrap items-center gap-2">
        {#each orders as one (one.value)}
          {@render choice(one.label, order === one.value, () => {
            order = one.value;
          })}
        {/each}
        <span class="text-sm text-muted-foreground">
          {t('ji-filager.page.count', { count: rows.length })}
        </span>
        <ViewModeToggle
          class="ml-auto"
          value={layout}
          onValueChange={pickLayout}
          options={layouts}
          label={t('ji-filager.layout.label')}
        />
      </div>
    </div>

    {#each groups as group (group.dryer ? '\u0000dryer' : group.title)}
      {@const place = order !== 'location' || group.dryer === true}
      <Card>
        <CardContent>
          {#if order === 'location'}
            <h2 class="text-sm text-muted-foreground">
              {group.dryer
                ? t('ji-filager.page.dryer')
                : group.title || t('ji-filager.page.noPlace')} ({group.spools
                .length})
            </h2>
          {/if}
          {#if layout === 'table'}
            <SpoolTable
              {stock}
              spools={group.spools}
              {place}
              action={assignButton}
            />
          {:else if layout === 'cards'}
            <div
              class="grid grid-cols-2 gap-3 sm:grid-cols-3 md:grid-cols-4 lg:grid-cols-5 xl:grid-cols-6"
            >
              {#each group.spools as spool (spool.id)}
                <SpoolTile {stock} {spool} {place}>
                  {#snippet action()}{@render assignButton(spool)}{/snippet}
                </SpoolTile>
              {/each}
            </div>
          {:else}
            <div class="grid grid-cols-1 gap-x-6 lg:grid-cols-2">
              {#each group.spools as spool (spool.id)}
                <!-- On a phone the buttons take a line of their own, so the name
                     keeps the width. -->
                <div
                  class="flex min-w-0 flex-wrap items-center justify-end gap-x-2 sm:flex-nowrap"
                >
                  <div class="min-w-0 basis-full sm:flex-1 sm:basis-auto">
                    <SpoolRow {stock} {spool} {place} />
                  </div>
                  {@render assignButton(spool)}
                </div>
              {/each}
            </div>
          {/if}
        </CardContent>
      </Card>
    {:else}
      <p class="text-sm text-muted-foreground">{t('ji-filager.page.empty')}</p>
    {/each}
  {/if}
</div>

<ConfirmDialog
  open={chosen !== undefined}
  onOpenChange={(open) => {
    if (!open && !sending) chosen = undefined;
  }}
  variant="confirm"
  title={t('ji-filager.assign.title', {
    name: chosen?.spool.name ?? '',
    id: chosen?.spool.id ?? 0,
  })}
  description={t('ji-filager.assign.description')}
  confirmLabel={t('ji-filager.assign.confirm')}
  confirmDisabled={sending}
  onConfirm={() => void assign()}
/>

<AddSpoolDialog
  open={adding}
  builtin={stock?.backend === 'builtin'}
  onclose={() => {
    adding = false;
  }}
  onfilaments={() => {
    adding = false;
    cataloguing = true;
  }}
/>

<FilamentsDialog
  open={cataloguing}
  onclose={() => {
    cataloguing = false;
  }}
/>

<PromptDialog
  open={weighing !== undefined}
  onOpenChange={(open: boolean) => {
    if (!open && !changing) weighing = undefined;
  }}
  title={t('ji-filager.manage.setWeightTitle', {
    name: weighing?.name ?? '',
    id: weighing?.id ?? 0,
  })}
  description={t('ji-filager.manage.setWeightNote')}
  label={t('ji-filager.field.remaining')}
  value={weightText}
  onValueChange={(value: string) => {
    weightText = value;
    weightProblem = undefined;
  }}
  error={weightProblem}
  pending={changing}
  confirmLabel={t('ji-filager.manage.save')}
  onConfirm={() => void saveWeight()}
/>

<ConfirmDialog
  open={removing !== undefined}
  onOpenChange={(open) => {
    if (!open && !changing) removing = undefined;
  }}
  variant="destructive"
  title={t('ji-filager.manage.removeSpoolTitle', {
    name: removing?.name ?? '',
    id: removing?.id ?? 0,
  })}
  description={t(
    stock?.backend === 'builtin'
      ? 'ji-filager.manage.removeSpoolBuiltin'
      : 'ji-filager.manage.removeSpoolFilager',
  )}
  confirmLabel={t('ji-filager.manage.remove')}
  confirmDisabled={changing}
  onConfirm={() => void removeSpool()}
/>
