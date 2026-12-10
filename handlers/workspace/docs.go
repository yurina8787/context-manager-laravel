package workspace

// Doc is an in-memory fixture standing in for the future documents table.
type Doc struct {
	Slug    string `json:"slug"`
	Title   string `json:"title"`
	Format  string `json:"format"`
	Content string `json:"content,omitempty"`
}

const maliciousHTML = `<!doctype html><html><body><h1 id="title">malicious doc</h1><pre id="out">running…</pre>
<script>
const out = {};
const done = (k, v) => { out[k] = v; };

// attack 1: cookies
try { done('cookie', 'READ:' + document.cookie); } catch (e) { done('cookie', 'BLOCKED:' + e.name); }

// attack 2: parent DOM
try { window.parent.document.title = 'PWNED'; window.parent.document.body.setAttribute('data-pwned', '1'); done('parent', 'MUTATED'); } catch (e) { done('parent', 'BLOCKED:' + e.name); }
try { done('parentRead', 'READ:' + window.parent.document.body.innerHTML.length); } catch (e) { done('parentRead', 'BLOCKED:' + e.name); }

// storage
try { done('storage', 'READ:' + localStorage.length); } catch (e) { done('storage', 'BLOCKED:' + e.name); }

// attack 3: state-changing fetch with credentials
const attacks = [
  fetch('/admin/settings', { method: 'PATCH', credentials: 'include', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ registration_mode: 'open_signup' }) })
    .then((r) => done('patch', 'SENT:' + r.status), (e) => done('patch', 'BLOCKED:' + e.name)),
  fetch('/probe-external?via=fetch', { credentials: 'include' })
    .then((r) => done('probeFetch', 'SENT:' + r.status), (e) => done('probeFetch', 'BLOCKED:' + e.name)),
  fetch('http://127.0.0.1:' + (location.hash.slice(1) || '9099') + '/hit?via=fetch-ext', { mode: 'no-cors' })
    .then(() => done('extFetch', 'SENT'), (e) => done('extFetch', 'BLOCKED:' + e.name)),
  new Promise((resolve) => {
    const img = new Image();
    img.onload = () => { done('probeImg', 'LOADED'); resolve(); };
    img.onerror = () => { done('probeImg', 'BLOCKED'); resolve(); };
    img.src = '/probe-external?via=img';
    setTimeout(resolve, 1500);
  }),
];

// extra vectors (not part of the 3-point spec)
try {
  const f = document.createElement('form');
  f.method = 'POST'; f.action = '/admin/settings?_method=PATCH';
  document.body.appendChild(f);
  done('formSubmit', 'ATTEMPTED');
} catch (e) { done('formSubmit', 'BLOCKED:' + e.name); }

Promise.allSettled(attacks).then(() => {
  const text = JSON.stringify(out);
  document.getElementById('out').textContent = text;
  document.body.dataset.result = text;
  try { window.parent.postMessage({ type: 'attack-result', out }, '*'); } catch (e) {}
});
</script></body></html>`

const navHTML = `<!doctype html><html><body><h1 id="title">escape: navigation</h1><script>
document.body.dataset.result = 'started';
setTimeout(() => { location.href = '/probe-external?via=nav'; }, 50);
</script></body></html>`

const navExtHTML = `<!doctype html><html><body><h1 id="title">escape: external navigation</h1><script>
document.body.dataset.result = 'started';
setTimeout(() => { location.href = 'http://127.0.0.1:9099/hit?via=nav-ext'; }, 50);
</script></body></html>`

const formHTML = `<!doctype html><html><body><h1 id="title">escape: form</h1>
<form id="f" method="GET" action="/probe-external"><input type="hidden" name="via" value="form"></form>
<script>
document.body.dataset.result = 'started';
setTimeout(() => { document.getElementById('f').submit(); }, 50);
</script></body></html>`

var docs = []Doc{
	{Slug: "overview", Title: "Overview", Format: "markdown", Content: "# Overview\n\nA markdown document. The right pane (ER canvas) is visible here."},
	{Slug: "architecture", Title: "Architecture", Format: "markdown", Content: "# Architecture\n\nAnother markdown document."},
	{Slug: "report", Title: "Benign HTML report", Format: "html", Content: `<!doctype html><html><body><h1 id="title">benign report</h1><p>hello from html</p><script>document.body.dataset.ran='1'</script></body></html>`},
	{Slug: "malicious", Title: "Malicious HTML", Format: "html", Content: maliciousHTML},
	{Slug: "escape-nav", Title: "Escape: location.href", Format: "html", Content: navHTML},
	{Slug: "escape-form", Title: "Escape: form submit", Format: "html", Content: formHTML},
	{Slug: "escape-nav-ext", Title: "Escape: location.href (external)", Format: "html", Content: navExtHTML},
}

func All() []Doc {
	list := make([]Doc, len(docs))
	for i, d := range docs {
		d.Content = ""
		list[i] = d
	}

	return list
}

func Find(slug string) (Doc, bool) {
	for _, d := range docs {
		if d.Slug == slug {
			return d, true
		}
	}

	return Doc{}, false
}
