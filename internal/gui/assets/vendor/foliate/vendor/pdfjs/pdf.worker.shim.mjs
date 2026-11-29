// Module worker entry: install the polyfills before pdf.js evaluates.
import "./polyfill.js";
import "./pdf.worker.mjs";
