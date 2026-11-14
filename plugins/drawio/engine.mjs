import { parseMxXml, parseXml, serializeXml, saveMxXml } from "./document/xml.ts";
import { parseDiagramModel } from "./document/model.ts";
import { layoutDocument, layoutOptions, defaults } from "./autolayout.mjs";
export { defaults };

const idOK = (value) =>
  typeof value === "string" && /^[\w:.-]{1,120}$/.test(value);
const escape = (value) =>
  String(value ?? "").replace(
    /[&<>"']/g,
    (c) =>
      ({
        "&": "&amp;",
        "<": "&lt;",
        ">": "&gt;",
        '"': "&quot;",
        "'": "&apos;",
      })[c],
  );
export const options = layoutOptions;
export function validate(xml) {
  const parsed = parseMxXml(xml);
  const pageIDs = new Set();
  let total = 0;
  for (const page of parsed.diagrams) {
    const pageID = page.el.getAttribute("id");
    if (!pageID || pageIDs.has(pageID))
      throw Error("Page IDs must be unique and non-empty");
    pageIDs.add(pageID);
    const cells = Array.from(page.modelDoc.getElementsByTagName("mxCell"));
    if (
      page.modelDoc.getElementsByTagName("root").length !== 1 ||
      cells.length < 2
    )
      throw Error("Missing graph root");
    for (const geo of [
      ...Array.from(page.modelDoc.getElementsByTagName("mxGeometry")),
      ...Array.from(page.modelDoc.getElementsByTagName("mxPoint")),
    ])
      for (const name of ["x", "y", "width", "height"]) {
        const value = geo.getAttribute(name);
        if (
          value !== null &&
          (!Number.isFinite(Number(value)) ||
            Math.abs(Number(value)) > 100000 ||
            (["width", "height"].includes(name) && Number(value) < 0))
        )
          throw Error("Invalid geometry");
      }
    total += cells.length;
    if (total > 2000) throw Error("Document exceeds 2000 cells");
    const ids = new Set();
    for (const c of cells) {
      const parent = c.parentNode;
      const id =
        parent?.nodeName === "object" || parent?.nodeName === "UserObject"
          ? parent.getAttribute("id")
          : c.getAttribute("id");
      if (!id || id.length > 120 || ids.has(id))
        throw Error("Cell IDs must be unique and non-empty");
      ids.add(id);
    }
    const model = parseDiagramModel(page.modelDoc);
    if (model.cells.length !== cells.length)
      throw Error("Unsupported cell wrapper");
    for (const cell of model.cells) {
      if (cell.parent === cell.id) throw Error("Cyclic hierarchy");
      for (const ref of [cell.parent, cell.source, cell.target])
        if (ref && !ids.has(ref)) throw Error("Cell reference does not exist");
      const visited = new Set();
      let cur = cell;
      while (cur) {
        if (visited.has(cur.id) || visited.size > 64)
          throw Error("Cyclic or deeply nested hierarchy");
        visited.add(cur.id);
        cur = cur.parentCell;
      }
      if (cell.geometry)
        for (const n of [
          cell.geometry.x,
          cell.geometry.y,
          cell.geometry.width,
          cell.geometry.height,
          ...cell.geometry.points.flatMap((p) => [p.x, p.y]),
        ])
          if (!Number.isFinite(n) || Math.abs(n) > 100000)
            throw Error("Geometry exceeds limits");
      if ((cell.geometry?.points.length || 0) > 500)
        throw Error("Too many routing points");
    }
    // All import paths use the same restriction, including visual saves and renders.
    for (const el of Array.from(page.modelDoc.getElementsByTagName("*")))
      for (const a of Array.from(el.attributes || [])) {
        const value = a.value;
        if (
          (/^on\w+$/i.test(a.name) && value) ||
          /<(?:script|iframe|object|embed|link|style|svg|img)\b|\bon\w+\s*=|(?:javascript|file):|url\s*\(/i.test(
            value,
          ) ||
          (/^(?:backgroundImage|fontSource)$/i.test(a.name) &&
            /https?:/i.test(value))
        )
          throw Error("Active or external resources are not supported");
        if (/shape\s*=\s*stencil\(/i.test(value))
          throw Error("Embedded executable stencils are not supported");
        if (
          /image\s*=/i.test(value) &&
          !/image=data:image\/(?:png|jpeg);base64,/i.test(value)
        )
          throw Error("Only embedded PNG/JPEG images are supported");
      }
  }
  return parsed;
}
export function normalize(xml) {
  return saveMxXml(validate(xml));
}
function select(parsed, selection = "all") {
  if (selection === "all") return parsed.diagrams.map((_, i) => i);
  if (
    !Number.isInteger(selection) ||
    selection < 0 ||
    selection >= parsed.diagrams.length
  )
    throw Error("Page index is out of range");
  return [selection];
}
export function inspect(xml, { page = 0, offset = 0, limit = 100 } = {}) {
  const parsed = validate(xml);
  select(parsed, page);
  if (
    !Number.isInteger(offset) ||
    offset < 0 ||
    !Number.isInteger(limit) ||
    limit < 1 ||
    limit > 100
  )
    throw Error("Invalid inspection page");
  const cells = parseDiagramModel(parsed.diagrams[page].modelDoc).cells;
  return {
    pages: parsed.diagrams.map((p, index) => ({
      index,
      id: p.el.getAttribute("id"),
      name: p.el.getAttribute("name"),
    })),
    total: cells.length,
    next_offset: offset + limit < cells.length ? offset + limit : null,
    cells: cells.slice(offset, offset + limit).map((c) => ({
      id: c.id,
      label: c.value,
      parent: c.parent,
      source: c.source,
      target: c.target,
      style: c.styleRaw,
      attributes: c.attrs,
      geometry: c.geometry
        ? {
            x: c.geometry.x,
            y: c.geometry.y,
            width: c.geometry.width,
            height: c.geometry.height,
            points: c.geometry.points,
          }
        : null,
    })),
  };
}
export function layout(xml, { page = "all", layout_options = {} } = {}) {
  const parsed = validate(xml);
  const indexes = select(parsed, page);
  const result = layoutDocument(xml, indexes, layout_options);
  validate(result.xml);
  return result;
}
const styles = {
  person:
    "shape=mxgraph.c4.person2;whiteSpace=wrap;html=1;fillColor=#08427b;fontColor=#ffffff;",
  boundary:
    "rounded=1;dashed=1;fillColor=none;verticalAlign=top;whiteSpace=wrap;html=1;",
  db: "shape=cylinder3;whiteSpace=wrap;html=1;fillColor=#438dd5;fontColor=#ffffff;",
  ui: "rounded=1;whiteSpace=wrap;html=1;fillColor=#438dd5;fontColor=#ffffff;",
  service:
    "rounded=1;whiteSpace=wrap;html=1;fillColor=#438dd5;fontColor=#ffffff;",
  system:
    "rounded=1;whiteSpace=wrap;html=1;fillColor=#1168bd;fontColor=#ffffff;",
  external:
    "rounded=1;whiteSpace=wrap;html=1;fillColor=#999999;fontColor=#ffffff;",
};
function nodeXML(n, i = 0) {
  if (!idOK(n.id) || n.id === "0" || n.id === "1")
    throw Error("Invalid node ID");
  const kind = n.kind || "system",
    type = kind === "boundary" ? "systemBoundary" : kind;
  if (!styles[kind] || typeof (n.label ?? "") !== "string")
    throw Error("Invalid node kind or label");
  const reserved = new Set(['id','label','type','is_external','xmlns','__proto__','constructor','prototype']);
  const metadata = { c4Type: kind, ...(n.metadata || {}) };
  if (Object.keys(metadata).length > 33) throw Error('Too many node metadata attributes');
  const attributes = Object.entries(metadata).map(([key, value]) => {
    if (!/^[A-Za-z_][A-Za-z0-9_.-]{0,63}$/.test(key) || reserved.has(key) || /^(on|xmlns)/i.test(key) || !['string','boolean','number'].includes(typeof value) || typeof value === 'number' && !Number.isFinite(value) || typeof value === 'string' && value.length > 4000) throw Error('Invalid node metadata');
    return ` ${key}="${escape(String(value))}"`;
  }).join('');
  return `<object id="${escape(n.id)}" label="${escape(n.label || "")}" type="${type}"${attributes}${kind === "external" ? ' is_external="true"' : ""}><mxCell vertex="1" parent="${escape(n.parent || "1")}" style="${escape(n.style || styles[kind])}"><mxGeometry x="${n.x ?? (i % 4) * 260}" y="${n.y ?? Math.floor(i / 4) * 160}" width="${n.width ?? 200}" height="${n.height ?? 100}" as="geometry"/></mxCell></object>`;
}
function edgeXML(e) {
  if (
    !idOK(e.id) ||
    !idOK(e.source) ||
    !idOK(e.target) ||
    e.id === "0" ||
    e.id === "1"
  )
    throw Error("Invalid edge ID or endpoints");
  return `<mxCell id="${escape(e.id)}" value="${escape(e.label || "")}" edge="1" parent="${escape(e.parent || "1")}" source="${escape(e.source)}" target="${escape(e.target)}" style="${escape(e.style || "edgeStyle=orthogonalEdgeStyle;rounded=0;html=1;endArrow=block;")}"><mxGeometry relative="1" as="geometry"/></mxCell>`;
}
export function create({
  title = "Diagram",
  nodes = [],
  edges = [],
  auto_layout = false,
  layout_options = {},
}) {
  if (
    !Array.isArray(nodes) ||
    !Array.isArray(edges) ||
    nodes.length > 500 ||
    edges.length > 800
  )
    throw Error("Diagram exceeds creation limits");
  let xml = `<mxfile><diagram id="page-1" name="${escape(title)}"><mxGraphModel><root><mxCell id="0"/><mxCell id="1" parent="0"/>${nodes.map(nodeXML).join("")}${edges.map(edgeXML).join("")}</root></mxGraphModel></diagram></mxfile>`;
  xml = normalize(xml);
  return auto_layout ? layout(xml, { layout_options }) : { xml, reports: [] };
}
export function edit(xml, { page = 0, operations = [] } = {}) {
  const parsed = validate(xml);
  select(parsed, page);
  if (
    !Array.isArray(operations) ||
    !operations.length ||
    operations.length > 200
  )
    throw Error("Expected 1–200 edit operations");
  const d = parsed.diagrams[page],
    root = d.modelDoc.getElementsByTagName("root")[0];
  for (const op of operations) {
    if (!idOK(op.id) || op.id === "0" || op.id === "1")
      throw Error("Invalid cell ID");
    const model = parseDiagramModel(d.modelDoc),
      cell = model.byId.get(op.id);
    if (op.op === "add_node" || op.op === "add_edge") {
      if (cell) throw Error("Cell already exists");
      const node = parseXml(
        op.op === "add_node" ? nodeXML(op) : edgeXML(op),
      ).documentElement;
      root.appendChild(root.ownerDocument.importNode(node, true));
    } else {
      if (!cell) throw Error("Cell does not exist");
      if (op.op === "remove") {
        const el = cell.wrapperEl || cell.el;
        el.parentNode.removeChild(el);
      } else if (op.op === "update") {
        if (op.label !== undefined)
          (cell.wrapperEl || cell.el).setAttribute(
            cell.wrapperEl ? "label" : "value",
            String(op.label),
          );
        for (const key of ["style", "parent", "source", "target"])
          if (op[key] !== undefined) cell.el.setAttribute(key, String(op[key]));
        for (const key of ["x", "y", "width", "height"])
          if (op[key] !== undefined) {
            if (
              !Number.isFinite(op[key]) ||
              Math.abs(op[key]) > 100000 ||
              !cell.geometry?.el
            )
              throw Error("Invalid geometry");
            cell.geometry.el.setAttribute(key, String(op[key]));
          }
      } else throw Error("Unknown edit operation");
    }
  }
  const result = saveMxXml(parsed);
  validate(result);
  return { xml: result, reports: [] };
}
// AI edits are one transaction: publish only after the edited page is laid out.
// The visual editor's manual saves continue to preserve user placement.
export async function editAndLayout(xml, args = {}, runLayout = layout) {
  const edited = edit(xml, args);
  return runLayout(edited.xml, { page: args.page ?? 0, layout_options: args.layout_options ?? {} });
}
export function pageSource(xml, index = 0) {
  const parsed = validate(xml);
  select(parsed, index);
  return {
    xml: serializeXml(parsed.diagrams[index].modelDoc),
    title:
      parsed.diagrams[index].el.getAttribute("name") || `Page ${index + 1}`,
    count: parsed.diagrams.length,
  };
}
