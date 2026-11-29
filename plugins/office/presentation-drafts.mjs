import {randomUUID} from 'node:crypto';
import {readFileSync, renameSync, rmSync, writeFileSync} from 'node:fs';
import {mkdir, readFile, rename, rm, writeFile} from 'node:fs/promises';
import path from 'node:path';
import {DatabaseSync} from 'node:sqlite';
import {ToolInputError} from '../../plugin-sdk/tools.mjs';
import {inspectPresentation} from './presentation-preview.mjs';

const uuid = /^[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}$/i;

function resourceDirectory(execution, id) {
 if (!execution.workspace?.scopeDirectory) throw new ToolInputError('Для черновиков PPTX требуется рабочая папка текущей сессии');
 if (typeof id !== 'string' || !uuid.test(id)) throw new ToolInputError('Передай resource_id из результата create_presentation');
 return path.join(execution.workspace.scopeDirectory, 'pptx', id.toLowerCase());
}

function writeSnapshot(file, draft) {
 const temporary = file + '.' + randomUUID();
 try {
  writeFileSync(temporary, JSON.stringify(draft), {flag:'wx', mode:0o600});
  renameSync(temporary, file);
 } finally {
  rmSync(temporary, {force:true});
 }
}

function readSnapshot(directory) {
 try {
  const draft = JSON.parse(readFileSync(path.join(directory, 'draft.json'), 'utf8'));
  draft.slide_revisions ??= draft.spec.slides.map(() => 1);
  return draft;
 } catch (error) {
  if (error.code !== 'ENOENT') throw error;
  return null;
 }
}

// SQLite's reserved lock spans processes and is released by the OS on exit.
// The transaction protects the JSON snapshot's entire read-modify-write.
function updateDraft(directory, change) {
 const lock = new DatabaseSync(path.join(directory, 'draft-lock.sqlite'));
 try {
  lock.exec('PRAGMA busy_timeout=5000; BEGIN IMMEDIATE');
  const {draft, result} = change(readSnapshot(directory));
  if (draft) writeSnapshot(path.join(directory, 'draft.json'), draft);
  return result;
 } finally {
  lock.close();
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
  const file = path.join(directory, 'assets', id);
  const temporary = file + '.' + randomUUID();
  try {
   await writeFile(temporary, input.bytes ?? Buffer.from(input.data_base64, 'base64'), {flag:'wx', mode:0o600});
   await rename(temporary, file);
  } finally {
   await rm(temporary, {force:true});
  }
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
 const receipt = draft => ({resource_id, draft_revision:draftRevision(draft), status:'draft', slides_count:draft.spec.slides.length});
 const existing = readSnapshot(directory);
 if (existing) return receipt(existing);
 await mkdir(directory, {recursive:true, mode:0o700});
 await captureAssets(directory, args, read);
 return updateDraft(directory, current => {
  if (current) return {result:receipt(current)};
  const draft = {spec:args, inspections:args.slides.map(() => null), slide_revisions:args.slides.map(() => 1), replacements:{}};
  return {draft, result:receipt(draft)};
 });
}

export function draftRevision(draft) {
 return draft.slide_revisions.reduce((revision, slideRevision) => revision + slideRevision - 1, 1);
}

export function openDraft(args, execution) {
 const directory = resourceDirectory(execution, args.resource_id);
 const draft = readSnapshot(directory);
 if (!draft) throw new ToolInputError('Черновик PPTX не найден в текущей сессии');
 if (args.draft_revision !== undefined && args.draft_revision !== draftRevision(draft))
  throw new ToolInputError('/draft_revision: черновик изменён. Получи текущую draft_revision через get_presentation_slide.');
 return {
  ...draft,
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

export async function replaceSlide(args, execution, read) {
 const draft = openDraft(args, execution);
 const index = slideIndex(draft, args.slide_number);
 const receipt = revision => ({resource_id:args.resource_id, slide_number:args.slide_number, draft_revision:revision, inspection_required:true});
 const previous = current => current.replacements[execution.stepId]?.draft_revision ?? draftRevision(current);
 if (Object.hasOwn(draft.replacements, execution.stepId)) return receipt(previous(draft));
 const checkRevision = current => {
  if (current.slide_revisions[index] !== args.slide_revision)
   throw new ToolInputError('/slide_revision: слайд изменён. Перечитай его через get_presentation_slide и примени правку к актуальной версии.');
 };
 checkRevision(draft);
 validateSlide(args.slide);
 const directory = resourceDirectory(execution, args.resource_id);
 await captureAssets(directory, args.slide, read);
 return updateDraft(directory, current => {
  if (Object.hasOwn(current.replacements, execution.stepId)) return {result:receipt(previous(current))};
  checkRevision(current);
  const id = args.slide.id || `slide-${index+1}`;
  if (current.spec.slides.some((slide, i) => i !== index && (slide.id || `slide-${i+1}`) === id))
   throw new ToolInputError('/slide/id: такой идентификатор уже есть у другого слайда');
  current.spec.slides[index] = args.slide;
  current.slide_revisions[index]++;
  current.inspections[index] = null;
  const revision = draftRevision(current);
  current.replacements[execution.stepId] = {draft_revision:revision};
  return {draft:current, result:receipt(revision)};
 });
}

export async function inspectSlide(args, execution) {
 const draft = openDraft(args, execution);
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
 const slideWarnings = warnings.map(rebaseIssue);
 const normalize = text => String(text ?? '').trim().replace(/\s+/gu, ' ');
 const title = normalize(slide.title);
 if (title && normalize(slide.notes) && slide.blocks.every(block =>
  block.type === 'text' && (block.role === 'page_number' || !normalize(block.text) || normalize(block.text) === title))) {
  slideWarnings.push({path:`/slides/${index}/blocks`, message:'На слайде виден только заголовок. Остальной материал находится в заметках. Если материал должен быть виден при показе, добавь содержательные блоки и проверь слайд снова.'});
 }
 const id = slide.id || `slide-${index+1}`;
 if (draft.spec.slides.some((other, i) => i !== index && (other.id || `slide-${i+1}`) === id))
  layoutErrors.push({path:`/slides/${index}/id`, message:'Идентификатор слайда уже используется в этом черновике'});
 const ok = layoutErrors.length === 0;
 const revision = updateDraft(resourceDirectory(execution, args.resource_id), current => {
  if (draft.slide_revisions[index] !== current.slide_revisions[index])
   throw new ToolInputError('Слайд изменился во время проверки. Повтори inspect_presentation_slide для того же номера.');
  current.inspections[index] = ok;
  return {draft:current, result:draftRevision(current)};
 });
 return {resource_id:args.resource_id, draft_revision:revision, slide_number:args.slide_number, ok, errors:layoutErrors,
  warnings:slideWarnings,
  layout_constraints:layout_constraints.map(section => ({...section,path:rebase(section.path),blocks:section.blocks.map(rebaseIssue)})),
  ...(truncated ? {truncated:true} : {})};
}

export function requireInspectedSlides(draft) {
 const due = draft.inspections.flatMap((ok, i) => ok === true ? [] : [i+1]);
 if (due.length) throw new ToolInputError('Исправь ошибки и получи ok=true через inspect_presentation_slide для слайдов: '+due.join(', '));
}
