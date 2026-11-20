import {randomUUID} from 'node:crypto';
import {mkdir, readFile, rename, rm, writeFile} from 'node:fs/promises';
import path from 'node:path';
import {ToolInputError} from '../../plugin-sdk/tools.mjs';
import {inspectPresentation} from './presentation-preview.mjs';

const uuid = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i;

function resourceDirectory(execution, id) {
 if (!execution.workspace?.scopeDirectory) throw new ToolInputError('Для черновиков PPTX требуется рабочая папка текущей сессии');
 if (typeof id !== 'string' || !uuid.test(id)) throw new ToolInputError('Передай resource_id из результата create_pptx');
 return path.join(execution.workspace.scopeDirectory, 'pptx', id.toLowerCase());
}

async function writeSnapshot(file, bytes) {
 const temporary = file + '.' + randomUUID();
 try {
  await writeFile(temporary, bytes, {flag:'wx', mode:0o600});
  await rename(temporary, file);
 } finally {
  await rm(temporary, {force:true});
 }
}

function fileIDs(value, ids = new Set()) {
 if (value && typeof value === 'object') {
  for (const [key, item] of Object.entries(value)) {
   if (key === 'file_id') {
    if (typeof item !== 'string' || !uuid.test(item)) throw new ToolInputError('Передай действительный file_id изображения или шрифта');
    ids.add(item);
   } else fileIDs(item, ids);
  }
 }
 return ids;
}

async function captureAssets(directory, value, read) {
 const ids = fileIDs(value);
 if (!ids.size) return;
 await mkdir(path.join(directory, 'assets'), {recursive:true, mode:0o700});
 for (const id of ids) {
  const input = await read(id);
  await writeSnapshot(path.join(directory, 'assets', id), input.bytes ?? Buffer.from(input.data_base64, 'base64'));
 }
}

// Drafts keep their public structure verbatim. Only the renderer needs the
// individual coordinates used by the existing Office layout engine.
export function draftLayout(spec) {
 return {...spec, slides:spec.slides.map(slide=>({...slide,blocks:slide.blocks.map(({box,...block})=>{
  const [x,y,w,h]=box;
  return {...block,x,y,w,h};
 })}))};
}

function validateSlide(slide) {
 if (typeof slide?.notes !== 'string') throw new ToolInputError('Передай в notes текст заметок или пустую строку');
 if (!Array.isArray(slide.blocks)) throw new ToolInputError('У слайда должен быть массив blocks');
 for (const [index,block] of slide.blocks.entries()) {
  if (!Array.isArray(block?.box) || block.box.length !== 4 || !block.box.every(Number.isFinite))
   throw new ToolInputError(`/blocks/${index}/box: передай четыре числа [x, y, ширина, высота]`);
 }
}

export async function createDraft(args, execution, read) {
 args.slides.forEach(validateSlide);
 const resource_id = execution.stepId;
 const directory = resourceDirectory(execution, resource_id);
 const file = path.join(directory, 'draft.json');
 try {
  const {spec} = JSON.parse(await readFile(file, 'utf8'));
  return {resource_id, status:'draft', slides_count:spec.slides.length};
 } catch (error) {
  if (error.code !== 'ENOENT') throw error;
 }
 await mkdir(directory, {recursive:true, mode:0o700});
 await captureAssets(directory, args, read);
 const draft = {spec:args, inspections:args.slides.map(() => null), replacements:{}};
 await writeSnapshot(file, JSON.stringify(draft));
 return {resource_id, status:'draft', slides_count:args.slides.length};
}

export async function openDraft(args, execution) {
 const directory = resourceDirectory(execution, args.resource_id);
 const file = path.join(directory, 'draft.json');
 let draft;
 try {
  draft = JSON.parse(await readFile(file, 'utf8'));
 } catch (error) {
  if (error.code !== 'ENOENT') throw error;
  throw new ToolInputError('Черновик PPTX не найден в текущей сессии');
 }
 return {
  ...draft,
  async commit() { await writeSnapshot(file, JSON.stringify(draft)); },
  async capture(value, read) { await captureAssets(directory, value, read); },
  async read(id) {
   if (typeof id !== 'string' || !uuid.test(id)) throw new ToolInputError('Неверный file_id в черновике PPTX');
   try { return {bytes:await readFile(path.join(directory, 'assets', id))}; }
   catch (error) {
    if (error.code !== 'ENOENT') throw error;
    throw new ToolInputError('Ресурс изображения или шрифта отсутствует в черновике PPTX');
   }
  },
 };
}

export function slideIndex(draft, slideNumber) {
 if (!Number.isInteger(slideNumber) || slideNumber < 1 || slideNumber > draft.spec.slides.length)
  throw new ToolInputError(`/slide_number: укажи номер слайда от 1 до ${draft.spec.slides.length}`);
 return slideNumber - 1;
}

export async function replaceSlide(draft, args, execution, read) {
 const index = slideIndex(draft, args.slide_number);
 const receipt = {resource_id:args.resource_id, slide_number:args.slide_number, inspection_required:true};
 if (Object.hasOwn(draft.replacements, execution.stepId)) return receipt;
 validateSlide(args.slide);
 if (args.slide.id && draft.spec.slides.some((slide, i) => i !== index && (slide.id || `slide-${i+1}`) === args.slide.id))
  throw new ToolInputError('/slide/id: такой идентификатор уже есть у другого слайда');
 await draft.capture(args.slide, read);
 draft.spec.slides[index] = args.slide;
 draft.inspections[index] = null;
 draft.replacements[execution.stepId] = index;
 await draft.commit();
 return receipt;
}

export async function inspectSlide(draft, args) {
 const index = slideIndex(draft, args.slide_number);
 const slide = draft.spec.slides[index];
 const theme = {...draft.spec.theme};
 if (index !== 0) delete theme.cover_title_min_font_size;
 const {errors, warnings, layout_constraints, truncated} = await inspectPresentation(
  draftLayout({...draft.spec, theme, slides:[slide]}), draft.read, {diagnosticsOnly:true,overlapsAreErrors:true});
 const rebase = value => typeof value === 'string' ? value.replace(/^\/slides\/0(?=\/|$)/, `/slides/${index}`)
  .replace(/(\/blocks\/\d+)\/(x|y|w|h)$/, (_,prefix,key)=>`${prefix}/box/${['x','y','w','h'].indexOf(key)}`) : value;
 const rebaseIssue = item => ({...item, path:rebase(item.path), ...(item.other_path ? {other_path:rebase(item.other_path)} : {})});
 const layoutErrors = errors.map(rebaseIssue);
 const id = slide.id || `slide-${index+1}`;
 if (draft.spec.slides.some((other, i) => i !== index && (other.id || `slide-${i+1}`) === id))
  layoutErrors.push({path:`/slides/${index}/id`, message:'Идентификатор слайда уже используется в этом черновике'});
 const ok = layoutErrors.length === 0;
 draft.inspections[index] = ok;
 await draft.commit();
 return {resource_id:args.resource_id, slide_number:args.slide_number, ok, errors:layoutErrors,
  warnings:warnings.map(rebaseIssue),
  layout_constraints:layout_constraints.map(section => ({...section,path:rebase(section.path),blocks:section.blocks.map(rebaseIssue)})),
  ...(truncated ? {truncated:true} : {})};
}

export function requireInspectedSlides(draft) {
 const due = draft.inspections.flatMap((ok, i) => ok === true ? [] : [i+1]);
 if (due.length) throw new ToolInputError('Исправь ошибки и получи ok=true через inspect_pptx_slide для слайдов: '+due.join(', '));
}
