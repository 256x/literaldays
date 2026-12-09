# literaldays

A small static site generator for a diary, built for [fumi.day](https://fumi.day).

Record the version in the site repository, once:

```
go mod init github.com/you/site
go get -tool github.com/256x/literaldays@latest
```

Then, in the site directory (or pass `-C dir`):

```
go tool literaldays build   # writes public/
go tool literaldays serve   # http://127.0.0.1:1313/
go tool literaldays fetch   # cache webcard metadata
```

Run the `go get -tool` line again to upgrade.

## Directives

A line starting with `@` (outside code blocks, not in hoge posts):

```
@img 20200101_1                      /img/20200101_1.webp (or name.ext)
@card URL [image] Title
@amazon URL [image] Title | Author
@youtube ID-or-URL
@spotify type ID                     or a Spotify URL
@twitter URL
@tiktok URL
@mixi2 URL Title
@video SRC [autoplay] [loop]
@hoge 12
@message [placeholder text]
```

Each one renders `templates/shortcodes/<name>.html`; an unknown name fails the build.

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
