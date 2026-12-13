import manifest from './asset-manifest.json';

const urls = import.meta.glob<string>('./**/*.webp', {
  eager: true,
  query: '?url',
  import: 'default',
});

export interface AssetEntry {
  path: string;
  width: number;
  height: number;
  source: string;
  kind: string;
  alpha: boolean;
}

export interface EffectArtEntry {
  asset: string;
  placeholder: boolean;
}

const catalog = manifest.assets as Record<string, AssetEntry>;
const effects = manifest.effects as Record<string, EffectArtEntry>;

export function assetUrl(key: string): string | undefined {
  const item = catalog[key];
  if (!item) {
    return undefined;
  }
  return urls[`./${item.path}`];
}

export function effectArt(effectId: string): { url: string | undefined; placeholder: boolean } {
  const item = effects[effectId];
  return {
    url: item ? assetUrl(item.asset) : undefined,
    placeholder: !item || item.placeholder,
  };
}

export function digitAssetUrl(digit: number): string | undefined {
  if (digit < 0 || digit > 9) {
    return undefined;
  }
  return assetUrl(`digit_${digit}`);
}

export { manifest };
