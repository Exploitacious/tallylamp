/** Who uses a device, in words. What each means is the server's rule (internal/auth/people.go). */
export const trustOptions = [
  { value: 'personal', label: 'Personal', note: 'Skips profile PINs, except when leaving a child profile.' },
  { value: 'shared', label: 'Shared', note: 'Asks for a PIN when switching to a protected profile.' },
  { value: 'kid', label: "Child's device", note: 'Requires a PIN for every profile change.' },
];
/** The TV of the living room. What happens then, and to whom, is docs/LINE.md, "A screen that comes first". */
export const first = {
  label: 'Give this device priority',
  note: 'Starting a different stream here can stop playback on another device without asking. The other viewer gets a message and keeps their place.',
};
export const trustName = (t: string | undefined) => trustOptions.find((o) => o.value === t)?.label ?? 'Shared';
