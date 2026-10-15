import { browser, revokeAfterMs } from './browser';

describe('AC-13 saving a downloaded file', () => {
  // jsdom may have no object URLs: the test puts its own in, then puts
  // back what was there.
  const names = ['createObjectURL', 'revokeObjectURL'] as const;
  const before = names.map((name) => [name, Object.getOwnPropertyDescriptor(URL, name)] as const);

  afterEach(() => {
    for (const [name, descriptor] of before) {
      if (descriptor) {
        Object.defineProperty(URL, name, descriptor);
      } else {
        Reflect.deleteProperty(URL, name);
      }
    }
    vi.restoreAllMocks();
  });

  // stub puts in object URLs that remember what they were given.
  function stub() {
    const blobs: Blob[] = [];
    const create = vi.fn((blob: Blob) => {
      blobs.push(blob);
      return 'blob:roster';
    });
    const revoke = vi.fn();
    Object.assign(URL, { createObjectURL: create, revokeObjectURL: revoke });
    return { blobs, revoke };
  }

  it('offers the decoded bytes under the file’s name, then drops the object URL a while later', async () => {
    vi.useFakeTimers();
    try {
      const { blobs, revoke } = stub();
      const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
        this: HTMLAnchorElement,
      ) {
        expect(this.download).toBe('Ward 5 2026-11.xlsx');
        expect(this.href).toBe('blob:roster');
        expect(revoke).not.toHaveBeenCalled();
      });
      browser.save('Ward 5 2026-11.xlsx', 'UEsDBA==', 'application/x-test');
      expect(click).toHaveBeenCalledOnce();
      expect(blobs).toHaveLength(1);
      expect(blobs[0]?.type).toBe('application/x-test');
      expect([...new Uint8Array(await (blobs[0] ?? new Blob()).arrayBuffer())]).toEqual([
        0x50, 0x4b, 0x03, 0x04,
      ]);
      // A browser may read the URL after the click returns.
      vi.advanceTimersByTime(revokeAfterMs - 1);
      expect(revoke).not.toHaveBeenCalled();
      vi.advanceTimersByTime(1);
      expect(revoke).toHaveBeenCalledExactlyOnceWith('blob:roster');
      expect(document.querySelector('a[download]')).toBeNull();
    } finally {
      vi.useRealTimers();
    }
  });

  it('drops the object URL even when the click throws', () => {
    vi.useFakeTimers();
    try {
      const { revoke } = stub();
      vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(() => {
        throw new Error('blocked');
      });
      expect(() => {
        browser.save('Ward 5 2026-11.xlsx', 'UEsDBA==', 'application/x-test');
      }).toThrow('blocked');
      expect(revoke).not.toHaveBeenCalled();
      vi.advanceTimersByTime(revokeAfterMs);
      expect(revoke).toHaveBeenCalledExactlyOnceWith('blob:roster');
    } finally {
      vi.useRealTimers();
    }
  });

  it('AC-61 saves text in UTF-8, Thai and all', async () => {
    vi.useFakeTimers();
    try {
      const { blobs, revoke } = stub();
      const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
        this: HTMLAnchorElement,
      ) {
        expect(this.download).toBe('vein-data-A0001-2026-11-12.json');
      });
      browser.saveText('vein-data-A0001-2026-11-12.json', '{"name":"สมชาย"}', 'application/json');
      expect(click).toHaveBeenCalledOnce();
      expect(blobs[0]?.type).toBe('application/json');
      const bytes = new Uint8Array(await (blobs[0] ?? new Blob()).arrayBuffer());
      expect(new TextDecoder('utf-8', { fatal: true }).decode(bytes)).toBe('{"name":"สมชาย"}');
      expect(bytes).toHaveLength(11 + 3 * 5);
      vi.advanceTimersByTime(revokeAfterMs);
      expect(revoke).toHaveBeenCalledExactlyOnceWith('blob:roster');
    } finally {
      vi.useRealTimers();
    }
  });
});
