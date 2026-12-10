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
