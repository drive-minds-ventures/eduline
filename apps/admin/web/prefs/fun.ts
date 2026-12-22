export type PetKind = 'cat' | 'corgi' | 'horse' | 'eagle';
export type CheerStyle = 'confetti' | 'fireworks' | 'hats' | 'plane' | 'none';
export type Ambient = 'rain' | 'cafe' | 'river';
export interface FunPrefs {
  pet?: { kind: PetKind; name?: string; place?: 'side' | 'corner' };
  /** The garden also stands in the sidebar. What has grown is in me.garden. */
  gardenInSide?: boolean;
  cheer?: CheerStyle;
  /** Background sound, 0 to 100. It never starts by itself, so what played last isn't kept. */
  ambientVolume?: number;
  pointer?: 'big' | 'paw' | 'star' | 'feather';
  feel?: 'calm' | 'bouncy';
}
