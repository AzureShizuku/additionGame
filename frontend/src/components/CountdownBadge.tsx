import { useEffect, useState } from 'react';

interface CountdownBadgeProps {
  deadlineUnixMs: number;
  totalSeconds: number;
  label?: string;
}

export function CountdownBadge({ deadlineUnixMs, totalSeconds, label = '剩余' }: CountdownBadgeProps) {
  const [now, setNow] = useState(() => Date.now());

  useEffect(() => {
    if (!deadlineUnixMs) return;
    setNow(Date.now());
    const id = window.setInterval(() => setNow(Date.now()), 100);
    return () => window.clearInterval(id);
  }, [deadlineUnixMs]);

  if (!deadlineUnixMs || deadlineUnixMs <= 0) {
    return null;
  }

  const remainingMs = Math.max(0, deadlineUnixMs - now);
  const remainingSec = Math.ceil(remainingMs / 1000);
  const pct = Math.max(0, Math.min(100, (remainingMs / (totalSeconds * 1000)) * 100));
  const urgent = remainingSec <= 5;
  const warning = remainingSec <= 10 && !urgent;

  const barColor = urgent ? '#f87171' : warning ? '#fbbf24' : '#e5be78';

  return (
    <div
      data-testid="countdown-badge"
      className={urgent ? 'countdown-urgent' : undefined}
      style={{
        display: 'flex',
        alignItems: 'center',
        gap: 8,
        padding: '4px 10px',
        borderRadius: 999,
        background: urgent ? 'rgba(127, 29, 29, 0.72)' : 'rgba(15, 23, 42, 0.85)',
        border: `1px solid ${urgent ? '#f87171' : 'rgba(229, 190, 120, 0.4)'}`,
        minWidth: 132,
      }}
    >
      <span
        style={{
          fontSize: 12,
          fontWeight: 800,
          fontFamily: 'var(--ag-font-mono)',
          color: urgent ? '#fecaca' : 'var(--ag-gold-bright)',
          whiteSpace: 'nowrap',
        }}
      >
        {label} {remainingSec}s
      </span>
      <div
        style={{
          flex: 1,
          height: 6,
          borderRadius: 999,
          background: 'rgba(148, 163, 184, 0.22)',
          overflow: 'hidden',
        }}
      >
        <div
          style={{
            width: `${pct}%`,
            height: '100%',
            background: barColor,
            transition: 'width 0.1s linear, background-color 0.2s ease',
          }}
        />
      </div>
    </div>
  );
}
