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
  // is dropped once the download has started, so no copy of the file is
  // kept.
  save(name: string, base64: string, type: string): void {
    const bytes = Uint8Array.from(atob(base64), (c) => c.charCodeAt(0));
    const url = URL.createObjectURL(new Blob([bytes], { type }));
    const a = document.createElement('a');
    a.href = url;
    a.download = name;
    a.click();
    setTimeout(() => {
      URL.revokeObjectURL(url);
    }, 0);
  },
};
