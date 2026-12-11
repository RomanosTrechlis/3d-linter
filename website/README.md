# website

Static, no build step. The only script is the self-hosted, cookieless Umami analytics tag. Deploy the folder as-is (NGINX, GitHub Pages, anything).
Preview locally: open `index.html`, or `python -m http.server` in this folder.

## Pages

`index.html` is the landing page; the documentation is in `docs/`. All pages share `site.css`.

## Adding a page

1. Copy a page in `docs/` and change its `<title>`, meta description, `<h1>` and content.
2. Add its link to the sidebar on every docs page, in the same position everywhere, and move
   `aria-current="page"` to it on the new page.
3. Update the previous/next links (`rel="prev"`, `rel="next"`) on the new page and its neighbours.
4. Add it to the `docs` list in [`cli/website/site_test.go`](../cli/website/site_test.go).
5. From `cli/`, run `go test -count=1 ./website/`. `-count=1` matters: Go otherwise reuses a cached
   pass after edits under `website/`.

The header and footer are the same markup on every page, so a change to either goes into all of them.

## Examples

Every example is input plus its exact outcome, and
[`cli/website/examples_test.go`](../cli/website/examples_test.go) proves it:

```html
<figure class="example" data-example="plural">
<p class="file-name">.glossary.yml</p>
<pre data-file=".glossary.yml"><code>terms:
  - use: practitioner
    avoid: [user]</code></pre>
<p class="file-name">signup.go</p>
<pre data-file="signup.go"><code>var users []string</code></pre>
<p class="command">$ 3dl check .</p>
<pre data-run="3dl check ." data-exit="1">signup.go:1:5: "users" is on the avoid list — use "practitioner" [vocab]
1 finding(s)</pre>
<p class="outcome">✗ fail · exit 1</p>
</figure>
```

The block:

- `data-example` is a name, unique on the page.
- Every `<pre>` in the figure has either `data-file` or `data-run`. Put the files first, then
  exactly one `data-run`.
- `data-file` is a relative path inside the example (subfolders work), each used once, or twice as
  said under `data-git`.
- `data-git`, on a `data-file` `<pre>` only, makes the example a git repo, for `--diff` and
  `--staged`. `data-git="base"` is committed in a first commit tagged `base`; `data-git="staged"` is
  written after that commit and `git add`ed; a file without `data-git` is written last and stays
  uncommitted. To change an existing file, give it twice: once as `base` and once after (staged or
  uncommitted).
- `data-run` starts with `3dl` and is split on spaces: no quotes, pipes or other shell characters.
- `data-exit` is the exit code: 0 clean, 1 findings, 2 error.
- What a reader sees is typed as real text, and the test fails when it disagrees with the
  attributes. Each goes in the same parent as its `<pre>`, right next to it:
  - `<p class="file-name">` before each `data-file`: the path. In a `data-git` example it ends in
    ` (committed on base)`, ` (staged)` or, for a file without `data-git`, ` (not committed)`.
  - `<p class="command">` before the `data-run`: `$ ` and the command.
  - `<p class="outcome">` after the `data-run`: `✓ pass · exit 0`, `✗ fail · exit 1` or `exit 2`.
- Only `<code>` and `<span>` go inside a `<pre>`. Write `<` as `&lt;`.
- The text counts byte for byte: a newline right after `<pre>` is dropped and a final newline is
  added. So don't indent the content or `</pre>`.
- Entities are decoded only with their `;`: numeric ones (`&#10003;`), `&apos;` and the HTML 4
  names (`&lt;`, `&gt;`, `&amp;`, `&quot;`, `&mdash;`). A newer name such as `&check;`, or `&lt`
  with no `;`, stays as typed in the test although a browser decodes it. Type the character itself.
- Other elements, such as `<div>`, may wrap a `<pre>` with its `<p>`s, and a `<figcaption>` may be
  added. Figures don't nest.
- `data-file`, `data-run` and `data-exit` outside such a figure fail the test.

The harness:

- Each example's files go into an empty temp dir, and the command runs there with a `3dl` built
  from this repo. A `.glossary.yml` is not shared between examples: each one shows its own.
- stdout and stderr together, and the exit code, must equal the `data-run` text and `data-exit`.
- There is no git repo unless a file has `data-git`. With one, `--diff base` compares with the
  `base` commit. Git reads no global or system config.
- `3dl --version` can't be an example: what it prints changes with each commit.

To get an example's output, write the block with any output, run
the test and copy the "actual" lines:

```sh
cd cli && go test -count=1 ./website/
```
