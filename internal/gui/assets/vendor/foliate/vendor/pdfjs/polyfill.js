// Fills in newer JavaScript built-ins that pdf.js 5.x calls but the system
// WebKit may not ship yet. Each one is only installed when it is missing, so
// engines that already have them keep their native versions. This file runs in
// both the page and the pdf.js worker.

const define = (target, name, value) => {
  if (typeof target[name] !== "undefined") return;
  Object.defineProperty(target, name, { value, writable: true, configurable: true });
};

for (const Type of [Map, WeakMap]) {
  define(Type.prototype, "getOrInsert", function getOrInsert(key, value) {
    if (!this.has(key)) this.set(key, value);
    return this.get(key);
  });
  define(Type.prototype, "getOrInsertComputed", function getOrInsertComputed(key, callback) {
    if (!this.has(key)) this.set(key, callback(key));
    return this.get(key);
  });
}

define(Promise, "withResolvers", function withResolvers() {
  let resolve;
  let reject;
  const promise = new this((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
});

define(Promise, "try", function tryCall(callback, ...args) {
  return new this((resolve) => resolve(callback(...args)));
});

// Exact summation (Shewchuk) would be overkill here; a compensated sum is
// accurate enough for page geometry.
define(Math, "sumPrecise", function sumPrecise(values) {
  let sum = 0;
  let compensation = 0;
  for (const value of values) {
    if (typeof value !== "number") throw new TypeError("Math.sumPrecise expects numbers");
    const next = sum + value;
    if (Math.abs(sum) >= Math.abs(value)) compensation += sum - next + value;
    else compensation += value - next + sum;
    sum = next;
  }
  return sum + compensation;
});

define(Uint8Array.prototype, "toHex", function toHex() {
  let out = "";
  for (let i = 0; i < this.length; i++) out += this[i].toString(16).padStart(2, "0");
  return out;
});

define(Uint8Array, "fromHex", function fromHex(text) {
  if (typeof text !== "string" || text.length % 2 || /[^0-9a-f]/i.test(text)) {
    throw new SyntaxError("Invalid hex string");
  }
  const bytes = new Uint8Array(text.length / 2);
  for (let i = 0; i < bytes.length; i++) bytes[i] = parseInt(text.slice(i * 2, i * 2 + 2), 16);
  return bytes;
});

define(Uint8Array.prototype, "toBase64", function toBase64(options) {
  let binary = "";
  for (let i = 0; i < this.length; i += 0x8000) {
    binary += String.fromCharCode.apply(null, this.subarray(i, i + 0x8000));
  }
  let out = btoa(binary);
  if (options?.alphabet === "base64url") out = out.replace(/\+/g, "-").replace(/\//g, "_");
  if (options?.omitPadding) out = out.replace(/=+$/, "");
  return out;
});

define(Uint8Array, "fromBase64", function fromBase64(text, options) {
  let value = String(text);
  if (options?.alphabet === "base64url") value = value.replace(/-/g, "+").replace(/_/g, "/");
  value = value.replace(/[\t\n\f\r ]+/g, "");
  while (value.length % 4) value += "=";
  const binary = atob(value);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);
  return bytes;
});
