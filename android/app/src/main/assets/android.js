"use strict";
// Brücke zur App: ersetzt den Mini-Server der Windows-Version.
(() => {
  const waiting = new Map();
  let nextId = 0, listener = null;
  window.fetch = (path, opts = {}) => new Promise(resolve => {
    const id = ++nextId;
    waiting.set(id, resolve);
    Android.request(id, opts.method || "GET", path, opts.body || "");
  });
  window.__reply = (id, status, data) => {
    const resolve = waiting.get(id);
    waiting.delete(id);
    if (resolve) resolve({ok: status < 400, status, json: async () => data});
  };
  window.__event = data => { if (listener && listener.onmessage) listener.onmessage({data: JSON.stringify(data)}); };
  window.EventSource = class { constructor() { listener = this; Android.ready(); } };
})();
