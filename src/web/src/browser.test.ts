import { browser } from './browser';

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

  it('offers the decoded bytes under the file’s name, then drops the object URL', async () => {
    let saved: Blob | undefined;
    const create = vi.fn((blob: Blob) => {
      saved = blob;
      return 'blob:roster';
    });
    const revoke = vi.fn();
    Object.assign(URL, { createObjectURL: create, revokeObjectURL: revoke });
    const click = vi.spyOn(HTMLAnchorElement.prototype, 'click').mockImplementation(function (
      this: HTMLAnchorElement,
    ) {
      expect(this.download).toBe('Ward 5 2026-11.xlsx');
      expect(this.href).toBe('blob:roster');
      expect(revoke).not.toHaveBeenCalled();
    });
    browser.save('Ward 5 2026-11.xlsx', 'UEsDBA==', 'application/x-test');
    expect(click).toHaveBeenCalledOnce();
    expect(saved?.type).toBe('application/x-test');
    expect([...new Uint8Array(await (saved ?? new Blob()).arrayBuffer())]).toEqual([
      0x50, 0x4b, 0x03, 0x04,
    ]);
    await vi.waitFor(() => {
      expect(revoke).toHaveBeenCalledWith('blob:roster');
    });
    expect(document.querySelector('a[download]')).toBeNull();
  });
});
