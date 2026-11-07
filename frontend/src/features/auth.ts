export const passwordRules = {
  length: (pw: string) => pw.length >= 8,
  digit: (pw: string) => /\d/.test(pw),
};

export function isValidPassword(pw: string) {
  return passwordRules.length(pw) && passwordRules.digit(pw);
}

/** 0 = empty · 1 = weak · 2 = medium (8+ chars with a digit) · 3 = strong (10+, letters, digit, symbol) */
export function passwordScore(pw: string): 0 | 1 | 2 | 3 {
  if (!pw) return 0;
  if (pw.length >= 10 && /\d/.test(pw) && /\p{L}/u.test(pw) && /[^\p{L}\d]/u.test(pw)) return 3;
  if (isValidPassword(pw)) return 2;
  return 1;
}

/** "99112233" → "9911 2233" */
export function formatPhone(digits: string) {
  return digits.replace(/(\d{4})(?=\d)/g, '$1 ');
}
