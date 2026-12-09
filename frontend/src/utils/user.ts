export function getUserInitials(fullName: string): string {
  const parts = fullName.trim().split(/\s+/);
  if (parts.length === 0 || !parts[0]) {
    return 'PX';
  }
  const first = parts[0].charAt(0).toUpperCase();
  const second =
    parts.length > 1 && parts[1] ? parts[1].charAt(0).toUpperCase() : '';
  return `${first}${second}`;
}
