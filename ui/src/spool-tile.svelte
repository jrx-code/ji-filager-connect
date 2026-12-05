<script lang="ts">
  import type { Snippet } from 'svelte';

  import { heldHost } from './host';
  import SpoolReel from './spool-reel.svelte';
  import { spoolHref, type Stock } from './stock.svelte';
  import { isLow, type Spool } from './view';

  interface Props {
    stock: Stock;
    spool: Spool;
    place?: boolean;
    action?: Snippet;
  }

  let { stock, spool, place = true, action }: Props = $props();

  const t = heldHost().t;
  const href = $derived(spoolHref(stock, spool));
  const low = $derived(isLow(spool));
  const details = $derived(
    [spool.material, spool.vendor].filter(Boolean).join(' · '),
  );
</script>

<div
  class="flex min-w-0 flex-col items-center gap-2 rounded-md border border-border p-2 text-center text-sm"
>
  <svelte:element
    this={href ? 'a' : 'div'}
    {href}
    target={href ? '_blank' : undefined}
    rel={href ? 'noopener noreferrer' : undefined}
    aria-label={href
      ? t('ji-filager.page.open', { name: spool.name })
      : undefined}
    class="flex w-full min-w-0 flex-col items-center gap-1 rounded-sm p-1 hover:bg-secondary"
  >
    <SpoolReel {spool} class="size-24" />
    <span class="line-clamp-2 min-h-10 w-full font-bold break-words"
      >{spool.name}</span
    >
    <span class="w-full truncate text-muted-foreground"
      >#{spool.id}{details ? ` · ${details}` : ''}</span
    >
    {#if place && spool.location}
      <span class="w-full truncate text-muted-foreground">{spool.location}</span
      >
    {/if}
    <span
      class={[
        'whitespace-nowrap tabular-nums',
        low && 'font-bold text-destructive',
      ]}
    >
      {spool.remaining === null
        ? t('ji-filager.page.noWeight')
        : t('ji-filager.page.grams', { grams: Math.round(spool.remaining) })}
    </span>
  </svelte:element>
  {@render action?.()}
</div>
