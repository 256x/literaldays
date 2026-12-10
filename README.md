# literaldays

English | [日本語](README.ja.md)

A small static site generator for a diary or any dated posts. One Go binary, plain Markdown files,
ordinary Go templates. A site of 2,700 posts builds in about eight seconds.

- Markdown with TOML or YAML front matter
- Link cards: `@card URL` shows the title, image and description of any page
- Embeds for images, YouTube, Spotify and X, and your own directives
- Month-by-month archive and full-text search, built in; search needs no server
- RSS and a sitemap
- Previous / next links, and "same day in other years" links for a diary
- No tags or categories to manage, no plugins, almost no configuration. If you
  need to find something, search for it.

## Why there are no tags or categories

Because you don't use them.

You don't browse categories. You don't revisit tag pages. You look at that day,
or you search.

A diary is a pile of days, in the order they happened. Tagging asks you to
decide, post after post, what each one is about, and to keep that vocabulary
tidy for years. That chore gets skipped, and the tags rot.

So a post has a date, and a title if you want one. That is all. You find things
by time (the archive of each month, previous and next, the same day in other
years) or by words (full-text search, in the browser). If that is not enough,
the posts are plain text files: `grep` them.

That is why full-text search comes built in, not as an extra. A diary is written
for yourself, and you are its reader. You remember the words you wrote, not the
category you would have filed them under. You are the one searching, and your
memory is all you have to go on. What matters is that you can type what you
remember and find it, with no tags in the way.

The same idea as [Literal Memo](https://github.com/256x/memo): write first,
organize never.

## Start

```
go install github.com/256x/literaldays@latest
literaldays init mysite
cd mysite
literaldays serve          # http://localhost:1313/, rebuilds and reloads on change
literaldays build          # writes public/
```

Open the preview as `localhost`, not `127.0.0.1`: YouTube refuses to play embedded
videos on a page whose address is an IP number.

`init` writes a small working site (three sample posts, month archives, a search page, a few templates, one stylesheet).
It never overwrites files.

## Documentation

- [Users guide](docs/USERS_GUIDE.md): publishing, site layout, customizing, `@` lines, templates
- [Posting by email](docs/email-posting.md)

The generator is MIT licensed.
