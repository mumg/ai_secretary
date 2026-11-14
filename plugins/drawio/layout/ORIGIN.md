# c4-autolayout 1.2.0

Vendored from the user-provided `c4-autolayout` package (2026-11-13), replacing
`drawio-c4-layout` 0.1.0. Only library sources and API types are imported;
business diagrams, output files and external sample collections are excluded.

The supplied package declares `UNLICENSED`; it is internal user-provided source,
not a third-party MIT dependency. `upstream.json` records the original SHA-256
of every imported file for reproducible updates.

Local adaptation: `drawio.js` delegates compressed-page encoding to the bounded
Pako codec in `../document/xml.ts`, shared by Node and browser workers. Native
Node modules and Buffer are not needed. Algorithm files are unchanged.

The host adapter is `../autolayout.mjs`; document validation and editing remain
plugin-owned. See [product requirements](../../../requirements/plugins/drawio.md).
