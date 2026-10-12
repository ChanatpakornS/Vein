// revokeAfterMs is how long a saved file's object URL is kept once its
// download has been asked for: a browser may read the URL some time after
// the click, so it is not dropped at once.
export const revokeAfterMs = 60_000;

// browser is what the app asks of the browser itself, behind one object so
// tests can see it: leaving the app for another site, such as LINE's
// consent screen, and saving a file. jsdom does not let a test spy on
// window.location.assign, and has no object URLs.
export const browser = {
  assign(url: string): void {
    window.location.assign(url);
  },
  // save offers the file whose bytes are base64 for download as name, of
  // media type type. The link is never put in the page, and its object URL
  // is dropped revokeAfterMs later, whether the click worked or threw, so
  // no copy of the file is kept.
  save(name: string, base64: string, type: string): void {
    browser.saveBytes(
      name,
      Uint8Array.from(atob(base64), (c) => c.charCodeAt(0)),
      type,
    );
  },
  // saveText offers text, in UTF-8, for download as name, of media type
  // type, as save does.
  saveText(name: string, text: string, type: string): void {
    browser.saveBytes(name, new TextEncoder().encode(text), type);
  },
  // saveBytes offers bytes for download as name, of media type type, as
  // save does.
  saveBytes(name: string, bytes: Uint8Array<ArrayBuffer>, type: string): void {
    const url = URL.createObjectURL(new Blob([bytes], { type }));
    try {
      const a = document.createElement('a');
      a.href = url;
      a.download = name;
      a.click();
    } finally {
      setTimeout(() => {
        URL.revokeObjectURL(url);
      }, revokeAfterMs);
    }
  },
};
