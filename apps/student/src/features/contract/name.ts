const words = (s: string) =>
  s
    .toLowerCase()
    .split(/[\s.,-]+/)
    .filter(Boolean)
    .sort()
    .join(' ');

/**
 * The same words in any order and case ("Бат Болд", "болд БАТ"). The server checks a typed name the same way
 * for staff (backend: crm/confirm_signed.go sameName).
 */
export const sameName = (a: string, b: string) => words(a) === words(b);
