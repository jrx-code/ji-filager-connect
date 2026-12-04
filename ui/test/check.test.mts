import assert from 'node:assert/strict';
import { test } from 'node:test';

import { canChange, gramsNeeded, isBusy, verdict } from '../src/check.ts';

test('the need is the sum of the used filaments', () => {
  assert.equal(
    gramsNeeded([
      { used: true, filament_g: 10 },
      { used: false, filament_g: 5 },
      { filament_g: 2 },
    ]),
    12,
  );
});
test('a used filament without grams makes the need unknown', () => {
  assert.equal(
    gramsNeeded([{ used: true, filament_g: 10 }, { used: true }]),
    undefined,
  );
  assert.equal(gramsNeeded(undefined), undefined);
  assert.equal(gramsNeeded([]), undefined);
});
test('a missing number is never enough', () => {
  assert.equal(verdict(undefined, 100), 'unknown');
  assert.equal(verdict(10, null), 'unknown');
  assert.equal(verdict(10, 0), 'short');
  assert.equal(verdict(10, 10), 'enough');
});
test('a running print is busy', () => {
  assert.equal(isBusy('PRINTING'), true);
  assert.equal(isBusy('IDLE'), false);
  assert.equal(isBusy(null), false);
});
test('the spool changes only on a known, idle printer', () => {
  assert.equal(canChange({ known: true, state: 'IDLE' }), true);
  assert.equal(canChange({ known: true, state: 'FINISHED' }), true);
  assert.equal(canChange({ known: true, state: 'PRINTING' }), false);
  assert.equal(canChange({ known: true, state: 'OFFLINE' }), false);
  assert.equal(canChange({ known: true, state: null }), false);
  assert.equal(canChange({ known: false, state: 'IDLE' }), false);
});

test('the built-in stock may always change the spool', () => {
  assert.equal(canChange({ known: true, state: null }, 'builtin'), true);
  assert.equal(canChange({ known: true, state: null }, 'filager'), false);
  assert.equal(canChange({ known: true, state: 'PRINTING' }), false);
});
