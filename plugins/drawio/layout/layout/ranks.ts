// Topological bands for ordinary graphs. Strongly connected components occupy
// one band, so cycles are retained rather than broken or iterated indefinitely.
export function graphRanks(
  ids: string[],
  edges: { s: string; t: string }[],
): Map<string, number> {
  const adjacency = new Map(ids.map((id) => [id, [] as string[]]));
  for (const { s, t } of edges)
    if (adjacency.has(s) && adjacency.has(t)) adjacency.get(s)!.push(t);
  for (const list of adjacency.values()) list.sort();
  const indices = new Map<string, number>(),
    low = new Map<string, number>(),
    stack: string[] = [],
    active = new Set<string>(),
    component = new Map<string, number>();
  let serial = 0,
    count = 0;
  function visit(id: string) {
    indices.set(id, serial);
    low.set(id, serial++);
    stack.push(id);
    active.add(id);
    for (const target of adjacency.get(id)!) {
      if (!indices.has(target)) {
        visit(target);
        low.set(id, Math.min(low.get(id)!, low.get(target)!));
      } else if (active.has(target))
        low.set(id, Math.min(low.get(id)!, indices.get(target)!));
    }
    if (low.get(id) === indices.get(id)) {
      let node;
      do {
        node = stack.pop()!;
        active.delete(node);
        component.set(node, count);
      } while (node !== id);
      count++;
    }
  }
  for (const id of [...ids].sort()) if (!indices.has(id)) visit(id);
  const incoming = Array.from({ length: count }, () => new Set<number>()),
    ranks = new Map<number, number>();
  for (const { s, t } of edges) {
    const a = component.get(s),
      b = component.get(t);
    if (a !== undefined && b !== undefined && a !== b) incoming[b]!.add(a);
  }
  function rank(id: number): number {
    if (ranks.has(id)) return ranks.get(id)!;
    const n = incoming[id]!.size
      ? 1 + Math.max(...[...incoming[id]!].map(rank))
      : 0;
    ranks.set(id, n);
    return n;
  }
  return new Map(ids.map((id) => [id, rank(component.get(id)!)]));
}
