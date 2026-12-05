<script lang="ts">
  import { heldHost } from './host';
  import { spoolHref, type Stock } from './stock.svelte';
  import SpoolReel from './spool-reel.svelte';
  import Swatch from './swatch.svelte';
  import { fullness, isLow, type Spool } from './view';

  interface Props {
    stock: Stock;
    spool: Spool;
    large?: boolean;
    place?: boolean;
    /** The large spool drawing in place of the swatch. */
    reel?: boolean;
  }

  let {
    stock,
    spool,
    large = false,
    place = true,
    reel = false,
  }: Props = $props();

  const t = heldHost().t;
  const href = $derived(spoolHref(stock, spool));
  const full = $derived(fullness(spool));
  const low = $derived(isLow(spool));
  const details = $derived(
    [spool.vendor, spool.material, place ? spool.location : null]
      .filter(Boolean)
      .join(' · '),
  );
</script>

<svelte:element
  this={href ? 'a' : 'div'}
  {href}
  target={href ? '_blank' : undefined}
  rel={href ? 'noopener noreferrer' : undefined}
  aria-label={href
    ? t('ji-filager.page.open', { name: spool.name })
    : undefined}
  class="flex items-center gap-3 rounded-sm p-2 text-sm hover:bg-secondary"
>
  {#if reel}
    <SpoolReel {spool} class="size-20" />
  {:else}
    <Swatch {spool} class={large ? 'size-10' : 'size-6'} />
  {/if}
  <span class="flex min-w-0 flex-1 flex-col">
    {#if large}
      <span class="line-clamp-2 text-base font-bold break-words">
        {spool.name}
        <span class="text-muted-foreground">#{spool.id}</span>
      </span>
    {:else}
      <span class="flex min-w-0 items-baseline gap-1">
        <span class="truncate">{spool.name}</span>
        <span class="shrink-0 text-muted-foreground">#{spool.id}</span>
      </span>
    {/if}
    <span class="truncate text-muted-foreground">{details}</span>
  </span>
  <span class="flex w-20 shrink-0 flex-col items-end gap-1">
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
    {#if full !== undefined}
      <span
        aria-hidden="true"
        class="h-1 w-full overflow-hidden rounded-full bg-secondary"
      >
        <span
          class={[
            'block h-full',
            low ? 'bg-destructive' : 'bg-muted-foreground',
          ]}
          style:width={`${String(full)}%`}
        ></span>
      </span>
    {/if}
  </span>
</svelte:element>
