import AsyncStorage from '@react-native-async-storage/async-storage';
import { useEffect, useState } from 'react';

const key = 'eduline.skipWelcome';

export async function rememberSignup() {
  // Keep an explicit choice on shared devices.
  if ((await AsyncStorage.getItem(key)) === null) await AsyncStorage.setItem(key, '1');
}

export function useSkipWelcome() {
  const [skip, setSkip] = useState<boolean>();
  useEffect(() => {
    let active = true;
    void AsyncStorage.getItem(key).catch(() => null).then(value => {
      if (active) setSkip(value === '1');
    });
    return () => { active = false; };
  }, []);
  return skip;
}

export async function saveSkipWelcome(skip: boolean) {
  await AsyncStorage.setItem(key, skip ? '1' : '0');
}
