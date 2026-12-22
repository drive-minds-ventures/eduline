import { Redirect } from 'expo-router';

// Old phone-verification links restart signup. Email is checked before account creation.
export default function VerifyScreen() {
  return <Redirect href="/sign-up" />;
}
