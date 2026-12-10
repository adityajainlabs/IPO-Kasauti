// Language: 'en' (default) or 'hi', kept in this browser (localStorage 'lang').
// Switching reloads the page, so every part shows one language.
import { useEffect, useState } from 'react';
import { hi } from './hi';

export type Lang = 'en' | 'hi';
export const getLang = (): Lang => {
  try {
    return localStorage.getItem('lang') === 'hi' ? 'hi' : 'en';
  } catch {
    return 'en';
  }
};
export function setLang(l: Lang) {
  localStorage.setItem('lang', l);
  location.reload();
}

/** For text built in code (charts, confirm boxes): Hindi when chosen, else as is. */
export const t = (s: string) => (getLang() === 'hi' ? hi(s) ?? s : s);

/** true when Hindi is on. False on the first render so server HTML and hydration match. */
export function useHi() {
  const [on, setOn] = useState(false);
  useEffect(() => setOn(getLang() === 'hi'), []);
  return on;
}

/** Pick the sentence for the current language (for sentences with values inside). */
export const L = (isHi: boolean, en: string, hindi: string) => (isHi ? hindi : en);
