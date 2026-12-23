/**
 * The mock's idea of now. `MOCK_NOW=2026-12-22T20:10:00` freezes the evening for screenshots: time still passes, but it starts
 * there every time the server does.
 */
const start = Date.now();
const wanted = process.env.MOCK_NOW ? new Date(process.env.MOCK_NOW).getTime() : start;
if (Number.isNaN(wanted)) throw new Error(`MOCK_NOW is not a date: ${process.env.MOCK_NOW}`);

export const nowMs = () => wanted + (Date.now() - start);
export const now = () => Math.floor(nowMs() / 1000);
export const midnight = (t: number) => {
  const d = new Date(t * 1000);
  d.setHours(0, 0, 0, 0);
  return Math.floor(d.getTime() / 1000);
};
