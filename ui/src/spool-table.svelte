<script lang="ts">
  import type { Snippet } from 'svelte';

  import {
    Table,
    TableBody,
    TableCell,
    TableHead,
    TableHeader,
    TableRow,
  } from '@prusa/connect-ui/primitives';

  import { heldHost } from './host';
  import { spoolHref, type Stock } from './stock.svelte';
  import Swatch from './swatch.svelte';
  import { fullness, isLow, type Spool } from './view';

  interface Props {
    stock: Stock;
    spools: Spool[];
    place?: boolean;
    action: Snippet<[Spool]>;
  }

  let { stock, spools, place = true, action }: Props = $props();

  const t = heldHost().t;
  const share = (spool: Spool): string => {
    const full = fullness(spool);

    return full === undefined ? '' : `${String(Math.round(full))} %`;
  };
</script>

<!-- Fixed column widths, so the tables of the shelves line up. -->
<Table class="table-fixed">
  <TableHeader>
    <TableRow>
      <TableHead>{t('ji-filager.list.spool')}</TableHead>
      <TableHead class="w-40">{t('ji-filager.list.material')}</TableHead>
      <TableHead class="hidden w-32 md:table-cell"
        >{t('ji-filager.list.vendor')}</TableHead
      >
      {#if place}
        <TableHead class="hidden w-32 sm:table-cell"
          >{t('ji-filager.list.place')}</TableHead
        >
      {/if}
      <TableHead class="w-24 text-right">{t('ji-filager.list.left')}</TableHead>
      <TableHead class="hidden w-20 text-right md:table-cell"
        >{t('ji-filager.list.share')}</TableHead
      >
      <TableHead class="w-36"
        ><span class="sr-only">{t('ji-filager.assign.button')}</span></TableHead
      >
    </TableRow>
  </TableHeader>
  <TableBody>
    {#each spools as spool (spool.id)}
      {@const low = isLow(spool)}
      <TableRow>
        <TableCell>
          {@const href = spoolHref(stock, spool)}
          <svelte:element
            this={href ? 'a' : 'div'}
            {href}
            target={href ? '_blank' : undefined}
            rel={href ? 'noopener noreferrer' : undefined}
            aria-label={href
              ? t('ji-filager.page.open', { name: spool.name })
              : undefined}
            class={[
              'flex min-w-0 items-center gap-2',
              href && 'hover:underline',
            ]}
          >
            <Swatch {spool} class="size-4" />
            <span class="truncate">{spool.name}</span>
            <span class="text-muted-foreground">#{spool.id}</span>
          </svelte:element>
        </TableCell>
        <TableCell class="truncate">{spool.material ?? ''}</TableCell>
        <TableCell class="hidden truncate md:table-cell"
          >{spool.vendor ?? ''}</TableCell
        >
        {#if place}
          <TableCell class="hidden truncate sm:table-cell"
            >{spool.location ?? ''}</TableCell
          >
        {/if}
        <TableCell
          class={[
            'text-right whitespace-nowrap tabular-nums',
            low && 'font-bold text-destructive',
          ]}
        >
          {spool.remaining === null
            ? t('ji-filager.page.noWeight')
            : t('ji-filager.page.grams', {
                grams: Math.round(spool.remaining),
              })}
        </TableCell>
        <TableCell
          class="hidden text-right whitespace-nowrap text-muted-foreground tabular-nums md:table-cell"
          >{share(spool)}</TableCell
        >
        <TableCell class="text-right">{@render action(spool)}</TableCell>
      </TableRow>
    {/each}
  </TableBody>
</Table>
