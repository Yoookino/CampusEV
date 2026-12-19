package admin

import "html/template"

func h(s string) template.HTML {
	return template.HTML(htmlCell(s))
}
