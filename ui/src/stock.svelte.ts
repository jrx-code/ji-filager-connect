// The one copy of Filager's answer every view of this module draws from.
import type { ModuleHost } from '@prusa/connect-ui/slots';
import { bind, type components } from 'ji-filager-client';

export type Stock = components['schemas']['Stock'];
export type Spool = components['schemas']['Spool'];
export type Catalog = components['schemas']['Catalog'];
export type Filament = components['schemas']['Filament'];
export type Place = components['schemas']['Place'];
export type NewSpool = components['schemas']['NewSpool'];
export type NewFilament = components['schemas']['NewFilament'];

/** Filager's own page of one spool, or nothing for the built-in stock. */
export const spoolHref = (stock: Stock, spool: Spool): string | undefined =>
  stock.backend === 'filager' && stock.filager_url
    ? `${stock.filager_url}/?spool=${String(spool.id)}`
    : undefined;

const REFRESH_MS = 30_000;

export class StockStore {
  stock = $state.raw<Stock | undefined>(undefined);
  failed = $state(false);
  readonly #read: (signal: AbortSignal) => Promise<Stock>;
  readonly #assign: (id: number, expected: number) => Promise<unknown>;
  readonly #routes: ReturnType<typeof bind>;
  readonly #signal: AbortSignal;
  #watchers = 0;
  #timer: ReturnType<typeof setInterval> | undefined;

  constructor(host: ModuleHost) {
    const routes = bind(host.client);
    this.#routes = routes;
    this.#read = (signal) => routes.readStock({}, signal);
    this.#assign = (id, expected) =>
      routes.assignSpool({ body: { id, expected } }, host.signal);
    this.#signal = host.signal;
    host.signal.addEventListener('abort', () => {
      clearInterval(this.#timer);
    });
  }

  // A failed read drops the old answer: a stale weight is worse than none.
  async refresh(): Promise<void> {
    try {
      this.stock = await this.#read(this.#signal);
      this.failed = false;
    } catch {
      if (this.#signal.aborted) return;
      this.stock = undefined;
      this.failed = true;
    }
  }

  /** Puts a spool on the printer, then reads what Filager holds now. */
  async assign(spool: Spool, expected: number): Promise<void> {
    try {
      await this.#assign(spool.id, expected);
    } finally {
      await this.refresh();
    }
  }

  /** The filament profiles and places the management dialogs choose from. */
  catalog(): Promise<Catalog> {
    return this.#routes.readCatalog({}, this.#signal);
  }

  /** Runs one change to the stock, then reads the stock again, also after a refusal. */
  async #change<T>(run: () => Promise<T>): Promise<T> {
    try {
      return await run();
    } finally {
      await this.refresh();
    }
  }

  addSpool(body: NewSpool): Promise<Spool> {
    return this.#change(() => this.#routes.addSpool({ body }, this.#signal));
  }

  removeSpool(id: number): Promise<unknown> {
    return this.#change(() =>
      this.#routes.removeSpool({ body: { id } }, this.#signal),
    );
  }

  setWeight(id: number, remaining: number): Promise<Spool> {
    return this.#change(() =>
      this.#routes.setSpoolWeight({ body: { id, remaining } }, this.#signal),
    );
  }

  addFilament(body: NewFilament): Promise<Filament> {
    return this.#routes.addFilament({ body }, this.#signal);
  }

  removeFilament(id: number): Promise<unknown> {
    return this.#routes.removeFilament({ body: { id } }, this.#signal);
  }

  /** Reads while at least one view is drawn. Returns the way to stop. */
  watch(): () => void {
    this.#watchers += 1;
    if (this.#watchers === 1) {
      void this.refresh();
      this.#timer = setInterval(() => void this.refresh(), REFRESH_MS);
    }

    return () => {
      this.#watchers -= 1;
      if (this.#watchers === 0) clearInterval(this.#timer);
    };
  }
}

/** Whether Filager follows this printer. An empty setting means every printer. */
export const follows = (stock: Stock, printerName: string | undefined) =>
  stock.connect_printer === '' || stock.connect_printer === printerName;

export const loadedSpool = (stock: Stock): Spool | undefined =>
  stock.spools.find((spool) => spool.id === stock.printer.spool_id);

let held: StockStore | undefined;

export const holdStock = (host: ModuleHost): void => {
  held = new StockStore(host);
};

export const heldStock = (): StockStore => {
  if (!held) throw new Error('the ji-filager module drew before its setup ran');

  return held;
};
