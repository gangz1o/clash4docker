import { Puzzle } from 'lucide-react';
import { useEffect, useState } from 'react';
import { cn } from '@/lib/cn';

interface PluginAvatarProps {
  name: string;
  src?: string | null;
  size?: 'sm' | 'md' | 'lg';
  className?: string;
}

const SIZE_MAP = {
  sm: 'w-10 h-10 rounded-md text-sm',
  md: 'w-12 h-12 rounded-card text-base',
  lg: 'w-16 h-16 rounded-card text-lg',
};

export function PluginAvatar({ name, src, size = 'md', className }: PluginAvatarProps) {
  const [failed, setFailed] = useState(false);

  useEffect(() => {
    setFailed(false);
  }, [src]);

  const initial = (name.trim().charAt(0) || '').toUpperCase();

  if (src && !failed) {
    return (
      <div
        className={cn(
          'shrink-0 overflow-hidden grid place-items-center',
          SIZE_MAP[size],
          className,
        )}
      >
        <img
          src={src}
          alt={name}
          loading="lazy"
          decoding="async"
          onError={() => setFailed(true)}
          className="w-full h-full object-contain"
        />
      </div>
    );
  }

  return (
    <div
      className={cn(
        'shrink-0 bg-st-info-bg text-st-info-tx font-semibold grid place-items-center select-none',
        SIZE_MAP[size],
        className,
      )}
      aria-hidden="true"
    >
      {initial || <Puzzle className="w-5 h-5" />}
    </div>
  );
}
