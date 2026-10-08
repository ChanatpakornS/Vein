// browser is what the app asks of the browser itself, behind one object so
// tests can see it: leaving the app for another site, such as LINE's
// consent screen. jsdom does not let a test spy on window.location.assign.
export const browser = {
  assign(url: string): void {
    window.location.assign(url);
  },
};
