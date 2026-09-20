# Patches

A patch applies small, hand-maintained edits to a core template after it's
fetched from upstream, so a customization survives re-vendoring instead of
being silently overwritten by the next `make vendor` run.

Each patch lives at `<name>.json`, where `<name>` is the template's base
name — the same name it lands under in `templates/data/` (e.g. `Go.json`
patches `Go`, whose upstream path also happens to be `Go`; `macOS.json`
would patch whichever core path's base name is `macOS`, i.e.
`Global/macOS`). A template with no patch file is embedded unchanged.

A patch file is a JSON array of edits:

```json
[
  {
    "old": "exact text to find\n",
    "new": "text to replace it with\n"
  }
]
```

`old` must appear in the fetched content **exactly once**. If upstream has
changed so it no longer matches, or now matches more than once, `make
vendor` fails rather than applying the edit somewhere unintended or silently
dropping it — update the patch to match the new upstream text.

Edits within one file are applied in order, each against the result of the
one before it.
