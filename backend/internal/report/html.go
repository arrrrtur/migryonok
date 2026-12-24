package report

import (
	"bytes"
	"fmt"
	"html/template"
	"time"
)

// Page — данные страницы врача: отчёт и служебные подписи.
type Page struct {
	Data
	// PDFHref — ссылка «Скачать PDF» (относительная).
	PDFHref string
	// ExpiresAt — до какого момента действует ссылка, в зоне пользователя.
	ExpiresAt time.Time
}

// HTML — страница отчёта для врача: те же блоки, что в PDF, без скриптов.
func HTML(p Page) ([]byte, error) {
	var buf bytes.Buffer

	titles := make([]string, len(cols))
	for i, c := range cols {
		titles[i] = c.title
	}

	var sections []Section
	if !p.Prep.Empty() {
		sections = append(sections, prepSection(p.Prep))
	}

	if s := triggersSection(p.Report); len(s.Lines) > 0 {
		sections = append(sections, s)
	}

	err := pageTpl.Execute(&buf, map[string]any{
		"P":        p,
		"Fill":     FillLine(p.Report),
		"Numbers":  Numbers(p.Report),
		"Strip":    stripRows(p.Report),
		"MedTitle": medsTitle,
		"MedHead":  MedHead,
		"Meds":     MedRows(p.Report),
		"Made":     ruDate(p.Generated),
		"Expires":  ruDate(p.ExpiresAt) + ", " + p.ExpiresAt.Format("15:04"),
		"Sections": sections,
		"Cols":     titles,
		"Note":     Disclaimer,
	})
	if err != nil {
		return nil, fmt.Errorf("report html: %w", err)
	}

	return buf.Bytes(), nil
}

// InvalidHTML — одинаковая страница для отозванной, просроченной и несуществующей ссылки.
func InvalidHTML() []byte { return []byte(invalidPage) }

var css = `
:root{color-scheme:light dark;--bg:#fff;--fg:#1c1c1e;--hint:#6d6d72;--line:#d9d9de;--head:#eeecf6}
@media (prefers-color-scheme:dark){:root{--bg:#18181b;--fg:#f2f2f5;--hint:#a1a1aa;--line:#3f3f46;--head:#2a2838}}
*{box-sizing:border-box}
body{margin:0;background:var(--bg);color:var(--fg);font:16px/1.45 -apple-system,system-ui,"Segoe UI",Roboto,sans-serif}
main{max-width:960px;margin:0 auto;padding:20px 16px 40px}
h1{font-size:24px;margin:0 0 8px}h2{font-size:18px;margin:24px 0 6px}
p{margin:2px 0}section p{white-space:pre-wrap}.hint{color:var(--hint);font-size:14px}.ind{padding-left:16px;color:var(--hint)}
ul{margin:4px 0;padding-left:22px}
.pdf{display:inline-block;margin:12px 0 4px;padding:10px 16px;border:1px solid var(--line);border-radius:10px;color:inherit;text-decoration:none}
.tbl{overflow-x:auto;margin-top:6px}
table{border-collapse:collapse;width:100%;min-width:720px;font-size:14px}
th,td{border:1px solid var(--line);padding:6px 8px;text-align:left;vertical-align:top}
th{background:var(--head)}
footer{margin-top:28px}
table.meds{min-width:480px}
.nums{display:grid;grid-template-columns:repeat(auto-fit,minmax(150px,1fr));gap:12px;margin:14px 0 4px}
.nums b{display:block;font-size:28px;line-height:1.15}
.strip{display:inline-block;min-width:100%}
.sr{display:flex;gap:2px;align-items:center;margin:3px 0;font-size:13px;white-space:nowrap}
.sr span{flex:0 0 78px}.sr em{font-style:normal;margin-left:8px}
.sr i{flex:0 0 20px;height:22px;border-radius:4px;font:600 12px/22px inherit;font-style:normal;text-align:center}
.sr .no{border:1px dashed var(--hint)}.sr .free{background:#b5dc9f}
` + painCSS() + `
`

var pageTpl = template.Must(template.New("page").Parse(`<!doctype html>
<html lang="ru"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex,nofollow">
<meta name="referrer" content="no-referrer">
<title>Дневник головной боли</title>
<style>` + css + `</style></head>
<body><main>
<h1>Дневник головной боли</h1>
<p>Пациент: {{if .P.Name}}{{.P.Name}}{{else}}—{{end}}</p>
<p>Период: {{.P.Period}}. {{.Fill}}</p>
<p class="hint">Составлен: {{.Made}}. Ссылка действует до {{.Expires}}, только просмотр.</p>
<a class="pdf" href="{{.P.PDFHref}}" download>Скачать PDF</a>
<div class="nums">{{range .Numbers}}<div><b>{{.Value}}</b>{{.Label}}{{if .Note}}<br><span class="hint">{{.Note}}</span>{{end}}</div>{{end}}</div>
<section><h2>Дни по месяцам</h2>
<div class="tbl"><div class="strip">{{range .Strip}}<div class="sr"><span>{{.Label}}</span>{{range .Cells}}<i class="{{.Class}}"{{if .Title}} title="{{.Title}}"{{end}}>{{.Text}}</i>{{end}}<em>{{.Totals}}</em></div>{{end}}</div></div>
<p class="hint">Цифра: сила боли, темнее значит сильнее. Зелёный: без боли. Пунктир: нет записи.</p></section>
{{if .Meds}}<section><h2>{{.MedTitle}}</h2><div class="tbl"><table class="meds"><thead><tr>{{range .MedHead}}<th>{{.}}</th>{{end}}</tr></thead><tbody>
{{range .Meds}}<tr>{{range .}}<td>{{.}}</td>{{end}}</tr>
{{end}}</tbody></table></div></section>
{{end}}{{range .Sections}}<section><h2>{{.Title}}</h2>
{{range .Lines}}<p>{{.}}</p>
{{end}}{{if .Bullets}}<ul>{{range .Bullets}}<li>{{.}}</li>{{end}}</ul>{{end}}
{{if .Note}}<p class="hint">{{.Note}}</p>{{end}}</section>
{{end}}<section><h2>Приступы</h2>
{{if .P.Attacks}}<div class="tbl"><table><thead><tr>{{range .Cols}}<th>{{.}}</th>{{end}}</tr></thead><tbody>
{{range .P.Attacks}}<tr><td>{{.Date}}</td><td>{{.Start}}</td><td>{{.Duration}}</td><td>{{.Intensity}}</td><td>{{.Zones}}</td><td>{{.Character}}</td><td>{{.Triggers}}</td><td>{{.Meds}}</td></tr>
{{end}}</tbody></table></div>{{else}}<p>За период записей нет.</p>{{end}}
</section>
<footer class="hint">{{.Note}}</footer>
</main></body></html>
`))

var invalidPage = `<!doctype html>
<html lang="ru"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<meta name="robots" content="noindex,nofollow">
<title>Ссылка недействительна</title>
<style>` + css + `</style></head>
<body><main>
<h1>Ссылка недействительна</h1>
<p class="hint">Срок ссылки истёк, или пациент её отозвал. Попросите прислать новую ссылку или PDF-отчёт.</p>
</main></body></html>
`
