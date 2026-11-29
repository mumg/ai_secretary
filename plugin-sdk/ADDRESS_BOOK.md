# Address-book provider SDK

Behavior and security requirements: [address-book.md](../requirements/communications/address-book.md).
The executable wire schema is [address-book.schema.json](address-book.schema.json).

Declare the read-only permission and a verified module in the package manifest
(or source capability, which must also have the permission):

```json
{
  "permissions": ["address_book.search"],
  "source_mode": "on_demand",
  "address_book": {"version": 1, "handler": "address-book.mjs"}
}
```

Include the canonical `plugin-sdk/index.mjs` as `sdk/index.mjs` in the archive
and its digest in `sha256`, as for the other SDK functions. A standalone
address-book-only package is supported; its regular entrypoint is still required.
Packages with a configuration wizard use the existing `connection_check`
contract to validate credentials before enabling the source.

`address-book.mjs`:

```js
import {serveAddressBook} from './sdk/index.mjs';

await serveAddressBook({
  async search({query, limit, settings, signal}) {
    const url = new URL('/contacts', settings.base_url);
    url.searchParams.set('q', query);
    url.searchParams.set('limit', String(limit));
    const response = await fetch(url, {
      signal,
      headers: {Authorization: `Bearer ${settings.api_token}`},
    });
    if (response.status === 401 || response.status === 403)
      throw Object.assign(new Error('Authorization required'), {code: 'auth_required'});
    if (!response.ok) throw new Error('Provider unavailable');
    const result = await response.json();
    return {
      items: result.items.map(person => ({
        external_id: String(person.id),
        name: person.displayName,
        email: person.email,
        company: person.company || '',
        department: person.department || '',
        job_title: person.jobTitle || '',
        phones: (person.phones || []).map(value => ({label: 'Business', value})),
      })),
      truncated: Boolean(result.hasMore),
    };
  },
});
```

The host supplies one JSON request on stdin and accepts one JSON result on
stdout. The SDK validates the request and response, passes an abort signal,
and emits only generic error codes. Do not write logs to stdout or include
contacts, search strings or credentials in diagnostics. The process receives
only this source's settings, not a signed core write token. It runs in the
existing verified package sandbox; the host bounds time and output size.
