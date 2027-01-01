# Themes & Plugins Guide

> **🇬🇧 English** · [🇷🇺 Русский](themes.ru.md)

Inkbin uses a layered `OverlayFS`: built-in assets are embedded in `./inkbin`, and local `./themes/` and `./plugins/` folders placed next to the binary override or extend them at runtime without recompiling.

## Overriding the Default Theme

To tweak only CSS or a single template of the built-in `default` theme, place just the file you want to override in `./themes/default/`:

```text
./inkbin
./themes/
  └── default/
      ├── static/style.css       # overrides only style.css
      └── templates/post.html    # overrides only post.html
```

All other templates and assets continue to load from the embedded `default` theme automatically.

## Creating a Custom Theme

Create a new folder under `./themes/<theme-name>/`:

```text
./themes/minimal/
├── theme.json
├── static/
│   └── style.css
└── templates/
    ├── layout.html
    ├── index.html
    ├── post.html
    ├── page.html
    ├── tag.html
    ├── search.html
    └── 404.html
```

Inkbin automatically discovers all folders in `./themes/` and lists them in `/admin/settings`.

## Lightweight Plugins (`./plugins/`)

Drop HTML/JS/CSS snippet files into `./plugins/` next to `./inkbin`. Files are loaded in alphabetical order by suffix:

- `*.head.html` — injected right before `</head>` (e.g. privacy-friendly analytics, custom fonts, meta tags).
- `*.footer.html` — injected right before `</body>` (e.g. lightweight scripts).
- `*.post.html` — injected at the bottom of every blog post (e.g. self-hosted comments like Remark42, Giscus, or Cusdis).

Example `./plugins/01-comments.post.html`:

```html
<section class="comments">
  <!-- Your comments widget embed -->
</section>
```
