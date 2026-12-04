<script lang="ts">
  import { heldHost } from './host';
  import { follows, heldStock, loadedSpool } from './stock.svelte';
  import Swatch from './swatch.svelte';
  import { isLow } from './view';

  interface Props {
    deviceId: string;
  }

  let { deviceId }: Props = $props();

  const host = heldHost();
  const t = host.t;
  const store = heldStock();

  $effect(() => store.watch());

  const stock = $derived(store.stock);
  const name = $derived(host.fleet.device(deviceId)?.name);
  const spool = $derived(stock ? loadedSpool(stock) : undefined);
</script>

{#if store.failed}
  <span class="text-sm text-muted-foreground"
    >{t('ji-filager.unavailable')}</span
  >
{:else if stock && follows(stock, name)}
  <span class="text-sm text-muted-foreground">
    {#if !stock.printer.known}
      {t('ji-filager.card.unknown')}
    {:else if !spool}
      {t('ji-filager.card.none')}
    {:else if spool.remaining === null}
      #{spool.id} {spool.name}
    {:else}
      <Swatch {spool} class="size-3" />
      {t(isLow(spool) ? 'ji-filager.card.low' : 'ji-filager.card.spool', {
        id: spool.id,
        name: spool.name,
        grams: Math.round(spool.remaining),
      })}
    {/if}
  </span>
{/if}
