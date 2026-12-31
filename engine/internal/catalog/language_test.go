// Integration tests for the language of the catalog's answers (ADR 0021): what the client asks for in
// Accept-Language, and what comes back.

package catalog

import (
	"slices"
	"testing"

	"connectrpc.com/connect"

	"github.com/przemekulik/boldly/engine/internal/testdb"
	catalogv1 "github.com/przemekulik/boldly/gen/go/boldly/catalog/v1"
)

// Both calls answer in the language asked for, and say which one they chose.
func TestAnswersInTheLanguageAskedFor(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)

	// The two calls to try, each asked for the seed's first voyage. They return its name and the answer's language.
	calls := map[string]func(acceptLanguage string) (name, language string){
		"GetVoyage": func(acceptLanguage string) (string, string) {
			req := connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "00000003-0000-7000-8000-000000000001"})
			req.Header().Set("Accept-Language", acceptLanguage)
			res, err := svc.GetVoyage(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			return res.Msg.GetVoyage().GetName(), res.Header().Get("Content-Language")
		},
		"ListVoyages": func(acceptLanguage string) (string, string) {
			req := connect.NewRequest(&catalogv1.ListVoyagesRequest{PageSize: 1})
			req.Header().Set("Accept-Language", acceptLanguage)
			res, err := svc.ListVoyages(t.Context(), req)
			if err != nil {
				t.Fatal(err)
			}
			return res.Msg.GetVoyages()[0].GetName(), res.Header().Get("Content-Language")
		},
	}
	tests := []struct {
		name           string
		acceptLanguage string
		wantName       string
		wantLanguage   string
	}{
		{"asking for Polish gives Polish", "pl", "Weekend na bazarze Ostrani", "pl"},
		{"asking for an unknown language gives English", "de", "Ostrani Bazaar Weekender", "en"},
		{"asking for nothing gives English", "", "Ostrani Bazaar Weekender", "en"},
	}
	for callName, call := range calls {
		for _, tt := range tests {
			t.Run(callName+": "+tt.name, func(t *testing.T) {
				name, language := call(tt.acceptLanguage)
				if name != tt.wantName {
					t.Errorf("got name %q, want %q", name, tt.wantName)
				}
				if language != tt.wantLanguage {
					t.Errorf("got Content-Language %q, want %q", language, tt.wantLanguage)
				}
			})
		}
	}
}

// The names inside a voyage follow the language too, not only its own.
func TestNamesInsideAVoyageAreTranslated(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)
	req := connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "00000003-0000-7000-8000-000000000002"})
	req.Header().Set("Accept-Language", "pl")
	res, err := svc.GetVoyage(t.Context(), req)
	if err != nil {
		t.Fatal(err)
	}
	var classes, treks []string
	for _, c := range res.Msg.GetVoyage().GetStarship().GetCabinClasses() {
		classes = append(classes, c.GetName())
	}
	for _, p := range res.Msg.GetVoyage().GetItinerary() {
		for _, trek := range p.GetTreks() {
			treks = append(treks, trek.GetName())
		}
	}
	if want := []string{"Koja", "Kabina", "Apartament flagowy"}; !slices.Equal(classes, want) {
		t.Errorf("got cabin classes %q, want %q", classes, want)
	}
	want := []string{"Wyprawa do obserwatorium", "Spacer kosmiczny na rubieżach", "Wyprawa na bazar Ostrani"}
	if !slices.Equal(treks, want) {
		t.Errorf("got treks %q, want %q", treks, want)
	}
}

// All seven descriptions in a voyage follow the language: each one asked for in Polish differs from the English one.
func TestDescriptionsAreTranslated(t *testing.T) {
	svc, _ := newService(t, testdb.Seeded)
	descriptions := func(acceptLanguage string) map[string]string { // what is described → its description
		req := connect.NewRequest(&catalogv1.GetVoyageRequest{Id: "00000003-0000-7000-8000-000000000001"})
		req.Header().Set("Accept-Language", acceptLanguage)
		res, err := svc.GetVoyage(t.Context(), req)
		if err != nil {
			t.Fatal(err)
		}
		v := res.Msg.GetVoyage()
		stop := v.GetItinerary()[0] // Vega Prime, with the bazaar trek
		return map[string]string{
			"voyage":      v.GetDescription(),
			"starship":    v.GetStarship().GetDescription(),
			"cabin class": v.GetStarship().GetCabinClasses()[0].GetDescription(),
			"destination": stop.GetDestination().GetDescription(),
			"trek":        stop.GetTreks()[0].GetDescription(),
			"start":       v.GetDepartsFrom().GetDescription(),
			"end":         v.GetReturnsTo().GetDescription(),
		}
	}
	english, polish := descriptions("en"), descriptions("pl")
	for what := range english {
		if english[what] == "" || polish[what] == "" || english[what] == polish[what] {
			t.Errorf("%s: got English %q and Polish %q, want two different texts", what, english[what], polish[what])
		}
	}
}
