import { NewsFeedScreen } from '@/features/news/NewsFeedScreen';

/** Мэдээ: the posts the parent's children see (M40's list, as a tab). */
export default function GuardianContentScreen() {
  return <NewsFeedScreen inTabs />;
}
