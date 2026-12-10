import { Redirect, useLocalSearchParams } from 'expo-router';

/** Legacy M13 route: redirects directly into the live level-gated training catalog. */
export default function AcademyCourseRedirect() {
  const { id } = useLocalSearchParams<{ id?: string }>();
  return <Redirect href={id ? { pathname: '/training/register', params: { courseId: id } } : '/training/register'} />;
}
