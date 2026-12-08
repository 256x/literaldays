# literaldays

A small static site generator for a diary, built for [fumi.day](https://fumi.day).

```
go run github.com/256x/literaldays@latest build   # writes public/
go run github.com/256x/literaldays@latest serve   # http://127.0.0.1:1313/
go run github.com/256x/literaldays@latest fetch   # cache webcard metadata
```

Run in the site directory, or pass `-C dir`.

## Site layout

```
site.toml            title, base_url, rss_limit, hoge_per_page
content/of/*.md      diary posts (TOML or YAML front matter)
content/hoge/*.md    short posts, tagged "hoge"
content/*.md         fixed pages
templates/*.html     base, home, single, list, hoge, archives, search, about
templates/shortcodes/*.html
assets/css/style.css minified and fingerprinted
static/              copied as is
data/ogp.json        webcard cache
```

This is tailored to one site rather than a general purpose tool.
