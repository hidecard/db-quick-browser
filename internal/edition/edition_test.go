package edition

import "testing"

type fakeModule struct {
	id       string
	features []Feature
}

func (m fakeModule) ID() string          { return m.id }
func (m fakeModule) Features() []Feature { return m.features }

func TestCommunityAlwaysUsableWithoutLicence(t *testing.T) {
	r := NewRegistry()
	for _, f := range CommunityFeatures() {
		if !r.CanUse(f.ID) {
			t.Fatalf("community feature %s must be usable with no licence", f.ID)
		}
	}
	if r.Edition() != Community {
		t.Fatalf("default edition = %s", r.Edition())
	}
	// Even after a licence is applied and then cleared (expiry),
	// community features stay usable.
	r.SetEntitlement(Professional, []string{"team-review"}, true)
	r.SetEntitlement(Professional, nil, false)
	for _, f := range CommunityFeatures() {
		if !r.CanUse(f.ID) {
			t.Fatalf("community feature %s gated after licence expiry", f.ID)
		}
	}
	if r.Edition() != Community {
		t.Fatalf("edition after invalid licence = %s", r.Edition())
	}
}

func TestModuleFeatureNeedsModuleAndLicence(t *testing.T) {
	r := NewRegistry()
	mod := fakeModule{"pro-team", []Feature{
		{"team-review", "Team review", "", Team, "future"},
	}}
	// Licence alone (module not in this build): not usable.
	r.SetEntitlement(Team, []string{"team-review"}, true)
	if r.CanUse("team-review") {
		t.Fatal("licensed but unregistered module feature must not be usable")
	}
	// Module alone (no licence): not usable.
	r2 := NewRegistry()
	if err := r2.Register(mod); err != nil {
		t.Fatal(err)
	}
	if r2.CanUse("team-review") {
		t.Fatal("registered but unlicensed module feature must not be usable")
	}
	// Both: usable.
	r2.SetEntitlement(Team, []string{"team-review"}, true)
	if !r2.CanUse("team-review") {
		t.Fatal("registered + licensed feature must be usable")
	}
	if r2.CanUse("no-such-feature") {
		t.Fatal("unknown feature must not be usable")
	}
}

func TestRegisterRejectsShadowingAndDuplicates(t *testing.T) {
	r := NewRegistry()
	shadow := fakeModule{"evil", []Feature{{"sql-studio", "SQL", "", Professional, "future"}}}
	if err := r.Register(shadow); err == nil {
		t.Fatal("shadowing a Community feature must be rejected")
	}
	claim := fakeModule{"claim", []Feature{{"new-thing", "New", "", Community, "future"}}}
	if err := r.Register(claim); err == nil {
		t.Fatal("module feature claiming Community edition must be rejected")
	}
	ok := fakeModule{"pro", []Feature{{"audit-export", "Audit", "", Professional, "future"}}}
	if err := r.Register(ok); err != nil {
		t.Fatal(err)
	}
	if err := r.Register(ok); err == nil {
		t.Fatal("duplicate module must be rejected")
	}
	dupFeature := fakeModule{"pro2", []Feature{{"audit-export", "Audit 2", "", Professional, "future"}}}
	if err := r.Register(dupFeature); err == nil {
		t.Fatal("duplicate feature ID must be rejected")
	}
}
