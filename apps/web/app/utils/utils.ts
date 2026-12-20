const getRewindParams = (): { month: number; year: number } => {
  const today = new Date();
  if (today.getMonth() == 0) {
    return { month: 0, year: today.getFullYear() - 1 };
  } else {
    return { month: today.getMonth(), year: today.getFullYear() };
  }
};

function timeSince(date: Date) {
  const now = new Date();
  const seconds = Math.floor((now.getTime() - date.getTime()) / 1000);

  const intervals = [
    { label: "year", seconds: 31536000 },
    { label: "month", seconds: 2592000 },
    { label: "week", seconds: 604800 },
    { label: "day", seconds: 86400 },
    { label: "hour", seconds: 3600 },
    { label: "minute", seconds: 60 },
    { label: "second", seconds: 1 },
  ];

  // 1 day
  if (seconds > 86400) {
    const dateString = date.toLocaleDateString([], {
      month: "numeric",
      year: "2-digit",
      day: "numeric",
    });

    const timeString = date.toLocaleTimeString([], {
      timeStyle: "short",
    });
    return `${dateString} ${timeString}`;
  }

  for (const interval of intervals) {
    const count = Math.floor(seconds / interval.seconds);
    if (count >= 1) {
      return `${count} ${interval.label}${count !== 1 ? "s" : ""} ago`;
    }
  }

  return "just now";
}

export { timeSince };

const timeListenedString = (seconds: number) => {
  if (!seconds) return "";

  let minutes = Math.floor(seconds / 60);
  return `${minutes} minutes listened`;
};

function formatPlays(n: number): string {
  return `${n} play${n === 1 ? "" : "s"}`;
}

export { timeListenedString, getRewindParams, formatPlays };
