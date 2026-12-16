import { afterEach, describe, expect, it, vi } from 'vitest';
import en from './en.json';
import ru from './ru.json';
import { setLanguage, t } from './index';

afterEach(() => {
  vi.restoreAllMocks();
  setLanguage('en');
});

describe('i18n', () => {
  it('en and ru have the same keys', () => {
    expect(Object.keys(ru).sort()).toEqual(Object.keys(en).sort());
  });

  it('translates the app title', () => {
    setLanguage('en');
    expect(t('app.title')).toBe('csm — sessions for Claude Code');
  });

  it('substitutes variables', () => {
    setLanguage('en');
    expect(t('app.sessionCount', { count: 3 })).toBe('3 sessions');
  });

  it('switches language', () => {
    setLanguage('ru');
    expect(t('app.sessionCount', { count: 3 })).toBe('Сессий: 3');
  });

  it('falls back to the system language when empty', () => {
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('ru-RU');
    setLanguage('');
    expect(t('app.sessionCount', { count: 1 })).toBe('Сессий: 1');
    vi.spyOn(navigator, 'language', 'get').mockReturnValue('de-DE');
    setLanguage('');
    expect(t('app.sessionCount', { count: 1 })).toBe('1 sessions');
  });

  it('returns the key when missing', () => {
    expect(t('no.such.key')).toBe('no.such.key');
  });
});
