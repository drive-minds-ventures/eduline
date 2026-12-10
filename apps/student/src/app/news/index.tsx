import { goBack } from '@/features/navigation';
import { NewsFeedScreen } from '@/features/news/NewsFeedScreen';

/** M40 — Мэдээ, зарлал (the list itself is shared with the parent view's Мэдээ tab). */
export default function NewsScreen() {
  return <NewsFeedScreen onBack={() => goBack('/')} />;
}
