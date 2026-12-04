<script lang="ts">
  import { coloursOf, paintOf, type Spool, woundInset } from './view';

  interface Props {
    spool: Spool;
    class?: string;
  }

  let { spool, class: size = 'size-24' }: Props = $props();

  const known = $derived(coloursOf(spool).length > 0);
  // Thin dark rings over the colour read as wound filament.
  const winding =
    'repeating-radial-gradient(circle, transparent 0 2px, rgb(0 0 0 / 0.14) 2px 3px)';
  const wound = $derived(
    known ? `${winding}, ${paintOf(spool)}` : 'transparent',
  );
</script>

<!-- The spool seen from the side: the flange, the filament wound on it as far
     out as the spool is full, and the hub. A dashed ring is an unknown colour.
     The name and weight beside it carry the text. -->
<span
  aria-hidden="true"
  class={[
    'relative inline-block shrink-0 rounded-full border-2 border-border bg-secondary',
    size,
  ]}
>
  <span
    class={[
      'absolute rounded-full border border-border',
      !known && 'border-dashed',
    ]}
    style:inset={`${String(woundInset(spool))}%`}
    style:background={wound}
  ></span>
  <span
    class="absolute rounded-full border-2 border-border bg-background"
    style:inset="36%"
  ></span>
</span>
