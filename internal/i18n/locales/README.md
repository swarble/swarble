# The server's catalogs

A catalog of the messages Swarble's server writes for people, in a language other than English: `<code>.json`, after
the language's code in `models.Languages` (`tr.json`, `pt-BR.json`). It maps each message, as the code writes it in
English, to the same message in that language:

```json
{
  "Write the company's name, in at most %d characters.": "Şirketin adını yazın, en çok %d karakterle."
}
```

A message keeps its verbs (`%s`, `%d`, `%q`): the same ones, as many. When the language says them in another order,
number them, as `%[2]s … %[1]s`.

To start a catalog, or to add what the code writes since, to one:

```sh
go test ./internal/i18n -run TestCatalogs -args -catalog tr
```

It writes `tr.json` with every message: those it had keep their words, the new ones are empty, and those the code no
longer writes go. Fill in the empty ones: `go test ./internal/i18n` fails while one is empty.
