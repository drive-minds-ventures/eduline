export interface MePrefs {
  avatar?: { kind: 'photo' | 'emoji' | 'face'; value: string; ring?: string };
  mood?: { emoji: string; text: string; until?: string };
  /** The person's own pictures (ids), newest first; look.photo and the home picture choose from these. */
  photos?: string[];
  /** Tasks finished since the person planted the garden. Here and not in fun, so resetting the Fun tab keeps the garden. */
  garden?: number;
  /** The three-step setup was finished or skipped. */
  setup?: boolean;
}
