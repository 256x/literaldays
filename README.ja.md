# literaldays

[English](README.md) | 日本語

日記や、日付のある記事のための小さな静的サイトジェネレータ。Go のバイナリ1つ、ふつうの Markdown、ふつうの Go テンプレート。2,700記事のサイトが約8秒でビルドできる。

- TOML または YAML の front matter 付き Markdown
- リンクカード: `@card URL` で、任意のページのタイトル・画像・説明を表示
- 画像、YouTube、Spotify、X の埋め込み。自分で@記法を足すこともできる
- 月別アーカイブと全文検索を標準装備。検索にサーバーはいらない
- RSS とサイトマップ
- 前後の記事へのリンク。日記向けに「別の年の同じ日」へのリンクも
- 管理するタグやカテゴリはない。プラグインもなく、設定もほとんどない。探したければ検索する

## なぜタグもカテゴリも無いのか

使わないから。

カテゴリを見て回ることはない。タグのページを見返すこともない。その日を見るか、検索する。

日記は、起きた順に積み重なる日々だ。タグ付けは、記事ごとに「これは何についてか」を決め、その言葉を何年も整え続けることを求める。その手間は省かれて、タグは腐る。

だから、記事の情報は日付と、あればタイトルだけ。探すときは、時間(月ごとのアーカイブ、前後の記事、別の年の同じ日)か、言葉(ブラウザ内の全文検索)で。それでも足りなければ、記事は普通のテキストファイルなので、`grep` する。

全文検索が後付けではなく標準なのは、そのため。日記は自分のために書くもので、読者は自分自身だ。覚えているのは書いた言葉であって、分類したカテゴリではない。探すのは自分で、頼りになるのは自分の記憶だ。タグに煩わされず、思い出した言葉をそのまま入れて探せること。それが大事になる。

