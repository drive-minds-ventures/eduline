import { Redirect } from 'expo-router';

/** The forms are in the one box with the documents now; chat cards and older links still open this route. */
export default function AdvisorFormsRedirect() {
  return <Redirect href="/documents" />;
}
