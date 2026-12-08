/** "A, b ,c" → ["A","B","C"] (sin vacíos ni repetidos). */
export function rfcList(text: string): string[] {
  const out = text
    .split(/[\s,;]+/)
    .map((s) => s.trim().toUpperCase())
    .filter((s) => s.length > 0);
  return [...new Set(out)];
}

/** "" → null; el resto, recortado. Para campos opcionales del contrato. */
export function orNull(text: string): string | null {
  const t = text.trim();
  return t === '' ? null : t;
}
