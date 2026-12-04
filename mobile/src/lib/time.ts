// Accepts 24-hour HH:MM only, matching the API pattern for quiet hours.
export function isValidClock(v: string): boolean {
  return /^([01][0-9]|2[0-3]):[0-5][0-9]$/.test(v);
}
