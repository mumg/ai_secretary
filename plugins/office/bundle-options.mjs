import {fileURLToPath} from 'node:url';

export const officeAliases={
 jszip:fileURLToPath(new URL('./zip-archive.cjs',import.meta.url)),
 setimmediate:'node:timers',
};
