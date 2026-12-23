import type { Variant } from '../api/model';

/** What a label promises, in the words people use for it. */
export function claimWords(v: Pick<Variant, 'label' | 'claimed'>): string {
  const h = v.claimed.height ?? 0;
  if (h >= 2160) return '4K';
  if (h >= 1080) return 'Full HD';
  if (h >= 720) return 'HD';
  if (h > 0) return 'SD';
  return v.label;
}

/**
 * The provider's word beside what playing it showed: "Says 4K, is 720p50". A label that tells the truth gets one word, not two.
 * `measured` is the server's short form, "1080p60".
 */
export function pictureWords(v: Pick<Variant, 'label' | 'claimed'>, measured: string | undefined): string {
  const says = claimWords(v);
  const claims = v.claimed.height ?? 0;
  if (!measured) return claims ? `Says ${says}, not tried yet` : 'Not tried yet';
  const is = Number(/^\d+/.exec(measured)?.[0] ?? 0);
  if (!claims || !is) return `Is ${measured}`;
  // Pictures are cut to odd heights: 1088 and 1072 lines are both Full HD.
  return Math.abs(is - claims) <= claims * 0.06 ? `${measured}, as it says` : `Says ${says}, is ${measured}`;
}
