# C4 layout engine

Imported from the user-provided `drawio-c4-layout` 0.1.0 work package
(package metadata declares MIT).
Archive SHA-256: `80313b8040f8e2490b700ea0767cfdb760e2e48694d7cb1192545c8bce3006ab`.
Only the algorithm sources are included. Original business diagrams, reports,
debugging scripts and fixture names are not distributed.

The integration supplies bounded XML parsing, page selection, per-page metrics,
compressed-page serialization and input validation. No simplified SVG renderer
is used. See [product requirements](../../../requirements/plugins/drawio.md).

Local adaptations: topological SCC bands for non-C4 graphs, self-loop routes,
UserObject support, atomic tables, connected text nodes, finite empty-graph
metrics, replacement of routing pins and corrected nested waypoint origins.
Environment-based tracing and the diagnostic SVG renderer were removed.
