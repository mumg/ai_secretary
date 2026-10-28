import rules from './person-name-rules.json' with { type: 'json' };
import grammar from './person-name-gender.json' with { type: 'json' };

const normal = value => value.toLocaleLowerCase('ru').replaceAll('ё', 'е');
const text = value => typeof value === 'string' ? value.trim().normalize('NFC') : '';
const cyrillic = value => /^[А-Яа-яЁё]+$/u.test(value);
const patronymic = value => /(?:ович|евич|ич|овна|евна|ична)$/iu.test(value);
const surname = value => /(?:ова|ева|ина|ына|ов|ев|ин|ын|ский|цкий|ская|цкая|ый|ая|ых|их)$/iu.test(value);

// This classifies grammatical forms for inflection only. It does not infer,
// expose or persist a person's gender identity or modify the source profile.
function grammaticalClass(value, role) {
  const set = grammar.gender[role], word = normal(value);
  if (!cyrillic(value) || !set) return null;
  for (const [gender, names] of Object.entries(set.exceptions || {})) {
    if (names.some(name => normal(name) === word)) return gender;
  }
  const matches = Object.entries(set.suffixes || {}).flatMap(([gender, endings]) =>
    endings.filter(ending => word.endsWith(normal(ending))).map(ending => ({ gender, length: ending.length })));
  matches.sort((a, b) => b.length - a.length);
  if (!matches.length) return null;
  const best = matches.filter(match => match.length === matches[0].length);
  return best.every(match => match.gender === best[0].gender) ? best[0].gender : null;
}

function inflectWord(value, role, gender, firstWord) {
  if (!cyrillic(value)) return value;
  const word = normal(value), set = rules[role];
  for (const [kind, candidates] of [['exceptions', set.exceptions || []], ['suffixes', set.suffixes || []]]) {
    for (const rule of candidates) {
      if (rule.gender !== 'androgynous' && rule.gender !== gender) continue;
      if (rule.tags?.includes('first_word') && !firstWord) continue;
      if (!rule.test.some(sample => kind === 'exceptions' ? word === normal(sample) : word.endsWith(normal(sample)))) continue;
      const modification = rule.mods[3]; // instrumental, following nominative
      if (modification === '.') return value;
      const removed = modification.match(/^-*/)[0].length;
      const ending = modification.slice(removed);
      const result = value.slice(0, value.length - removed) + ending;
      return value === value.toLocaleUpperCase('ru') ? result.toLocaleUpperCase('ru') : result;
    }
  }
  return value;
}

function inflect(value, role, gender) {
  const parts = value.split(/([-‐‑\s]+)/u);
  const words = parts.filter(part => cyrillic(part));
  let wordIndex = 0;
  return parts.map(part => {
    if (!cyrillic(part)) return part;
    const firstWord = wordIndex++ === 0 && words.length > 1;
    if (gender) return inflectWord(part, role, gender, firstWord);
    // If grammatical class is unknown, only apply transformations shared by
    // both classes. In particular, an ambiguous name cannot masculinize a surname.
    const male = inflectWord(part, role, 'male', firstWord);
    const female = inflectWord(part, role, 'female', firstWord);
    return male === female ? male : part;
  }).join('');
}

function nameParts(person) {
  const structured = [['firstname', text(person.firstName)], ['middlename', text(person.middleName)], ['lastname', text(person.lastName)]];
  if (structured.some(([, value]) => value)) return structured.filter(([, value]) => value);
  const display = text(person.displayName);
  const words = display.split(/\s+/u).filter(Boolean);
  if (words.length === 1) return [['firstname', display]];
  if (words.length === 2) return [['firstname', words[0]], ['lastname', words[1]]];
  if (words.length === 3) {
    if (patronymic(words[1])) return [['firstname', words[0]], ['middlename', words[1]], ['lastname', words[2]]];
    if (patronymic(words[2])) {
      const reversed = surname(words[0]) && !surname(words[1]);
      return [[reversed ? 'lastname' : 'firstname', words[0]], [reversed ? 'firstname' : 'lastname', words[1]], ['middlename', words[2]]];
    }
  }
  return [['unparsed', display]];
}

/** Format a person's source name in Russian instrumental without a title prefix.
 * Prefer firstName/middleName/lastName; displayName is a compatibility fallback.
 * grammaticalGender may explicitly be male/female/unknown. Unknown or conflicting
 * grammatical forms keep uncertain endings unchanged. The input is immutable.
 */
export function instrumentalPersonName(person = {}) {
  if (!person || typeof person !== 'object' || Array.isArray(person)) return '';
  const parts = nameParts(person);
  let gender = null;
  if (person.grammaticalGender != null) {
    gender = ['male', 'female'].includes(person.grammaticalGender) ? person.grammaticalGender : null;
  } else {
    const classes = new Set(parts.filter(([role]) => role === 'firstname' || role === 'middlename')
      .flatMap(([role, value]) => value.split(/[-‐‑\s]+/u).map(word => grammaticalClass(word, role)))
      .filter(value => value === 'male' || value === 'female'));
    if (classes.size === 1) gender = [...classes][0];
  }
  return parts.map(([role, value]) => role === 'unparsed' ? value : inflect(value, role, gender)).join(' ');
}
