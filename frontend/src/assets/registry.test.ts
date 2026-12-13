import { describe, expect, it } from 'vitest';
import { assetUrl, digitAssetUrl, effectArt, manifest } from './registry';

describe('asset registry', () => {
  it('resolves all 35 local webp assets from asset-manifest.json', () => {
    const keys = Object.keys(manifest.assets);
    expect(keys.length).toBe(35);
    for (const key of keys) {
      const url = assetUrl(key);
      expect(url, `missing resolved url for asset ${key}`).toBeTruthy();
    }
  });

  it('resolves digit_0 through digit_9 and returns undefined for out-of-range digits', () => {
    for (let d = 0; d <= 9; d++) {
      expect(digitAssetUrl(d)).toBeTruthy();
    }
    expect(digitAssetUrl(-1)).toBeUndefined();
    expect(digitAssetUrl(10)).toBeUndefined();
  });

  it('resolves all 7 single effects and 14 combo effects', () => {
    const effectIds = Object.keys(manifest.effects);
    expect(effectIds.length).toBe(21);
    for (const id of effectIds) {
      const art = effectArt(id);
      expect(art.url, `missing art for effect ${id}`).toBeTruthy();
    }
  });
});
