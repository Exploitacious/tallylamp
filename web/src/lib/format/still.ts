/** The times "Still watching?" can be asked after, as choices: "Never", "After 1 hour" to "After 8 hours". */
export const stillChoices = [0, 1, 2, 3, 4, 5, 6, 7, 8].map((h) => ({
  value: String(h),
  label: h === 0 ? 'Never' : `After ${h === 1 ? '1 hour' : `${h} hours`}`,
}));
