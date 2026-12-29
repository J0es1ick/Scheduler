package ispu

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"

	"github.com/PuerkitoBio/goquery"
)

type webFormsPage struct {
	doc  *goquery.Document
	form url.Values
}

type option struct {
	value    string
	label    string
	selected bool
}

func (a *Adapter) getPage(ctx context.Context) (*webFormsPage, error) {
	body, err := a.do(ctx, http.MethodGet, nil)
	if err != nil {
		return nil, err
	}
	return parseWebFormsPage(body)
}

func (a *Adapter) postSelection(ctx context.Context, base url.Values, eventTarget, field, value string) (*webFormsPage, error) {
	form := cloneValues(base)
	form.Set("__EVENTTARGET", eventTarget)
	form.Set("__EVENTARGUMENT", "")
	form.Set("__LASTFOCUS", "")
	form.Set(field, value)
	body, err := a.do(ctx, http.MethodPost, form)
	if err != nil {
		return nil, err
	}
	return parseWebFormsPage(body)
}

func parseWebFormsPage(body []byte) (*webFormsPage, error) {
	doc, err := goquery.NewDocumentFromReader(bytes.NewReader(body))
	if err != nil {
		return nil, fmt.Errorf("parse HTML: %w", err)
	}
	formSelection := doc.Find("form#form1").First()
	if formSelection.Length() == 0 {
		return nil, errors.New("ASP.NET form not found")
	}
	values := make(url.Values)
	formSelection.Find("input[name]").Each(func(_ int, input *goquery.Selection) {
		if _, disabled := input.Attr("disabled"); disabled {
			return
		}
		name, _ := input.Attr("name")
		typeName := strings.ToLower(strings.TrimSpace(attrOr(input, "type", "text")))
		if (typeName == "radio" || typeName == "checkbox") && !isSelected(input) {
			return
		}
		value := attrOr(input, "value", "")
		if value == "" && (typeName == "radio" || typeName == "checkbox") {
			value = "on"
		}
		values.Add(name, value)
	})
	formSelection.Find("select[name]").Each(func(_ int, selectNode *goquery.Selection) {
		if _, disabled := selectNode.Attr("disabled"); disabled {
			return
		}
		name, _ := selectNode.Attr("name")
		selected := selectNode.Find("option[selected]").First()
		if selected.Length() == 0 {
			selected = selectNode.Find("option").First()
		}
		if selected.Length() > 0 {
			values.Set(name, attrOr(selected, "value", strings.TrimSpace(selected.Text())))
		}
	})
	formSelection.Find("textarea[name]").Each(func(_ int, textarea *goquery.Selection) {
		name, _ := textarea.Attr("name")
		values.Set(name, textarea.Text())
	})
	for _, required := range []string{"__VIEWSTATE", "__VIEWSTATEGENERATOR", "__EVENTVALIDATION"} {
		if values.Get(required) == "" {
			return nil, fmt.Errorf("ASP.NET field %s not found", required)
		}
	}
	return &webFormsPage{doc: doc, form: values}, nil
}

func selectOptions(doc *goquery.Document, control string) []option {
	var result []option
	doc.Find("select").EachWithBreak(func(_ int, selection *goquery.Selection) bool {
		name, _ := selection.Attr("name")
		if name != control {
			return true
		}
		selection.Find("option").Each(func(_ int, item *goquery.Selection) {
			result = append(result, option{
				value:    attrOr(item, "value", strings.TrimSpace(item.Text())),
				label:    normalizeText(item.Text()),
				selected: isSelected(item),
			})
		})
		return false
	})
	return result
}

func radioOptions(doc *goquery.Document, control string) []option {
	var result []option
	doc.Find("input[type=radio]").Each(func(_ int, input *goquery.Selection) {
		name, _ := input.Attr("name")
		if name != control {
			return
		}
		id, _ := input.Attr("id")
		label := ""
		doc.Find("label").EachWithBreak(func(_ int, candidate *goquery.Selection) bool {
			forID, _ := candidate.Attr("for")
			if forID == id {
				label = normalizeText(candidate.Text())
				return false
			}
			return true
		})
		result = append(result, option{
			value:    attrOr(input, "value", ""),
			label:    label,
			selected: isSelected(input),
		})
	})
	return result
}

func cloneValues(values url.Values) url.Values {
	clone := make(url.Values, len(values))
	for key, entries := range values {
		clone[key] = append([]string(nil), entries...)
	}
	return clone
}

func attrOr(selection *goquery.Selection, name, fallback string) string {
	if value, ok := selection.Attr(name); ok {
		return value
	}
	return fallback
}

func isSelected(selection *goquery.Selection) bool {
	if _, ok := selection.Attr("selected"); ok {
		return true
	}
	_, ok := selection.Attr("checked")
	return ok
}
