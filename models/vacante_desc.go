package models

import (
	"html/template"
	"strings"

	"golang.org/x/net/html"
)

// DESCRIPCIÓN CON FORMATO de las vacantes (editor de texto del admin).
// Solo se guardan negritas, cursivas, subrayado, listas y párrafos; todo
// lo demás (estilos, enlaces, scripts, imágenes…) se quita y se queda el
// texto.

var descTags = map[string]string{
	"p": "p", "div": "p", "br": "br",
	"b": "b", "strong": "b",
	"i": "i", "em": "i",
	"u":  "u",
	"ul": "ul", "ol": "ol", "li": "li",
}

// LimpiarDescHTML deja solo las etiquetas permitidas, sin atributos.
func LimpiarDescHTML(in string) string {
	in = strings.TrimSpace(in)
	if in == "" || len(in) > 60000 {
		return ""
	}
	z := html.NewTokenizer(strings.NewReader(in))
	var b strings.Builder
	open := []string{}
	skip := 0 // dentro de <script>, <style>…
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		tok := z.Token()
		switch tt {
		case html.TextToken:
			if skip == 0 {
				b.WriteString(html.EscapeString(strings.ReplaceAll(tok.Data, "\u00a0", " ")))
			}
		case html.StartTagToken, html.SelfClosingTagToken:
			name := strings.ToLower(tok.Data)
			if name == "script" || name == "style" || name == "template" || name == "iframe" {
				if tt == html.StartTagToken {
					skip++
				}
				continue
			}
			if skip > 0 {
				continue
			}
			t, ok := descTags[name]
			if !ok {
				continue
			}
			if t == "br" {
				b.WriteString("<br>")
				continue
			}
			if tt == html.SelfClosingTagToken {
				continue
			}
			// Un bloque (párrafo o lista) no va dentro de un párrafo:
			// se cierra el párrafo abierto antes de empezar el otro.
			if t == "p" || t == "ul" || t == "ol" {
				for i := len(open) - 1; i >= 0; i-- {
					if open[i] == "p" {
						for j := len(open) - 1; j >= i; j-- {
							b.WriteString("</" + open[j] + ">")
						}
						open = open[:i]
						break
					}
				}
			}
			b.WriteString("<" + t + ">")
			open = append(open, t)
		case html.EndTagToken:
			name := strings.ToLower(tok.Data)
			if name == "script" || name == "style" || name == "template" || name == "iframe" {
				if skip > 0 {
					skip--
				}
				continue
			}
			if skip > 0 {
				continue
			}
			t, ok := descTags[name]
			if !ok || t == "br" {
				continue
			}
			// Cierra hasta la etiqueta que corresponde (HTML mal anidado).
			for i := len(open) - 1; i >= 0; i-- {
				if open[i] == t {
					for j := len(open) - 1; j >= i; j-- {
						b.WriteString("</" + open[j] + ">")
					}
					open = open[:i]
					break
				}
			}
		}
	}
	for j := len(open) - 1; j >= 0; j-- {
		b.WriteString("</" + open[j] + ">")
	}
	out := strings.TrimSpace(b.String())
	// Sin párrafos vacíos ni <br> sobrantes al final.
	for _, e := range []string{"<p></p>", "<p><br></p>", "<li></li>", "<b></b>", "<i></i>", "<u></u>"} {
		out = strings.ReplaceAll(out, e, "")
	}
	out = strings.TrimSpace(out)
	if strings.TrimSpace(DescTextoPlano(out)) == "" {
		return ""
	}
	return out
}

// DescTextoPlano: el texto de la descripción, con "- " en cada punto de
// lista (búsqueda, respaldo y vacantes sin formato).
func DescTextoPlano(h string) string {
	z := html.NewTokenizer(strings.NewReader(h))
	var b strings.Builder
	listas := []string{}
	nums := []int{}
	nl := func() {
		s := b.String()
		if s != "" && !strings.HasSuffix(s, "\n") {
			b.WriteString("\n")
		}
	}
	for {
		tt := z.Next()
		if tt == html.ErrorToken {
			break
		}
		tok := z.Token()
		name := strings.ToLower(tok.Data)
		switch tt {
		case html.TextToken:
			b.WriteString(strings.ReplaceAll(tok.Data, " ", " "))
		case html.StartTagToken, html.SelfClosingTagToken:
			switch name {
			case "br":
				b.WriteString("\n")
			case "p", "div":
				nl()
			case "ul", "ol":
				nl()
				listas = append(listas, name)
				nums = append(nums, 0)
			case "li":
				nl()
				if n := len(listas); n > 0 && listas[n-1] == "ol" {
					nums[n-1]++
					b.WriteString(itoa64(int64(nums[n-1])) + ". ")
				} else {
					b.WriteString("- ")
				}
			}
		case html.EndTagToken:
			switch name {
			case "p", "div":
				b.WriteString("\n")
			case "ul", "ol":
				if n := len(listas); n > 0 {
					listas, nums = listas[:n-1], nums[:n-1]
				}
				b.WriteString("\n")
			}
		}
	}
	// Quita renglones vacíos repetidos.
	lines := strings.Split(b.String(), "\n")
	out := []string{}
	blank := false
	for _, l := range lines {
		l = strings.TrimRight(l, " \t")
		if strings.TrimSpace(l) == "" {
			if !blank && len(out) > 0 {
				out = append(out, "")
			}
			blank = true
			continue
		}
		blank = false
		out = append(out, l)
	}
	return strings.TrimSpace(strings.Join(out, "\n"))
}

// DescripcionRica: la descripción con formato lista para la página pública
// (se vuelve a limpiar al mostrarla, por si acaso).
func (v Vacante) DescripcionRica() template.HTML {
	return template.HTML(LimpiarDescHTML(v.DescHTML))
}
