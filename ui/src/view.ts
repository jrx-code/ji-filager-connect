// What the views show about a spool, as plain functions.
import type { components } from 'ji-filager-client';

export type Spool = components['schemas']['Spool'];

/** What a swatch needs: the colour fields of a spool or a filament profile. */
export type Paint = Pick<Spool, 'color' | 'colors'>;

export const LOW_GRAMS = 200;

export type Order = 'location' | 'remaining' | 'name';

/**
 * How the stock is drawn, in Connect's own view names: `table` is the dense
 * list, `rows` the two columns of rows the page always had, `cards` a tile
 * with a large spool per spool.
 */
export type Layout = 'table' | 'rows' | 'cards';

export const LAYOUTS: readonly Layout[] = ['table', 'rows', 'cards'];

/** A stored choice, or the rows when nothing usable was stored. */
export const layoutOf = (stored: string | null | undefined): Layout =>
  LAYOUTS.find((one) => one === stored) ?? 'rows';

/**
 * How far in from the flange the wound filament reaches, in percent of the
 * spool's width: 4 for a full spool, 36 (the hub) for an empty one. A spool
 * without the two weights is drawn full.
 */
export const woundInset = (spool: Spool): number =>
  36 - 0.32 * (fullness(spool) ?? 100);

/** PLA of `PLA+ Silk`, PETG of `PETG Carbon Fiber`. */
export const baseOf = (material: string | null | undefined): string =>
  (material ?? '').trim().split(/[\s+]/)[0]?.toUpperCase() ?? '';

/** Whether two materials are known and of another kind. */
export const differs = (
  file: string | null | undefined,
  spool: string | null | undefined,
): boolean => {
  const [a, b] = [baseOf(file), baseOf(spool)];

  return a !== '' && b !== '' && a !== b;
};

export const isLow = (spool: Spool): boolean =>
  spool.remaining !== null && spool.remaining < LOW_GRAMS;

/** The colours as #RRGGBB, several for a multicolour spool, none when unknown. */
export const coloursOf = (spool: Paint): string[] =>
  (spool.colors ?? spool.color ?? '')
    .split(',')
    .map((one) => one.trim().replace('#', ''))
    .filter((one) => /^[0-9a-f]{6}$/i.test(one))
    .map((one) => `#${one}`);

/** A CSS background: one colour, or equal slices of several. */
export const paintOf = (spool: Paint): string => {
  const colours = coloursOf(spool);
  if (colours.length < 2) return colours[0] ?? 'transparent';
  const slice = 360 / colours.length;

  return `conic-gradient(${colours
    .map(
      (one, index) =>
        `${one} ${String(index * slice)}deg ${String((index + 1) * slice)}deg`,
    )
    .join(', ')})`;
};

/** How full the spool is, 0 to 100, or undefined when a number is missing. */
export const fullness = (spool: Spool): number | undefined =>
  spool.remaining === null || spool.initial === null || spool.initial <= 0
    ? undefined
    : Math.min(100, Math.max(0, (spool.remaining / spool.initial) * 100));

export const basesOf = (spools: readonly Spool[]): string[] =>
  [...new Set(spools.map((one) => baseOf(one.material)))]
    .filter((one) => one !== '')
    .sort();

const text = (spool: Spool): string =>
  [spool.id, spool.name, spool.material, spool.vendor, spool.location]
    .join(' ')
    .toLowerCase();

export interface Choice {
  query: string;
  base: string;
  low: boolean;
}

export const matching = (
  spools: readonly Spool[],
  { query, base, low }: Choice,
): Spool[] => {
  const words = query.toLowerCase().split(/\s+/).filter(Boolean);

  return spools.filter(
    (one) =>
      words.every((word) => text(one).includes(word)) &&
      (base === '' || baseOf(one.material) === base) &&
      (!low || isLow(one)),
  );
};

export interface Group {
  title: string;
  spools: Spool[];
  /** The dryer: every slot in one group, the slot shown on each spool. */
  dryer?: boolean;
}

const byName = (a: Spool, b: Spool) => a.name.localeCompare(b.name, 'pl');

const byPlace = (a: string, b: string) =>
  a.localeCompare(b, 'pl', { numeric: true });

/**
 * Filager names a dryer slot `<chamber> · <n>` (`Komora A · 1`), and nothing
 * else ends in a slot number.
 */
export const isDryerSlot = (location: string | null | undefined): boolean =>
  /^.+ · \d+$/.test(location ?? '');

/**
 * The spools in order. Only the order by place makes groups: the dryer first
 * as one group, then each shelf, the nameless one last.
 */
export const grouped = (spools: readonly Spool[], order: Order): Group[] => {
  if (order !== 'location') {
    const sorted = [...spools].sort((a, b) =>
      order === 'name'
        ? byName(a, b)
        : (a.remaining ?? Infinity) - (b.remaining ?? Infinity) || byName(a, b),
    );

    return sorted.length > 0 ? [{ title: '', spools: sorted }] : [];
  }
  const dryer = spools
    .filter((one) => isDryerSlot(one.location))
    .sort(
      (a, b) => byPlace(a.location ?? '', b.location ?? '') || byName(a, b),
    );
  const places = new Map<string, Spool[]>();
  for (const one of spools) {
    if (isDryerSlot(one.location)) continue;
    const place = one.location ?? '';
    places.set(place, [...(places.get(place) ?? []), one]);
  }
  const shelves = [...places]
    .sort(([a], [b]) => {
      if (a === '') return 1;
      if (b === '') return -1;

      return byPlace(a, b);
    })
    .map(([title, members]) => ({ title, spools: members.sort(byName) }));

  return dryer.length > 0
    ? [{ title: '', spools: dryer, dryer: true }, ...shelves]
    : shelves;
};
