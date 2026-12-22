package tree

import (
	"os"
	"testing"
	"time"
)

func TestSaveAndTrashTemplate(t *testing.T) {
	root := t.TempDir()
	now := time.Date(2026, 9, 25, 10, 0, 0, 0, time.UTC)
	if err := Init(root, now); err != nil {
		t.Fatal(err)
	}
	bill := "# bills\ntype: bill\ndescription: Monthly bills\nkind: record\nfields:\n  - key: owner\n    required: true\n  - key: country\n    type: country\n    required: true\n"
	if _, err := testStoreAt(root).SaveTemplate("", []byte(bill), now); err != nil {
		t.Fatal(err)
	}
	if templates, err := testStoreAt(root).LoadTemplates(); err != nil || len(templates) != 2 || templates[0].Description != "Monthly bills" {
		t.Fatalf("description: %+v %v", templates, err)
	}
	if data, _ := os.ReadFile(testStoreAt(root).TemplatePath("bill")); string(data) != bill {
		t.Fatalf("written as typed: %q", data)
	}
	if _, err := testStoreAt(root).SaveTemplate("", []byte(bill), now); err == nil {
		t.Fatal("a second new bill was accepted")
	}
	if _, err := testStoreAt(root).SaveTemplate("", []byte("type: x\nkind: record\nfields: []\nbogus: 1\n"), now); err == nil {
		t.Fatal("an unknown key was accepted")
	}

	// In use: no rename, no change of kind, no trash.
	if err := testStoreAt(root).WriteItem(settled(Item{ID: "A", Type: "bill", Kind: KindRecord, Revisions: []Revision{{Digest: "d"}}})); err != nil {
		t.Fatal(err)
	}
	if _, err := testStoreAt(root).SaveTemplate("bill", []byte("type: invoice\nkind: record\nfields:\n  - key: owner\n    required: true\n  - key: country\n    type: country\n    required: true\n"), now); err == nil {
		t.Fatal("renamed a type in use")
	}
	if _, err := testStoreAt(root).SaveTemplate("bill", []byte("type: bill\nkind: document\nfields:\n  - key: owner\n    required: true\n  - key: country\n    type: country\n    required: true\n"), now); err == nil {
		t.Fatal("changed the kind of a type in use")
	}
	if _, err := testStoreAt(root).SaveTemplate("bill", []byte("type: bill\nkind: record\nfields:\n  - key: owner\n    required: true\n  - key: country\n    type: country\n    required: true\n  - key: amount\n"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := testStoreAt(root).TrashTemplate("bill", now); err == nil {
		t.Fatal("trashed a type in use")
	}

	// Unused: renamed, and the old file goes to the trash.
	if _, err := testStoreAt(root).SaveTemplate("id_card", []byte("type: card\nkind: document\nfields:\n  - key: owner\n    required: true\n  - key: country\n    type: country\n    required: true\n"), now); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(testStoreAt(root).TemplatePath("id_card")); !os.IsNotExist(err) {
		t.Fatal("the renamed Template's old file is still there")
	}
	to, err := testStoreAt(root).TrashTemplate("card", now)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(to); err != nil {
		t.Fatal(err)
	}
	templates, err := testStoreAt(root).LoadTemplates()
	if err != nil || len(templates) != 1 || templates[0].Type != "bill" {
		t.Fatalf("left: %v %+v", err, templates)
	}
}

func TestCountryField(t *testing.T) {
	tpl := Template{Type: "passport", Kind: KindDocument, Fields: []Field{
		{Key: "owner", Required: true, Distinguishing: true},
		{Key: "country", Type: FieldCountry, Format: "alpha3", Required: true, Distinguishing: true, Options: []string{"cn", "aus"}},
	}}
	if err := tpl.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, typed := range []string{"cn", "CHN", "china", "中国"} {
		got, err := CleanFields(tpl, map[string]string{"owner": "emma", "country": typed})
		if err != nil || got["country"] != "CHN" {
			t.Errorf("%q: %v %v", typed, got, err)
		}
	}
	for typed, want := range map[string]string{"aus": "AUS", "us": "USA"} {
		got, err := CleanFields(tpl, map[string]string{"owner": "emma", "country": typed})
		if err != nil || got["country"] != want {
			t.Errorf("manual country %q: %v %v", typed, got, err)
		}
	}
	if _, err := CleanFields(tpl, map[string]string{"owner": "emma", "country": "Atlantis"}); err == nil {
		t.Error("Atlantis was kept")
	}
	// A sidecar written before the field was a country still matches.
	if !SameDistinguishing(tpl, map[string]string{"owner": "emma", "country": "CN"}, map[string]string{"owner": "emma", "country": "中国"}) {
		t.Error("CN and 中国 are different documents")
	}
	bad := tpl
	bad.Fields = []Field{{Key: "country", Type: FieldCountry, Format: "iso"}}
	if bad.Validate() == nil {
		t.Error("format iso accepted")
	}
	bad.Fields = []Field{{Key: "owner", Format: "zh"}}
	if bad.Validate() == nil {
		t.Error("format on a text field accepted")
	}
}

func TestTemplateNamesAreZhOrEn(t *testing.T) {
	base := func(names map[string]string) Template {
		return Template{Type: "visa", Kind: KindRecord, Names: names, Fields: []Field{{Key: "owner", Required: true}, {Key: "country", Type: FieldCountry, Required: true}}}
	}
	if err := base(map[string]string{"zh": "签证", "en": "Visa"}).Validate(); err != nil {
		t.Fatal(err)
	}
	for _, bad := range []map[string]string{{"fr": "Visa"}, {"zh": " "}} {
		if base(bad).Validate() == nil {
			t.Errorf("%v accepted", bad)
		}
	}
}
