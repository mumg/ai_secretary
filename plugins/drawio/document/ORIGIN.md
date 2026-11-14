# Document parsing helpers

`model.ts` and `xml.ts` originate from the previously imported
`drawio-c4-layout` 0.1.0 work package (metadata: MIT), archive SHA-256
`80313b8040f8e2490b700ea0767cfdb760e2e48694d7cb1192545c8bce3006ab`.
They retain the plugin's bounded XML/compression checks and support for editing
object/UserObject cells. These are document helpers, not the old layout engine.
The old placement, routing and metric implementations have been removed.
