# Contributing to Phos

Thanks for helping. Phos is a small project for home servers, so the bar is simple: keep it fast, keep it safe for people's files, and keep it easy to read.

## Reporting a bug

Open an issue with the **Bug report** template and include:

- The version and build stamp (avatar menu, or `curl http://<server>:8080/healthz`).
- What you did, what you expected, and what happened instead.
- Desktop or phone, and which browser.
- The log around the time: `docker compose logs --tail=200 phos`.

Please remove passwords, API keys and private paths before posting.

## Suggesting a feature

Open an issue with the **Feature request** template. Say what you are trying to do, not only the button you'd like: there may be a simpler way.

## Working on the code

See [Local development](README.md#local-development) in the README for running Phos without Docker, and [Code map](README.md#code-map) for where things live.

Before opening a pull request:

```bash
gofmt -l .          # must print nothing
go vet ./...
go test ./...
go build -o phos . && ./phos version
node -e "for (const f of ['web/app.js','web/i18n.js']) new Function(require('fs').readFileSync(f,'utf8'))"
```

Then click through an **Albums** library, a **Videos** library, the viewer and Admin, at desktop and phone width, in English and Portuguese.

Guidelines:

- **Your files come first.** Nothing deletes media directly: it goes to the Bin. Tools make a plan first and every change can be undone.
- **One dependency.** The only Go dependency is `github.com/lib/pq`; prefer the standard library. The web app is plain JavaScript with no build step.
- **Database changes are additive** (`ADD COLUMN IF NOT EXISTS`). See [Conventions](README.md#conventions).
- **Every new text in the app** goes into `web/i18n.js` with its Portuguese (Portugal) translation.
- **Update the docs:** `README.md` for behaviour and API changes, `CHANGELOG.md` for anything a user would notice.
- **Small pull requests** are easier to review than big ones. One topic each.

## Licence

By contributing you agree that your contribution is licensed under the [GNU AGPL v3.0](LICENSE), like the rest of Phos.
