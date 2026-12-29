package dialogue

import "fmt"

type Prompt struct {
	Text    string
	Choices []string
}

func promptText(text string) Prompt { return Prompt{Text: text} }

func Numbered(text string, options []string) Prompt {
	for i, v := range options {
		text += fmt.Sprintf("\n%d. %s", i+1, v)
	}
	return Prompt{Text: text, Choices: options}
}
