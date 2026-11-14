import { DOMParser, XMLSerializer } from "@xmldom/xmldom";
import { Inflate, deflateRaw } from "pako";

export const MAX_XML = 2 * 1024 * 1024;
export type XmlDocument = ReturnType<DOMParser["parseFromString"]>;
export interface ModelDoc {
  getElementsByTagName(
    name: string,
  ): ReturnType<XmlDocument["getElementsByTagName"]>;
}
export function parseXml(xml: string): XmlDocument {
  if (
    typeof xml !== "string" ||
    new TextEncoder().encode(xml).length > MAX_XML ||
    /<!DOCTYPE|<!ENTITY/i.test(xml)
  )
    throw Error("Invalid or oversized XML");
  let invalid = false;
  const doc = new DOMParser({
    onError: () => {
      invalid = true;
    },
  }).parseFromString(xml, "application/xml");
  if (invalid || !doc?.documentElement) throw Error("Invalid XML");
  return doc;
}
export function serializeXml(node: any): string {
  return new XMLSerializer().serializeToString(node);
}
export function inflatePage(raw: string): string {
  if (!/^[A-Za-z0-9+/=\s]+$/.test(raw)) throw Error("Invalid compressed page");
  const bytes = Uint8Array.from(atob(raw.trim()), (c) => c.charCodeAt(0));
  const stream = new Inflate({ raw: true, to: "string", chunkSize: 16384 });
  let result = "";
  stream.onData = (part: any) => {
    result += part;
    if (result.length > MAX_XML * 3)
      throw Error("Compressed page exceeds limit");
  };
  stream.push(bytes, true);
  if (stream.err) throw Error("Invalid compressed page");
  return decodeURIComponent(result);
}
export function parseMxXml(xml: string) {
  if (typeof xml === "string" && !xml.trimStart().startsWith("<"))
    throw Error("Expected a draw.io XML document (.drawio or .xml), not a text/reference resource. Read skill guidance with core.skills.read_file; use the file_id of an actual diagram or create one with create_drawio.");
  const doc = parseXml(xml);
  if (doc.documentElement.tagName === "mxGraphModel") {
    const wrapped = parseXml(
      '<mxfile><diagram id="page-1" name="Page 1"/></mxfile>',
    );
    wrapped
      .getElementsByTagName("diagram")[0]!
      .appendChild(wrapped.importNode(doc.documentElement, true));
    return parseMxXml(serializeXml(wrapped));
  }
  if (doc.documentElement.tagName !== "mxfile")
    throw Error("Expected mxfile or mxGraphModel");
  const pages = Array.from(doc.documentElement.childNodes).filter(
    (n: any) => n.nodeType === 1,
  ) as any[];
  if (
    !pages.length ||
    pages.length > 20 ||
    pages.some((p) => p.tagName !== "diagram")
  )
    throw Error("Expected 1–20 diagram pages");
  let total = 0;
  const diagrams = pages.map((el) => {
    const models = Array.from(el.childNodes).filter(
      (n: any) => n.nodeType === 1,
    ) as any[];
    if (models.length > 1) throw Error("Multiple graph models in one page");
    const model = models[0];
    const compressed = !model;
    const modelDoc =
      model || parseXml(inflatePage(el.textContent || "")).documentElement;
    if (modelDoc.tagName !== "mxGraphModel") throw Error("Invalid page model");
    total += new TextEncoder().encode(serializeXml(modelDoc)).length;
    if (total > MAX_XML) throw Error("Uncompressed document exceeds limit");
    return { el, modelDoc, compressed };
  });
  return { doc, diagrams };
}
export function compressPage(xml: string): string {
  const bytes = deflateRaw(new TextEncoder().encode(encodeURIComponent(xml)));
  let raw = "";
  for (const byte of bytes) raw += String.fromCharCode(byte);
  return btoa(raw);
}
export function saveMxXml(parsed: ReturnType<typeof parseMxXml>): string {
  for (const d of parsed.diagrams)
    if (d.compressed) {
      d.el.textContent = compressPage(serializeXml(d.modelDoc));
    }
  return serializeXml(parsed.doc);
}
