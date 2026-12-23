/** Names of languages and countries, in English, from their codes. The browser's list of them is large: made when first needed. */
const names: { language?: Intl.DisplayNames; region?: Intl.DisplayNames } = {};
function of(kind: 'language' | 'region', code: string): string {
  try {
    return (names[kind] ??= new Intl.DisplayNames(['en'], { type: kind, fallback: 'code' })).of(code) ?? code;
  } catch {
    return code; // not a code at all: show what we were given
  }
}
export const langName = (code: string) => of('language', code);
/** Providers write UK where the standard says GB. */
export const countryName = (code: string) => (code === 'UK' ? 'United Kingdom' : of('region', code));

/** "English", "English and French", "English, French and Spanish". */
export function listWords(words: readonly string[], join = 'and'): string {
  if (words.length < 2) return words[0] ?? '';
  return `${words.slice(0, -1).join(', ')} ${join} ${words[words.length - 1]}`;
}

/** What most households pick from, before we know what the provider has. */
export const COMMON_LANGS = ['en', 'es', 'fr', 'de', 'it', 'pt', 'ar', 'hi', 'tr', 'pl', 'nl', 'el', 'ro', 'ru', 'sv'];
export const COMMON_COUNTRIES = ['US', 'UK', 'CA', 'AU', 'IE', 'FR', 'DE', 'ES', 'IT', 'MX', 'PT', 'NL'];
