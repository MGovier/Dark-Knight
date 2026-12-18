interface Props {
  name: string;
  colour?: string;
  size?: number;
  dim?: boolean;
}

// A plain heraldic shield with the knight's initial, until there is art.
export function Shield({ name, colour, size = 40, dim }: Props) {
  const initial = name.replace(/^(Sir|Dame|Lady|Lord|Brother|Sister)\s+/i, '').charAt(0).toUpperCase() || '?';
  return (
    <svg className={dim ? 'shield shield--dim' : 'shield'} width={size} height={size * 1.15} viewBox="0 0 40 46" aria-hidden="true">
      <path d="M2 2h36v18c0 12-9 20-18 24C11 40 2 32 2 20z" fill={colour || '#8a7f6a'} stroke="#2b2418" strokeWidth="2" />
      <text x="20" y="25" textAnchor="middle" dominantBaseline="middle" fontSize="18" fontWeight="700" fill="#fff8e7" fontFamily="Georgia, serif">
        {initial}
      </text>
    </svg>
  );
}
