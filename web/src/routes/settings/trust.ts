/** Whose screen a screen is, in words. What each means is the server's rule (internal/auth/people.go). */
export const trustOptions = [
  { value: 'personal', label: "One person's", note: 'Does not ask for a PIN, except to leave a kid' },
  { value: 'shared', label: "Everybody's", note: 'Asks for a PIN where a person has one' },
  { value: 'kid', label: "A kid's", note: 'Asks for a PIN before any change of person' },
];
export const trustName = (t: string | undefined) => trustOptions.find((o) => o.value === t)?.label ?? "Everybody's";
