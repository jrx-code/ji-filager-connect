// What the print dialog says about the filament, as plain functions.
export type Verdict = 'enough' | 'short' | 'unknown';

interface Filament {
  readonly used?: boolean | undefined;
  readonly filament_g?: number | undefined;
}

/** Grams the print needs, or undefined when the file does not say. */
export const gramsNeeded = (
  filaments: readonly Filament[] | undefined,
): number | undefined => {
  const used = (filaments ?? []).filter((one) => one.used !== false);
  if (used.some((one) => one.used === true && one.filament_g === undefined))
    return undefined;
  const total = used.reduce((sum, one) => sum + (one.filament_g ?? 0), 0);

  return total > 0 ? total : undefined;
};

export const verdict = (
  needed: number | undefined,
  remaining: number | null | undefined,
): Verdict => {
  if (needed === undefined || remaining === null || remaining === undefined)
    return 'unknown';

  return remaining >= needed ? 'enough' : 'short';
};

const BUSY = new Set(['PRINTING', 'PAUSED', 'BUSY', 'ATTENTION', 'STOPPING']);

/**
 * Whether the spool may be changed now. Filager knows the printer and checks
 * again; the built-in stock does not know it, so it always may.
 */
export const canChange = (
  printer: { readonly known: boolean; readonly state: string | null },
  backend = 'filager',
): boolean =>
  backend === 'builtin' ||
  (printer.known &&
    printer.state !== null &&
    printer.state !== 'OFFLINE' &&
    !isBusy(printer.state));

/** A running print is booked only when it ends, so the weight is still too high. */
export const isBusy = (state: string | null): boolean =>
  state !== null && BUSY.has(state);
