package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"testing"
	"time"

	"github.com/arrrrtur/migryonok/backend/internal/storage/db"
)

// TestMergeAttackDetails — PATCH полей влияния и ауры без базы.
func TestMergeAttackDetails(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	withAura := db.Attack{
		ID: 1, UserID: 2, StartedAt: now, Tz: "Asia/Bishkek", IntensityLog: []byte("[]"),
		Symptoms: []string{"aura"}, Impact: new("reduced"),
		AuraTypes: []string{"visual"}, AuraDuration: new("5to60m"), AuraTiming: new("before"),
	}

	tests := []struct {
		name     string
		body     string
		impact   *string
		types    []string
		duration *string
		timing   *string
	}{
		{"старый клиент не трогает новые поля", `{"intensity": 5}`,
			new("reduced"), []string{"visual"}, new("5to60m"), new("before")},
		{"null очищает влияние и длительность", `{"impact": null, "aura_duration": null}`,
			nil, []string{"visual"}, nil, new("before")},
		{"новые значения", `{"impact": "bedridden", "aura_types": ["visual", "speech"], "aura_timing": "during"}`,
			new("bedridden"), []string{"visual", "speech"}, new("5to60m"), new("during")},
		{"аура снята — подробности очищаются", `{"symptoms": ["nausea"], "aura_types": ["visual"]}`,
			new("reduced"), []string{}, nil, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var (
				in  attackInput
				raw map[string]json.RawMessage
			)

			if err := json.Unmarshal([]byte(tt.body), &in); err != nil {
				t.Fatal(err)
			}

			_ = json.Unmarshal([]byte(tt.body), &raw)

			p, err := mergeAttack(withAura, in, raw, now)
			if err != nil {
				t.Fatal(err)
			}

			if !eqPtr(p.Impact, tt.impact) || !slices.Equal(p.AuraTypes, tt.types) ||
				!eqPtr(p.AuraDuration, tt.duration) || !eqPtr(p.AuraTiming, tt.timing) {
				t.Fatalf("got impact %v types %v duration %v timing %v",
					deref(p.Impact), p.AuraTypes, deref(p.AuraDuration), deref(p.AuraTiming))
			}
		})
	}
}

func TestValidateAttackDetails(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	tests := []struct {
		body string
		ok   bool
	}{
		{`{"impact": "normal", "symptoms": ["vomiting", "worse_on_activity", "aura"], "aura_types": ["sensory"],
			"aura_duration": "lt5m", "aura_timing": "without"}`, true},
		{`{"impact": "sick"}`, false},
		{`{"aura_types": ["visual", "visual"]}`, false},
		{`{"aura_duration": "2h"}`, false},
		{`{"aura_timing": "after"}`, false},
		{`{"symptoms": ["dizziness"]}`, false},
		{`{"client_id": "8a3f2c1e-5b7d-4e9a-a1c2-3d4e5f6a7b8c"}`, true},
		{`{"client_id": ""}`, true},
		{`{"client_id": "draft-1"}`, false},
	}

	for _, tt := range tests {
		var in attackInput
		if err := json.Unmarshal([]byte(tt.body), &in); err != nil {
			t.Fatal(err)
		}

		if err := in.validate(now); (err == nil) != tt.ok {
			t.Errorf("%s: err %v, want ok=%v", tt.body, err, tt.ok)
		}
	}
}

// TestAttackDetailsAPI — новые поля проходят через базу.
func TestAttackDetailsAPI(t *testing.T) {
	now := time.Date(2026, 12, 3, 12, 0, 0, 0, time.UTC)
	c := newAPI(t, 910010, now)
	c.onboard()

	var a attackJSON

	c.do(http.MethodPost, "/attacks", map[string]any{
		"intensity": 7, "impact": "bedridden", "symptoms": []string{"vomiting", "worse_on_activity", "aura"},
		"aura_types": []string{"visual", "speech"}, "aura_duration": "gt60m", "aura_timing": "before",
	}, http.StatusCreated, &a)

	if deref(a.Impact) != "bedridden" || !slices.Equal(a.AuraTypes, []string{"visual", "speech"}) ||
		deref(a.AuraDuration) != "gt60m" || deref(a.AuraTiming) != "before" || len(a.Symptoms) != 3 {
		t.Fatalf("created: %+v", a)
	}

	// Подробности без ауры не сохраняются.
	var plain attackJSON

	c.do(http.MethodPost, "/attacks", map[string]any{
		"intensity": 4, "aura_types": []string{"visual"}, "aura_duration": "lt5m",
	}, http.StatusCreated, &plain)

	if plain.Impact != nil || len(plain.AuraTypes) != 0 || plain.AuraDuration != nil || plain.AuraTypes == nil {
		t.Fatalf("plain: %+v", plain)
	}

	c.do(http.MethodPatch, "/attacks/"+itoa(a.ID), map[string]any{"symptoms": []string{"nausea"}}, http.StatusOK, &a)

	if deref(a.Impact) != "bedridden" || len(a.AuraTypes) != 0 || a.AuraDuration != nil || a.AuraTiming != nil {
		t.Fatalf("aura removed: %+v", a)
	}
}

func eqPtr[T comparable](a, b *T) bool {
	return a == nil && b == nil || a != nil && b != nil && *a == *b
}

func deref(p *string) string {
	if p == nil {
		return "<nil>"
	}

	return *p
}
