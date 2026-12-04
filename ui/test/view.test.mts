import assert from 'node:assert/strict';
import { test } from 'node:test';

import {
  basesOf,
  coloursOf,
  differs,
  fullness,
  grouped,
  isDryerSlot,
  isLow,
  layoutOf,
  matching,
  paintOf,
  woundInset,
} from '../src/view.ts';

const spool = (id: number, over = {}) => ({
  id,
  name: `S${id}`,
  material: 'PLA',
  vendor: null,
  color: null,
  colors: null,
  remaining: 500,
  initial: 1000,
  location: null,
  ...over,
});

test('a material is compared by its kind', () => {
  assert.equal(differs('PLA', 'PLA+ Silk'), false);
  assert.equal(differs('PETG', 'PLA Wood'), true);
  assert.equal(differs(undefined, 'PLA'), false);
  assert.equal(differs('PLA', null), false);
  assert.deepEqual(
    basesOf([
      spool(1, { material: 'PLA+ Silk' }),
      spool(2, { material: 'PETG Gloss' }),
      spool(3),
      spool(4, { material: null }),
    ]),
    ['PETG', 'PLA'],
  );
});
test('colours', () => {
  assert.deepEqual(coloursOf(spool(1, { color: 'ff0000' })), ['#ff0000']);
  assert.match(
    paintOf(spool(1, { colors: 'ff0000,00ff00' })),
    /^conic-gradient\(#ff0000 0deg 180deg, #00ff00 180deg 360deg\)$/,
  );
  assert.equal(paintOf(spool(1, { color: 'red;url(x)' })), 'transparent');
});
test('weight', () => {
  assert.equal(isLow(spool(1, { remaining: 0 })), true);
  assert.equal(isLow(spool(1, { remaining: null })), false);
  assert.equal(fullness(spool(1)), 50);
  assert.equal(fullness(spool(1, { remaining: 1100 })), 100);
  assert.equal(fullness(spool(1, { initial: null })), undefined);
});
test('search takes every word, and the filters add up', () => {
  const all = [
    spool(1, { name: 'Walnut Wood', location: 'Półka E' }),
    spool(2, { name: 'Grey', material: 'PETG', remaining: 10 }),
  ];
  const ids = (choice: object) =>
    matching(all, { query: '', base: '', low: false, ...choice }).map(
      (one) => one.id,
    );
  assert.deepEqual(ids({ query: 'półka walnut' }), [1]);
  assert.deepEqual(ids({ base: 'PETG' }), [2]);
  assert.deepEqual(ids({ base: 'PLA', low: true }), []);
});
test('places are groups, the nameless one last', () => {
  const all = [
    spool(1),
    spool(2, { location: 'Półka B' }),
    spool(3, { location: 'Półka A' }),
  ];
  assert.deepEqual(
    grouped(all, 'location').map((one) => one.title),
    ['Półka A', 'Półka B', ''],
  );
  assert.deepEqual(
    grouped(
      [spool(1, { remaining: null }), spool(2, { remaining: 5 })],
      'remaining',
    )[0].spools.map((one) => one.id),
    [2, 1],
  );
  assert.deepEqual(grouped([], 'name'), []);
});

test('a stored view is used only when it is one of the three', () => {
  assert.equal(layoutOf('cards'), 'cards');
  assert.equal(layoutOf('table'), 'table');
  assert.equal(layoutOf('grid'), 'rows');
  assert.equal(layoutOf(null), 'rows');
});

test('the wound filament reaches from the hub to the flange', () => {
  assert.equal(woundInset(spool(1, { remaining: 1000 })), 4);
  assert.equal(woundInset(spool(2, { remaining: 0 })), 36);
  assert.equal(woundInset(spool(3, { remaining: 500 })), 20);
  assert.equal(woundInset(spool(4, { remaining: null })), 4);
});

test('the dryer slots make one group, first, in slot order', () => {
  const all = [
    spool(1, { location: 'Półka A' }),
    spool(2, { location: 'Komora B · 1' }),
    spool(3, { location: 'Komora A · 2' }),
    spool(4, { location: 'Komora A · 1' }),
    spool(5),
  ];
  const groups = grouped(all, 'location');
  assert.deepEqual(
    groups.map((one) => [one.title, one.dryer === true]),
    [
      ['', true],
      ['Półka A', false],
      ['', false],
    ],
  );
  assert.deepEqual(
    groups[0].spools.map((one) => one.id),
    [4, 3, 2],
  );
  assert.equal(isDryerSlot('Półka A'), false);
  assert.equal(isDryerSlot('Prusa CORE One+ Gen 2 - Toolhead 0'), false);
});
