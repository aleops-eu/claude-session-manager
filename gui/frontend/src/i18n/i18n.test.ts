import { afterEach, describe, expect, it, vi } from 'vitest';
import en from './en.json';
import ru from './ru.json';
import { setLanguage, t, tp } from './index';

afterEach(() => {
  vi.restoreAllMocks();
  setLanguage('en');
});

describe('i18n', () => {
  it('en and ru have the same keys', () => {
    const base = (k: string) => k.replace(/_(one|few|many|other)$/, '');
    const bases = (d: Record<string, string>) => [...new Set(Object.keys(d).map(base))].sort();
    expect(bases(ru)).toEqual(bases(en));
    for (const d of [en, ru]) {
      for (const b of bases(d)) {
        if (Object.keys(d).some((k) => k.startsWith(b + '_'))) expect(d).toHaveProperty(b + '_other');
      }
    }
  });

  it('translates the app title', () => {
    setLanguage('en');
    expect(t('app.title')).toBe('csm — sessions for Claude Code');
  });

  it('substitutes variables', () => {
    setLanguage('en');
    expect(t('footer.totals_other', { count: 3, size: 'x' })).toBe('3 sessions · x');
  });

  it('switches language', () => {
    setLanguage('ru');
    expect(tp('footer.totals', 3, { size: 'x' })).toBe('3 сессии · x');
  });

  it('falls back to the system language when empty', () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('ru-RU');
    setLanguage('');
    expect(tp('footer.totals', 1, { size: 'x' })).toBe('1 сессия · x');
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('de-DE');
    setLanguage('');
    expect(tp('footer.totals', 1, { size: 'x' })).toBe('1 session · x');
  });

  it('picks plural forms', () => {
    setLanguage('en');
    expect(tp('footer.totals', 1, { size: '1 KB' })).toBe('1 session · 1 KB');
    expect(tp('footer.totals', 2, { size: '1 KB' })).toBe('2 sessions · 1 KB');
    setLanguage('ru');
    expect(tp('footer.totals', 1, { size: 'x' })).toBe('1 сессия · x');
    expect(tp('footer.totals', 3, { size: 'x' })).toBe('3 сессии · x');
    expect(tp('footer.totals', 5, { size: 'x' })).toBe('5 сессий · x');
    expect(tp('footer.totals', 21, { size: 'x' })).toBe('21 сессия · x');
  });

  it('returns the key when missing', () => {
    expect(t('no.such.key')).toBe('no.such.key');
  });
});
