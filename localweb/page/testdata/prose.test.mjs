// What an agent wrote runs nothing on a signed-in page. Run by `just kit-tests`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { renderMarkdown } from '../assets/prose.js';

test('markup and script links in an agent\'s text come out as text', () => {
  const out = renderMarkdown('<script>a()</script>\n\nand <img src=x onerror=a()> [x](javascript:a()) [y](https://a.b/c)');
  assert.doesNotMatch(out, /<script|<img|href="javascript:/i);
  assert.match(out, /&lt;script&gt;/);
  assert.match(out, /href="https:\/\/a\.b\/c"/);
  const more = renderMarkdown('```mermaid\ngraph TD</pre><img src=x onerror=a()>\n```\n\n[x](<https://a.b/" onmouseover="a()>) [y](https://a.b/c \'" onmouseover="a()\')');
  assert.doesNotMatch(more, /<img|" onmouseover="/, 'a diagram, a link\'s address and its title');
});
