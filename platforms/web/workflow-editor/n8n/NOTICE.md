# n8n editor components

Source: https://github.com/n8n-io/n8n
Revision: ffec16672c51218e20cd7c22b20862a343316b6a (master).

The arrow-head marker and edge routing utility are taken from
`packages/frontend/editor-ui/src/features/workflows/canvas/components/elements/edges/`.
Node presentation adapts `elements/nodes/render-types/CanvasNodeDefault.vue`:
the application supplies node properties, status and icons instead of n8n stores.
The integration uses Vue Flow, as does the n8n canvas. Execution and all API
calls use the application's workflow engine.

Changes: replace the n8n workflow connection-type dependency with the application's
main-envelope connection type; adapt node state, styling and property providers.
The upstream license is preserved in LICENSE.md.
