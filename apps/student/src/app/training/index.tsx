import { Redirect } from 'expo-router';

/** Legacy standalone /training route: academy training now lives in the Хөтөлбөр (/choose) tab. */
export default function TrainingHomeRedirect() {
  return <Redirect href="/choose" />;
}