[Literal Memo](https://github.com/256x/memo) と同じ考え方: まず書く、整理はしない。

## はじめる

```
go install github.com/256x/literaldays@latest
literaldays init mysite
cd mysite
literaldays serve          # http://localhost:1313/ 。変更すると再ビルド
literaldays build          # public/ に出力
```

プレビューは `127.0.0.1` ではなく `localhost` で開くこと。アドレスが IP 番号のページでは、YouTube が埋め込み動画の再生を拒否する。

`init` は、動く小さなサイトを作る(サンプル記事3本、月別アーカイブ、検索ページ、いくつかのテンプレート、スタイルシート1つ)。既存のファイルは上書きしない。

## 公開する

`literaldays build` の結果は `public/` の中の普通のファイルで、サーバーも実行環境も要らない。公開の方法は2つある。

**手元でビルドして、フォルダをアップロードする。**

自分のマシンで `literaldays build` を実行し、`public/` を静的ファイルを配信できる場所にコピーする。自前サーバーへの `rsync`、GitHub Pages のブランチ、Netlify のドラッグ&ドロップ、Cloudflare Pages の直接アップロード、S3 のバケットなど。ホスト側に必要なのはファイルだけ。

**ホストにビルドさせる。**

サイトのリポジトリを push すると、ホストが1つのコマンドを実行する。Cloudflare Pages はこの方法で動く(fumi.day もこれ)。Netlify や GitHub Pages(Actions 経由)なども、必要なのは Go と1つのコマンドだけなので同じように動くはずだが、試したのは Cloudflare Pages だけ。

### サイトのリポジトリで版を固定する

ホストがテストしたのと同じ版でビルドするように、サイトのリポジトリに版を記録しておく(最初に1回だけ)。

```
go mod init github.com/you/site
go get -tool github.com/256x/literaldays@latest
```

そうすれば、ビルドコマンドは常に同じになる。

```
go tool literaldays build
```

出力ディレクトリは `public`。更新するときは、`go get -tool` の行をもう一度実行する。`go tool literaldays version` で、使っているリリースが分かる。

ホストには Go が必要。`go.mod` の `tool` 行は Go 1.24 からの機能で、literaldays 自体も Go 1.26 を必要とする(依存ライブラリの1つが要求するため)。そのため `go get -tool` を実行すると、サイトの `go` 行もその版に上がる。古い Go でも必要なツールチェーンは自動で取得されるが、ホストでは版を指定するほうが簡単。Cloudflare Pages なら、環境変数 `GO_VERSION` を設定する(たとえば `1.26.0` 以上)。ほかのホストにも同様の設定がある。

## サイトの構成

```
site.toml                title, base_url, lang, timezone, posts_dir, rss_limit, [[menu]]
content/posts/*.md       記事。/posts/<ファイル名>/ に出力
content/*.md             固定ページ(about, archives, search など)。/<ファイル名>/ に出力
templates/               base, home, single, list (必須), archives, search
templates/shortcodes/    @記法ごとに1ファイル
assets/css/style.css     圧縮してハッシュ付きの名前で出力
static/                  そのままコピー
data/ogp.json            リンクカードのキャッシュ
```

記事は `content/posts/` に置く。別の名前にするには、`site.toml` に `posts_dir = "journal"` のように指定する。アドレスもそれに合わせて変わる。最新の記事がホームページになり、`/posts/` が全記事の一覧、`/archive/202601/` が月ごとの一覧になる。月は記事の日付から決まるので、タグ付けは要らない。

### front matter

```
---
title: "20260101"
date: 2026-01-01
---
```

TOML(`+++`)でも書ける。キーは `title`、`date`、`layout`、`image`、`url`(アドレスの上書き)、`draft`。未来の日付の記事は、その日まで公開されない。

### サブタイトル

専用の項目はない。記事の本文にある最初の `###` 見出しがサブタイトルになる。見出しを記事の一部として書けば、一覧ではタイトルの横に表示され、フィードでは `20261209 | A day at the sea` の形になり、検索データにも入る。タイトルが日付の日記でも、その日が何の日だったかが分かる仕組み。`###` 見出しが無い記事には、サブタイトルが無いだけ。

## 自分のものにする

雛形は、ごくシンプルにしてある。何かを変えたい時に、どのファイルを編集すればいいかは以下の通り。

| 変えたいもの | 編集するもの |
|---|---|
| サイト名、アドレス、記事のフォルダ | `site.toml` |
| ヘッダのメニュー(名前、アドレス、アイコン) | `site.toml` の `[[menu]]` |
| ファビコン | `static/favicon.svg` を差し替える(または `static/favicon.ico` を足して、`base.html` の `<link rel="icon">` を変える) |
| 色、フォント、余白 | `assets/css/style.css` |
| ヘッダ、メニュー、フッタ、`<head>` | `templates/base.html` |
| 記事1本の見た目 | `templates/single.html` |
| ホームページ | `templates/home.html` |
| 記事の一覧、月ごとの一覧 | `templates/list.html` |
| アーカイブの表、検索ページ | `templates/archives.html`、`templates/search.html` |
| about ページ | `content/about.md` |
| `@img`、`@card`、`@youtube`、`@spotify`、`@x` の見た目 | `templates/shortcodes/<名前>.html` |
| そのまま配信する画像などのファイル | `static/`(`@img` 用は `static/img/`) |

他のサイトのフォントやスクリプトは、`base.html` の `<head>` に書く。

### メニュー

```
[[menu]]
name = "Archive"
url = "/archives/"
icon = "fa-regular fa-calendar"   # 省略可
```

1項目が1ブロック。書いた順に並ぶ。`icon`([Font Awesome](https://fontawesome.com/search?o=r&m=free) の無料版のクラス名)を指定すると、アイコンだけが表示され、名前はツールチップと読み上げ用のラベルとして残る。`icon` が無ければ、名前が文字で表示される。雛形の `base.html` は Font Awesome を CDN から読み込み、`.Site.Menu` を並べている。アイコンを使わないなら、`<link>` を消してよい。

## 検索

ビルドのたびに `index.json` が作られる。全記事のタイトルと本文が入っている。雛形の `search.html` がそれを読み込み、ブラウザの中で絞り込むので、動かすものも、設定するものも要らない。検索が要らなければ、`content/search.md`、`templates/search.html`、`site.toml` の `[[menu]]` にある Search の項目を削除する。

## @記法

コードブロックの外にある、`@` で始まる行(@記法)は、`templates/shortcodes/<名前>.html` の出力に置き換えられる。

```
@img photo.jpg                       /img/photo.jpg 。static/img/ から
@card https://example.com/           リンクカード
@youtube PT2_F-1esPk                 ID または URL
@spotify https://open.spotify.com/track/7BKLCZ1jbUBVqRi2FVlTVw
@x https://x.com/jack/status/20      X の投稿を埋め込む
```

未知の名前があると、ビルドがそのファイル名を示して止まる。

### リンクカード

`@card URL` は、そのページ自身の OGP タグから作られる。`@card URL タイトル` でタイトルを上書きでき、`@card URL 画像のURL タイトル` で画像も指定できる。

キャッシュに無いページは、ビルド中に取得する。ビルドのたびにネットワークへ接続したくなければ、一度キャッシュしておく。

```
literaldays fetch        # 新しい URL を data/ogp.json に追加
```

`data/ogp.json` はコミットしておく。キャッシュ済みのカードは、ネットワーク無しでそのまま使われる。取得したくない URL は、このファイルに `"https://…": {}` と書いておく。自分のサイト(`base_url`)へのリンクは、ローカルの記事から取得する。

### 自分の@記法を作る

`templates/shortcodes/hello.html` を作る。

```
<p>Hello, {{ .Get 0 }}!</p>
```

記事に `@hello world` と書く。`.Get 0`、`.Get 1` … は、名前の後ろに空白で区切って書いた語。`.Page` は、いま表示している記事。雛形の about ページに、例として `@ldbadge`(`version` 関数で、literaldays の版を表示するバッジ)が入っている。

## テンプレート

テンプレートは Go の [`html/template`](https://pkg.go.dev/html/template) で、Hugo と同じエンジン。ページのテンプレートが `main` を定義し、`base.html` がそれを包む。

```
{{ define "main" }} … {{ end }}
```

**レイアウト**: `home`、`single`、`list` は必須。固定ページは front matter の `layout:` で別のレイアウトを選べる(`content/search.md` や `content/archives.md` がそうしている)。`archives` は `.Years`(年×月の表)を受け取る。

**データ**(`.`):

| | |
|---|---|
| `.Site` | `Title`、`BaseURL`、`RSSLimit`、`Lang`、`Year`、`Menu`、`CSS`、`Integrity`(後ろの2つは `<link rel="stylesheet">` に使う) |
| `.Title` | ページの `<title>`。ホームでは空 |
| `.Page` | 記事: `Title`、`Date`、`Base`(ファイル名)、`URL`、`Content`、`Plain`、`Subtitle`、`Image` |
| `.Prev`、`.Next` | 古い記事 / 新しい記事 |
| `.Pages` | 一覧ページの記事。新しい順 |
| `.Years` | `archives` で、各年とその12か月(`Num`、`Key`、`Has`) |
| `.Same` | 別の年の、同じ月日の記事 |
| `.Older`、`.Newer` | 月ごとの一覧で、前の月 / 次の月のアドレス |

**関数**: `abs`(ルート相対 URL を絶対 URL に)、`truncate N s`、`base`、`dir`、`linkify`、`num`、`srcattr`(非 ASCII の URL を読める形のまま保つ `src` 属性)、`version`(ジェネレータのリリース。`v0.3.1` など。ソースからのビルドなら `dev`)、リンクカード用の `webcard`。

雛形のテンプレートが、いちばん短い動く例。

## Hugo との違い

テンプレートの構文は同じで、共通するのはそれだけ。タクソノミーの設定も、`partial` も、`.Site.Pages` も、テーマも、ショートコードの `{{< >}}` 構文も無い。@記法は `@` で始まる1行。そのかわり、覚えることがほとんど無い。

## 作者のサイト固有の機能

ふつうのサイトには要らないので、雛形には入れていない。[fumi.day](https://fumi.day) が使っているため、ジェネレータの中には入っている。

### 短い投稿(「ほげ」)

`content/hoge/` にある記事(または `hoge` のタグが付いた記事)は、日記とは別の短い投稿になる。専用のページは無く、記事の一覧にも、フィードにも、検索にも出ない。古い順に番号が振られ(`.Page.HogeNum`)、`/hoge/` に新しい順で `hoge_per_page` 件ずつ並ぶ(`templates/hoge.html` が必要)。最新のものが `.Site.Latest` になる。`@hoge 12` で、ほげ12番を記事に埋め込める。ほげの中では、@記法は解釈されない(スマホで打つものなので)。メールでの投稿のしかたは、[docs/email-posting.md](docs/email-posting.md)(英語)に書いてある。

### そのほかの@記法

`@amazon URL [画像] タイトル | 著者`(Amazon のページのカード)、`@mixi2`、`@tiktok`、`@twitter`(`@x` と同じ)、`@video SRC [autoplay] [loop]`、`@message [入力欄の文言]`。それぞれ、同じ名前のテンプレートが `templates/shortcodes/` に必要。`@message` は入力欄の文言を渡すだけで、フォームと受け口はサイトの側にある。

## 補足

- `site.toml` の `lang`(既定は `en`)でサイトの言語(フィードと `.Site.Lang`)、`timezone`(既定は `UTC`。`Asia/Tokyo` のような名前)でフッタの年とフィードの時刻を決める
- MIT ライセンス
