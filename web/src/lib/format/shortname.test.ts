import { expect, it } from 'vitest';
import { shortName } from './words';

it.each([
  ['ABC 25 Fairmont', 'ABC 25'],
  ['Fox 30 Fairmont', 'Fox 30'],
  ['PBS Fairmont', 'PBS'],
  ['CNN International', 'CNN'],
  ['The Weather Channel', 'Weather'],
  ['Meridian News', 'Meridian'],
  ['Investigation Discovery', 'ID'],
  ['ESPN2', 'ESPN2'],
])('%s is %s on a plate', (name, short) => expect(shortName(name)).toBe(short));
