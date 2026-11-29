// Ersatz für Funktionen, die ältere Android-WebViews nicht kennen. Bewusst ES5.
(function () {
  "use strict";
  function define(o, name, fn) {
    if (o && !o[name]) Object.defineProperty(o, name, {configurable: true, writable: true, value: fn});
  }
  define(Object, "assign", function (t) {
    for (var i = 1; i < arguments.length; i++)
      for (var k in arguments[i]) if (Object.prototype.hasOwnProperty.call(arguments[i], k)) t[k] = arguments[i][k];
    return t;
  });
  define(Object, "entries", function (o) { return Object.keys(o).map(function (k) { return [k, o[k]]; }); });
  define(Array.prototype, "find", function (f) {
    for (var i = 0; i < this.length; i++) if (f(this[i], i, this)) return this[i];
  });
  define(Array.prototype, "includes", function (x) { return this.indexOf(x) >= 0; });
  define(String.prototype, "includes", function (x) { return this.indexOf(x) >= 0; });
  define(String.prototype, "startsWith", function (x) { return this.lastIndexOf(x, 0) === 0; });
  define(String.prototype, "endsWith", function (x) { return this.slice(-x.length) === x; });

  var E = window.Element.prototype;
  define(E, "closest", function (sel) {
    var m = E.matches || E.webkitMatchesSelector;
    for (var n = this; n && n.nodeType === 1; n = n.parentNode) if (m.call(n, sel)) return n;
    return null;
  });
  function nodes(list) {
    var f = document.createDocumentFragment();
    for (var i = 0; i < list.length; i++)
      f.appendChild(list[i] instanceof Node ? list[i] : document.createTextNode(String(list[i])));
    return f;
  }
  [E, DocumentFragment.prototype].forEach(function (p) {
    define(p, "append", function () { this.appendChild(nodes(arguments)); });
    define(p, "prepend", function () { this.insertBefore(nodes(arguments), this.firstChild); });
    define(p, "replaceChildren", function () {
      while (this.firstChild) this.removeChild(this.firstChild);
      this.appendChild(nodes(arguments));
    });
  });
  define(E, "remove", function () { if (this.parentNode) this.parentNode.removeChild(this); });

  var mm = window.matchMedia;
  if (mm && !mm("all").addEventListener) {
    window.matchMedia = function (q) {
      var m = mm.call(window, q);
      m.addEventListener = function (type, f) { m.addListener(f); };
      return m;
    };
  }
  if (!window.ResizeObserver) {
    window.ResizeObserver = function (callback) {
      this.observe = function (el) {
        var size = "";
        setInterval(function () {
          var now = el.clientWidth + "x" + el.clientHeight;
          if (now !== size) { size = now; callback(); }
        }, 400);
      };
    };
  }
  // Karte verschieben ohne Pointer-Ereignisse: Berührungen umsetzen.
  var map = document.getElementById("map");
  if (map && !window.PointerEvent) {
    define(E, "setPointerCapture", function () {});
    var names = {touchstart: "pointerdown", touchmove: "pointermove", touchend: "pointerup", touchcancel: "pointercancel"};
    Object.keys(names).forEach(function (touch) {
      map.addEventListener(touch, function (e) {
        var t = e.changedTouches[0], p = document.createEvent("Event");
        p.initEvent(names[touch], true, true);
        p.clientX = t.clientX;
        p.clientY = t.clientY;
        p.pointerId = 1;
        t.target.dispatchEvent(p);
        if (touch === "touchmove") e.preventDefault();
      });
    });
  }
  // Fehlende CSS-Fähigkeiten markieren; style.css der Android_old-Version nutzt das.
  var root = document.documentElement;
  var supports = window.CSS && CSS.supports ? function (p, v) { return CSS.supports(p, v); } : function () { return false; };
  if (!supports("--a", "0")) root.classList.add("novars");
  if (!supports("display", "grid")) root.classList.add("nogrid");
  var box = document.createElement("div"), a = document.createElement("div");
  box.style.cssText = "display:flex;flex-direction:column;row-gap:1px;position:absolute";
  box.appendChild(a);
  box.appendChild(document.createElement("div"));
  document.body.appendChild(box);
  if (box.scrollHeight !== 1) root.classList.add("nogap");
  document.body.removeChild(box);
})();
