package main

import (
	"os"
	"strings"
)

// One-off helper: inserts location/contacts/call-log blocks into the AI prompt
// in server/ai.go.
func main() {
	b, _ := os.ReadFile("server/ai.go")
	s := string(b)
	i := strings.Index(s, `prompt += "\nAnalise estes dados`)
	if i == -1 {
		panic("not found")
	}
	end := strings.Index(s[i:], "\n")
	if end == -1 {
		panic("end not found")
	}
	end += i

	newStr := `
		if req.Location != nil {
			locBytes, _ := json.MarshalIndent(req.Location, "", "  ")
			prompt += "\nGeolocalização do dispositivo:\n" + string(locBytes) + "\n"
		}
		if req.Contacts != nil {
			contactsBytes, _ := json.MarshalIndent(req.Contacts, "", "  ")
			if len(contactsBytes) > 4 {
				prompt += "\nContatos:\n" + string(contactsBytes) + "\n"
			}
		}
		if req.Calls != nil {
			callsBytes, _ := json.MarshalIndent(req.Calls, "", "  ")
			if len(callsBytes) > 4 {
				prompt += "\nRegistro de chamadas:\n" + string(callsBytes) + "\n"
			}
		}
`

	s = s[:i] + newStr + s[end:]
	os.WriteFile("server/ai.go", []byte(s), 0644)
}
