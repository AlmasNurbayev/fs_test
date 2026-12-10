package service

import (
	"errors"
	"strings"
	"testing"

	"github.com/AlmasNurbayev/fs_test/internal/apierr"
)

func TestValidateOrganizer(t *testing.T) {
	name, req, err := validateOrganizer("  ТОО «Әлем» ", " БИН 1\r\nАлматы \n")
	if err != nil || name != "ТОО «Әлем»" || req != "БИН 1\nАлматы" {
		t.Fatalf("нормализация: %q %q %v", name, req, err)
	}
	if _, _, err := validateOrganizer("", ""); err != nil {
		t.Errorf("пустые значения допустимы: %v", err)
	}
	cases := map[string][2]string{
		"name":       {"a\nb", ""},
		"requisites": {"", strings.Repeat("x\n", organizerLinesMax) + "x"},
	}
	cases["name long"] = [2]string{strings.Repeat("я", organizerNameMax+1), ""}
	cases["requisites long"] = [2]string{"", strings.Repeat("я", organizerRequisitesMax+1)}
	for label, in := range cases {
		_, _, err := validateOrganizer(in[0], in[1])
		var e *apierr.Error
		if !errors.As(err, &e) || e.Code != "validation_failed" {
			t.Errorf("%s: %v", label, err)
		}
	}
	// Ровно на пределе — допустимо.
	if _, _, err := validateOrganizer(strings.Repeat("я", organizerNameMax), strings.Repeat("x\n", organizerLinesMax-1)+"x"); err != nil {
		t.Errorf("на пределе: %v", err)
	}
}
