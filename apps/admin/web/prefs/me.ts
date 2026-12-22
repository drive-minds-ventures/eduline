export interface MePrefs {
  avatar?: { kind: 'photo' | 'emoji' | 'face'; value: string; ring?: string };
  mood?: { emoji: string; text: string; until?: string };
  /** The person's own pictures (ids), newest first; look.photo and the home picture choose from these. */
  photos?: string[];
  /** The home picture's greeting: how to be called, own line, birthday "MM-DD", and which own photos it shows. */
  nickname?: string; quote?: string; birthday?: string; homePhotos?: string[];
  /** The three-step setup was finished or skipped. */
  setup?: boolean;
}
