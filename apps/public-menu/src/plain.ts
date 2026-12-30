// The menu the server wrote into the page (D-32). It stays until the app has drawn the
// design or has something else to say.
export const hasPlain = () => document.querySelector("#plain > .plain") !== null;

export function dropPlain() {
  document.getElementById("plain")?.remove();
}
