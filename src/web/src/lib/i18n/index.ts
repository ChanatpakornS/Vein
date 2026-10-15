import i18n from 'i18next';
import { initReactI18next } from 'react-i18next';
import en from './en.json';
import th from './th.json';

// The languages of the app. Thai is the default (AC-11); a choice of English
// is kept in this browser.
export const languages = ['th', 'en'] as const;
export type Language = (typeof languages)[number];

const storageKey = 'vein.language';

// Every page is built in Thai, so the first render in the browser matches
// the exported HTML; applyStoredLanguage then switches to a stored choice.
// In development a hot update runs this module again, with the new texts;
// it keeps the language the reader chose.
void i18n.use(initReactI18next).init({
  resources: { th: { translation: th }, en: { translation: en } },
  lng: i18n.isInitialized ? i18n.language : 'th',
  fallbackLng: 'th',
  initAsync: false, // the texts are bundled, so the build renders them at once
  interpolation: { escapeValue: false }, // React escapes what it renders
});

// setLanguage switches the app to language and keeps the choice, where
// this browser lets it: LINE's in-app browser and Safari may refuse
// storage, and the switch must work there all the same.
export function setLanguage(language: Language): void {
  switchTo(language);
  try {
    localStorage.setItem(storageKey, language);
  } catch {
    // Storage is blocked; the choice lasts until the page is left.
  }
}

function switchTo(language: Language): void {
  void i18n.changeLanguage(language);
  document.documentElement.lang = language;
}

// storedLanguage is the language kept in this browser, or null if none is
// or storage is blocked.
function storedLanguage(): string | null {
  try {
    return localStorage.getItem(storageKey);
  } catch {
    return null;
  }
}

// applyStoredLanguage switches to the language kept in this browser, if any.
export function applyStoredLanguage(): void {
  if (storedLanguage() === 'en') {
    setLanguage('en');
  }
}

// applyDefaultLanguage switches to the organisation's default language
// (AC-08) unless this browser has kept a choice of its own, and keeps
// nothing, so a later change of the default reaches this browser too.
export function applyDefaultLanguage(language: Language): void {
  if (storedLanguage() === null && i18n.language !== language) {
    switchTo(language);
  }
}

export { i18n };
