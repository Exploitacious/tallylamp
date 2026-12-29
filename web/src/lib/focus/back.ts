/**
 * What Back does while somebody is typing. Over a sheet it closes the sheet, typed into or not: Escape closes what is on top. On a
 * page it first only leaves the field, and on a TV goes back with the same press. True when leaving the field is all it did.
 */
export function leftTheField(active: Element | null, layers: number, tv: boolean): boolean {
  if (!(active instanceof HTMLInputElement) || layers > 0) return false;
  active.blur();
  return !tv;
}
