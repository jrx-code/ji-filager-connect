<script lang="ts">
  import { coloursOf, type Paint, paintOf } from './view';

  interface Props {
    spool: Paint;
    class?: string;
  }

  let { spool, class: size = 'size-4' }: Props = $props();

  const known = $derived(coloursOf(spool).length > 0);
</script>

<!-- A dashed ring is an unknown colour. The name beside it carries the text. -->
<span
  aria-hidden="true"
  class={[
    'inline-block shrink-0 rounded-full border border-muted-foreground/40',
    !known && 'border-dashed',
    size,
  ]}
  style:background={paintOf(spool)}
></span>
