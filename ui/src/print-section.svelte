<script lang="ts">
  import { Badge } from '@prusa/connect-ui/primitives';
  import { parseFileRef, printDialogContext } from '@prusa/connect-ui/slots';

  import { gramsNeeded, isBusy, verdict } from './check';
  import { heldHost } from './host';
  import { follows, heldStock, loadedSpool } from './stock.svelte';
  import Swatch from './swatch.svelte';
  import { differs } from './view';

  interface Props {
    fileRef: string;
  }

  let { fileRef }: Props = $props();

  const host = heldHost();
  const t = host.t;
  const store = heldStock();
  const dialog = printDialogContext();

  let needed = $state<number | undefined>(undefined);
  let material = $state<string | undefined>(undefined);

  $effect(() => store.watch());

  $effect(() => {
    const file = parseFileRef(fileRef);
    let current = true;
    needed = undefined;
    material = undefined;
    if (file) {
      host.client
        .statStorageEntry(
          { path: { storage: file.storage }, query: { path: file.path } },
          host.signal,
        )
        .then((entry) => {
          if (!current) return;
          needed = gramsNeeded(entry.print?.filaments ?? undefined);
          // One toolhead: the file's first used filament is the one it prints.
          material = entry.print?.filaments?.find(
            (one) => one.used !== false,
          )?.material;
        })
        .catch(() => undefined);
    }

    return () => {
      current = false;
    };
  });

  const stock = $derived(store.stock);
  const spool = $derived(stock ? loadedSpool(stock) : undefined);
  const result = $derived(verdict(needed, spool?.remaining));
  const followed = $derived(
    stock !== undefined &&
      dialog.selected.some((id) => follows(stock, host.fleet.device(id)?.name)),
  );
</script>

{#if store.failed}
  <p class="text-sm text-muted-foreground">{t('ji-filager.unavailable')}</p>
{:else if stock && followed}
  <div class="flex flex-col gap-2 text-sm">
    {#if !stock.printer.known}
      <p class="text-muted-foreground">{t('ji-filager.card.unknown')}</p>
    {:else if !spool}
      <p class="text-muted-foreground">{t('ji-filager.card.none')}</p>
    {:else}
      <p class="flex items-center gap-2">
        <Swatch {spool} />#{spool.id}
        {spool.name}
      </p>
      {#if differs(material, spool.material)}
        <Badge variant="destructive">
          {t('ji-filager.print.material', {
            file: material ?? '',
            spool: spool.material ?? '',
          })}
        </Badge>
      {/if}
      {#if result === 'unknown'}
        <Badge variant="secondary">{t('ji-filager.print.unknown')}</Badge>
      {:else}
        <Badge variant={result === 'short' ? 'destructive' : 'secondary'}>
          {t(`ji-filager.print.${result}`, {
            needed: Math.ceil(needed ?? 0),
            remaining: Math.floor(spool.remaining ?? 0),
          })}
        </Badge>
      {/if}
      {#if isBusy(stock.printer.state)}
        <p class="text-muted-foreground">{t('ji-filager.print.busy')}</p>
      {/if}
    {/if}
  </div>
{/if}
