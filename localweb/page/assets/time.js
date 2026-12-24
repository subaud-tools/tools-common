// time.js: how every page writes a moment, so a time reads the same in each
// tool: timeText says when, agoText how long ago.

const DAY = 24 * 60 * 60 * 1000;

// read is at as a Date, or null when it isn't one.
function read(at) {
  if (at === null || at === undefined || at === '') return null;
  const d = new Date(at);
  return Number.isNaN(d.getTime()) ? null : d;
}
const asItCame = at => (at === null || at === undefined ? '' : String(at));

// timeText is a moment as every page writes it: 4:05 PM today, Dec 3, 4:05 PM
// this year, Dec 3, 2025 before that. day leaves the clock out (Today, Dec 3).
// now is the moment it is read from. What isn't a date is given back as it is.
export function timeText(at, { day = false, now = new Date() } = {}) {
  const d = read(at);
  if (!d) return asItCame(at);
  const clock = { hour: 'numeric', minute: '2-digit' };
  const date = { month: 'short', day: 'numeric' };
  if (d.toDateString() === now.toDateString()) return day ? 'Today' : d.toLocaleTimeString([], clock);
  if (d.getFullYear() !== now.getFullYear()) return d.toLocaleDateString([], { ...date, year: 'numeric' });
  return day ? d.toLocaleDateString([], date) : d.toLocaleString([], { ...date, ...clock });
}

// agoText is how long ago a moment was: just now, 12 min ago, 3 h ago, 5 days
// ago, and from 30 days on the day itself (timeText's day).
export function agoText(at, { now = new Date() } = {}) {
  const d = read(at);
  if (!d) return asItCame(at);
  const ms = now - d;
  if (ms < 60e3) return 'just now';
  if (ms < 3600e3) return `${Math.floor(ms / 60e3)} min ago`;
  if (ms < DAY) return `${Math.floor(ms / 3600e3)} h ago`;
  const days = Math.floor(ms / DAY);
  if (days < 30) return `${days} day${days === 1 ? '' : 's'} ago`;
  return timeText(d, { day: true, now });
}
