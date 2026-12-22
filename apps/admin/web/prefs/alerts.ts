export type Tone = 'ding' | 'pop' | 'bell' | 'marimba' | 'drop';
export interface QuietRange { from: string; to: string; days: number[] }
export interface SavedReply { id: string; text: string }
export interface ChatLook {
  bubble?: 'ocean' | 'forest' | 'rose' | 'violet' | 'sun' | 'ink';
  paper?: 'dots' | 'ulzii' | 'planes' | 'waves';
  text?: 'small' | 'large';
  /** What Enter does while writing; Shift or Ctrl with Enter does the other. */
  enter?: 'line';
}
export interface AlertPrefs {
  sound?: boolean;
  tone?: Tone;
  /** 0 to 100 */
  volume?: number;
  quiet?: QuietRange[];
  /** Pop-ups say who wrote, not what. */
  hideText?: boolean;
  /** Pop-ups for more than chat. */
  also?: { kt?: boolean; finance?: boolean; todos?: boolean; quiet?: boolean };
  /** Conversations without pop-ups and sound; their red count stays. */
  muted?: string[];
  replies?: SavedReply[];
  chat?: ChatLook;
}
