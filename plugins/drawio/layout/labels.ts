import type {DCell} from './model.js';

// Only the label helper is retained from the work package's diagnostic renderer.
export function labelOf(cell: DCell): string {
  const c4=cell.attrs['c4Name'];
  if(c4)return c4;
  return (cell.value??'').replace(/<[^>]*>/g,' ').replace(/&[a-z#0-9]+;/gi,' ').replace(/\s+/g,' ').trim();
}
