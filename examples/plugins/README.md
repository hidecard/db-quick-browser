# Sample plugins

Declarative JSON manifests for DB Quick-Browser — no code, see
[docs/PLUGINS.md](../../docs/PLUGINS.md) for the format and the
security boundary. Install one from Settings → Plugins → *Install
from folder or .zip*, pointing at the sample folder (or zip the
folder first).

| Folder | Type | Adds |
| --- | --- | --- |
| `xml-exporter/` | exporter | XML export: one `<row>` per record, one `<field>` per column |
| `markdown-exporter/` | exporter | GitHub-flavoured Markdown table export |
| `thai-faker/` | faker | Thai locale `th-TH` for the fake-data generator |
| `midnight-teal-theme/` | theme | Deep-teal dark theme (Settings → Theme) |

Copy a folder and edit `manifest.json` to make your own: change
`id` (the folder name must match it), `name`, `author`, and the
type-specific object.
