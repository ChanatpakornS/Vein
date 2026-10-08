import { applyStoredLanguage, i18n, setLanguage } from '.';

// Storage that refuses every read and write, as LINE's in-app browser and
// Safari do when the person blocks site data.
function blockStorage(): void {
  const denied = () => {
    throw new DOMException('The operation is insecure.', 'SecurityError');
  };
  vi.spyOn(Storage.prototype, 'getItem').mockImplementation(denied);
  vi.spyOn(Storage.prototype, 'setItem').mockImplementation(denied);
}

describe('the language choice', () => {
  afterEach(() => {
    vi.restoreAllMocks();
  });

  it('is kept in this browser', () => {
    setLanguage('en');
    expect(localStorage.getItem('vein.language')).toBe('en');
    expect(i18n.language).toBe('en');
  });

  it('still switches the language where storage is blocked', () => {
    blockStorage();
    expect(() => {
      setLanguage('en');
    }).not.toThrow();
    expect(i18n.language).toBe('en');
    expect(document.documentElement.lang).toBe('en');
  });

  it('starts in Thai where storage is blocked', () => {
    blockStorage();
    expect(() => {
      applyStoredLanguage();
    }).not.toThrow();
    expect(i18n.language).toBe('th');
  });
});
