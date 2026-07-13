package telegram

import (
	"testing"

	"stepan/internal/domain"
)

func TestParseMessage(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name        string
		text        string
		username    string
		wantCommand string
		wantArgs    string
		wantOK      bool
	}{
		{"command", "/add Сок", "stepan_bot", "add", "Сок", true},
		{"group command", "/list@stepan_bot", "stepan_bot", "list", "", true},
		{"other bot", "/list@other_bot", "stepan_bot", "", "", false},
		{"mention", "@stepan_bot Сок", "stepan_bot", "add", "Сок", true},
		{"mention in sentence", "Степан, @STEPAN_BOT купить воду", "stepan_bot", "add", "Степан, купить воду", true},
		{"ordinary message", "Купить воду", "stepan_bot", "", "", false},
		{"empty", "  ", "stepan_bot", "", "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			command, args, ok := parseMessage(tt.text, tt.username)
			if command != tt.wantCommand || args != tt.wantArgs || ok != tt.wantOK {
				t.Fatalf("got (%q, %q, %v), want (%q, %q, %v)", command, args, ok, tt.wantCommand, tt.wantArgs, tt.wantOK)
			}
		})
	}
}

func TestParseAddArgs(t *testing.T) {
	t.Parallel()
	text, category, err := parseAddArgs("Документы | Загранпаспорт")
	if err != nil {
		t.Fatal(err)
	}
	if text != "Загранпаспорт" || category == nil || *category != domain.CategoryDocuments {
		t.Fatalf("got text=%q category=%v", text, category)
	}
}
