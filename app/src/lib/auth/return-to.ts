function hasControlCharacter(value: string): boolean {
  for (let index = 0; index < value.length; index += 1) {
    const code = value.charCodeAt(index);

    if (code <= 0x1f || code === 0x7f) {
      return true;
    }
  }

  return false;
}

export function safeReturnTo(
  raw: string | null | undefined,
  fallback = '/',
): string {
  if (!raw) {
    return fallback;
  }

  if (hasControlCharacter(raw)) {
    return fallback;
  }

  if (raw.includes('\\')) {
    return fallback;
  }

  if (!raw.startsWith('/') || raw.startsWith('//')) {
    return fallback;
  }

  try {
    const parsed = new URL(raw, 'https://dagger.invalid');

    if (parsed.origin !== 'https://dagger.invalid') {
      return fallback;
    }
  } catch {
    return fallback;
  }

  return raw;
}
