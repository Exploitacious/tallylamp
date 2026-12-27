/** Lengths of time in full words, the way they are written everywhere: "30 seconds", "5 minutes", "2 hours". */
const said = (n: number, one: string) => `${n} ${one}${n === 1 ? '' : 's'}`;

/** Seconds as chosen for a skip: whole minutes are said as minutes. */
export const seconds = (v: number): string => (v >= 60 && v % 60 === 0 ? said(v / 60, 'minute') : said(v, 'second'));
/** Minutes added to a recording: none is said as "None". */
export const minutes = (v: number): string => (v === 0 ? 'None' : said(v, 'minute'));
export const hours = (v: number): string => said(v, 'hour');
