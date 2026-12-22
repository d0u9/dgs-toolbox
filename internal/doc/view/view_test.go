package view

import (
	"reflect"
	"slices"
	"testing"
	"time"

	"dgs-toolbox/internal/doc/tree"
	"dgs-toolbox/internal/doc/tree/treetest"
)

func item(id, typ string, fields map[string]string, digests ...string) tree.Item {
	it := tree.Item{ID: id, Type: typ, Kind: tree.KindDocument, Fields: fields}
	for _, d := range digests {
		it.Revisions = append(it.Revisions, tree.Revision{Digest: d})
	}
	return treetest.Item(it)
}

func TestParse(t *testing.T) {
	for _, bad := range []string{"", "/a", "a//b", "a/", "../a", "a/./b", "{a", "a}", "{A}", `a\b`, "{}", "{#}", "{#}.{ext}", "{#}-{#}{name}",
		"{#order}-{name}", "{#}-{name}{/#}", "{name#}", "{name}#", "{country:iso}", "{country:}", "{type:alpha3}", "{type:fr}",
		"{name|}", "{|type}", "{name|type:fr}", "{date:weekday}", "[-]", "a[-[{x}]]", "a[{x}", "a{x}]", "[{#}-{x}]",
		"[/{degree}]/x", "a[/{degree}]b", "a[/{degree}/]", "a[{degree}/]", "a[/{degree}][/{level}]",
		"r[/bill//{service}]/x", "r[/../{service}]/x", "r[-a/{service}]/x", "r[/{#}-a/{service}]/x"} {
		if _, err := Parse(bad); err == nil {
			t.Errorf("%q parsed", bad)
		}
	}
}

func TestClean(t *testing.T) {
	cases := map[string]string{
		"emma":   "emma",
		"a/b":    "a_b",
		`c:\d`:   "c__d",
		"..":     "_",
		" .x. ":  "x",
		"a\tb":   "a_b",
		"what?*": "what__",
		"中国":     "中国",
	}
	for in, want := range cases {
		if got := Clean(in); got != want {
			t.Errorf("Clean(%q) = %q, want %q", in, got, want)
		}
	}
}

// Each key, group and format is written as the layout says, or the Item
// lacks the keys named.
func TestName(t *testing.T) {
	types := TypesOf([]tree.Template{
		{Type: "driver_licence", Names: map[string]string{"zh": "驾驶证", "en": "Driver licence"}},
		{Type: "bill", Fields: []tree.Field{{Key: "category", Type: tree.FieldSelect, Options: []string{"房租", "电", "水"},
			Names: map[string]map[string]string{"en": {"房租": "rent", "电": "power"}}}}},
	})
	for _, c := range []struct {
		typ    string
		fields map[string]string
		layout string
		want   string
		lacks  []string
	}{
		{"passport", map[string]string{"owner": "alex"}, "{owner}-{type}[-{number}].{ext}", "alex-passport.pdf", nil},
		{"passport", map[string]string{"owner": "alex"}, "{owner}-{name}.{ext}", "", []string{"name"}},
		{"passport", map[string]string{"owner": "a/b"}, "{owner}.{ext}", "a_b.pdf", nil},
		{"id_card", map[string]string{"owner": "emma", "country": "中国"}, "{country:alpha3}/{owner}-{country:en}.{ext}", "CHN/emma-China.pdf", nil},
		{"id_card", map[string]string{"country": "Atlantis"}, "{country:alpha3}.{ext}", "Atlantis.pdf", nil},
		{"driver_licence", nil, "{type:zh}/{type:en}-{type}.{ext}", "驾驶证/Driver licence-driver_licence.pdf", nil},
		{"visa", nil, "{type:zh}.{ext}", "", []string{"type:zh"}},
		{"driver_licence", nil, "{name|type:zh}.{ext}", "驾驶证.pdf", nil},
		{"id_card", map[string]string{"name": "户口首页"}, "{name|type:zh}.{ext}", "户口首页.pdf", nil},
		{"visa", nil, "{name|type:zh}.{ext}", "", []string{"name"}},
		{"bill", map[string]string{"category": "房租"}, "{category:en}.{ext}", "rent.pdf", nil},
		{"bill", map[string]string{"category": "电, 水"}, "{category:en}.{ext}", "power, 水.pdf", nil},
		{"diploma", map[string]string{"degree": "本科"}, "{type}[-{degree}][ ({country:alpha2})].{ext}", "diploma-本科.pdf", nil},
		{"diploma", map[string]string{"degree": "本科"}, "licence[/{degree}]/{type}.{ext}", "licence/本科/diploma.pdf", nil},
		{"id_card", nil, "licence[/{degree}]/{type}.{ext}", "licence/id_card.pdf", nil},
		{"diploma", map[string]string{"degree": "本科"}, "{type}[ {degree}-{level}].{ext}", "diploma.pdf", nil},
		{"id_card", nil, "[{degree}]/{type}.{ext}", "", []string{"degree"}},
		{"bill", map[string]string{"service": "水"}, "r[/bill/{service}]/{type}.{ext}", "r/bill/水/bill.pdf", nil},
		{"bill", map[string]string{"date": "2026-09-25"}, "{year}/{month}/{date}.{ext}", "2026/09/2026-09-25.pdf", nil},
		{"bill", map[string]string{"date": "2026-01-01/2026-03-31"}, "{date.end}/{date}/{date:compact}.{ext}", "2026-03-31/2026-01-01-2026-03-31/20260101-20260331.pdf", nil},
		{"bill", map[string]string{"date": "/2019-01-20"}, "{date:compact}-{date}-{year}.{ext}", "20190120-2019-01-20-2019.pdf", nil},
		{"bill", map[string]string{"date": "2010-08-03"}, "{date:fy}.{ext}", "FY2011.pdf", nil},
		{"bill", map[string]string{"date": "/2010-08-03"}, "{date:fy}.{ext}", "FY2011.pdf", nil},
		{"bill", map[string]string{"date": "2010-08-03/"}, "{date:fy}.{ext}", "FY2011.pdf", nil},
		{"bill", map[string]string{"date": "2010-08-03"}, "{date:yyyy}-{date:yyyymm}.{ext}", "2010-201008.pdf", nil},
		{"bill", map[string]string{"date": "2010-08-03/2011-09-04"}, "{date:yyyy}-{date:yyyymm}.{ext}", "2010-2011-201008-201109.pdf", nil},
	} {
		got, lacking, err := Name(c.layout, item("A", c.typ, c.fields, "d"), 1, types)
		if err != nil || !slices.Equal(lacking, c.lacks) || len(c.lacks) == 0 && got != c.want {
			t.Errorf("%s %v by %s: got %q lacking %v %v, want %q lacking %v", c.typ, c.fields, c.layout, got, lacking, err, c.want, c.lacks)
		}
	}
	if _, _, err := Name("{#}-{owner}.{ext}", item("A", "id_card", nil, "d"), 1, types); err == nil {
		t.Fatal("{#} accepted")
	}
}

// A linked Item lends its keys, at the revision the link names.
func TestBuildNamedFollowsLinks(t *testing.T) {
	const (
		bachelor = "01K00000000000000000000001"
		english  = "01K00000000000000000000003"
		lost     = "01K00000000000000000000004"
	)
	items := []tree.Item{
		item(bachelor, "diploma", map[string]string{"level": "本科", "name": "学位证书"}, "d1", "d2"),
		item(english, "translation", map[string]string{"language": "en", "original": bachelor + "@d1"}, "d4"),
		item(lost, "translation", map[string]string{"language": "fr"}, "d5"),
	}
	types := TypesOf([]tree.Template{{Type: "diploma", Names: map[string]string{"zh": "文凭"}}})
	plan, err := BuildNamed("{level|original.level}[/{language}]/{name|original.type:zh}.{ext}", items, types)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := paths(plan), []string{"本科/en/文凭.pdf", "本科/学位证书.pdf"}; !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
	if len(plan.Missing) != 1 || plan.Missing[0].Item != lost || !slices.Equal(plan.Missing[0].Fields, []string{"level", "name"}) {
		t.Fatalf("missing %+v", plan.Missing)
	}
}

func TestBuildNamedTakesHeadAndNumbersOnePath(t *testing.T) {
	plan, err := BuildNamed("{owner}/{type}.{ext}", []tree.Item{
		item("B", "bill", map[string]string{"owner": "Emma"}, "d2"),
		item("A", "bill", map[string]string{"owner": "emma"}, "d0", "d1"),
		item("C", "bill", map[string]string{"owner": "emma"}, "d3"),
	}, Types{})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, f := range plan.Files {
		got = append(got, f.Item+":"+f.Digest+":"+f.Path)
	}
	want := []string{"B:d2:Emma/bill_01.pdf", "A:d1:emma/bill.pdf", "C:d3:emma/bill_02.pdf"}
	if !plan.Complete() || !slices.Equal(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}

func TestFieldsFor(t *testing.T) {
	got := FieldsFor([]string{"year", "owner", "month", "date"})
	if !reflect.DeepEqual(got, []string{DateField, "owner"}) {
		t.Fatalf("FieldsFor = %v", got)
	}
}

func TestCombineFindsClashesAcrossPlans(t *testing.T) {
	file := func(path, item string) Plan { return Plan{Files: []File{{Path: path, Item: item}}} }
	c := Combine(map[string]Plan{"01-ids": file("emma/card.pdf", "A"), "02-bills": file("Emma/card.pdf", "B")})
	if c.Complete() || len(c.Clashes) != 1 || len(c.Files) != 0 || c.Clashes[0].Files[0].View != "01-ids" || c.Clashes[0].Files[1].View != "02-bills" {
		t.Fatalf("combined %+v", c)
	}
	c = Combine(map[string]Plan{"01-ids": file("emma/card.pdf", "A"), "02-bills": file("emma/bill.pdf", "B")})
	if !c.Complete() || len(c.Files) != 2 || c.Files[0].View != "02-bills" {
		t.Fatalf("combined %+v", c)
	}
}

func TestAFileWhereAFolderIsWantedClashes(t *testing.T) {
	files, clashes := separate([]File{{Path: "emma/x", Item: "A"}, {Path: "Emma/x/y.pdf", Item: "B"}, {Path: "tom.pdf", Item: "C"}})
	if len(files) != 1 || files[0].Path != "tom.pdf" || len(clashes) != 1 || len(clashes[0].Files) != 2 {
		t.Fatalf("files %v clashes %v", files, clashes)
	}
}

// taken is the Items one folder with the condition takes.
func taken(t *testing.T, condition string, types Types, items ...tree.Item) []string {
	t.Helper()
	all := Values{}
	for _, i := range items {
		all = append(all, i.Type)
	}
	plan, err := Build(View{Name: "v", Folders: []Folder{{Name: "x", Take: all, If: condition, File: "{id}"}}}, items, types, time.Unix(0, 0))
	if err != nil {
		t.Fatalf("%s: %v", condition, err)
	}
	var out []string
	for _, f := range plan.Files {
		out = append(out, f.Item)
	}
	slices.Sort(out)
	return out
}

func TestConditions(t *testing.T) {
	a := item("A", "diploma", map[string]string{"owner": "Alex", "country": "中国", "name": "Bachelor Diploma"}, "d1")
	b := item("B", "diploma", map[string]string{"owner": "emma", "name": "毕业证书英文版"}, "d2", "d3")
	b.Tags, b.Retired = []string{"Translation-en"}, true
	b.Revisions[1].Tags = []string{"copy"}
	c := item("C", "bill", map[string]string{"owner": "tom", "name": "学位证书"}, "d4")
	c.SupersededBy = "D"
	for condition, want := range map[string][]string{
		"type == bill":                                {"C"},
		"country == CN":                               {"A"},
		"country == China && owner == alex":           {"A"},
		"country == AU":                               nil,
		"tags in [copy, other]":                       {"B"},
		"tags ~ translation":                          {"B"},
		"name ~ DIPLOMA || name ~ 证书":                 {"A", "B", "C"},
		"!(name ~ 英文 || tags ~ copy)":                 {"A", "C"},
		"name == 学位证书 && name ~ 英文":                   nil,
		"status == retired":                           {"B", "C"},
		"!status == superseded && has(name)":          {"A", "B"},
		"id != A && !tags in [copy] && name != other": {"C"},
	} {
		if got := taken(t, condition, Types{}, a, b, c); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", condition, got, want)
		}
	}
	for _, bad := range []string{"name has", "status is"} {
		if err := (View{Name: "x", Folders: []Folder{{Name: "x", If: bad}}}).Validate(); err == nil {
			t.Errorf("%q accepted", bad)
		}
	}
}

// A condition matches the group a value is in, and any value of a field
// that holds several.
func TestConditionsReadTheTemplate(t *testing.T) {
	types := TypesOf([]tree.Template{
		{Type: "bill", Fields: []tree.Field{
			{Key: "category", Type: "select", Values: tree.ValueGroups{{Name: "utility", Values: []string{"water", "power"}}, {Name: "rental", Values: []string{"rent"}}}},
			{Key: "service", Type: "text", Multiple: true},
		}},
		{Type: "payment", Fields: []tree.Field{{Key: "category", Type: "select"}, {Key: "service", Type: "text"}}},
	})
	items := []tree.Item{
		item("A", "bill", map[string]string{"category": "water", "service": "hot, cold"}, "d1"),
		item("B", "bill", map[string]string{"category": "rent", "service": "cold"}, "d2"),
		item("C", "payment", map[string]string{"category": "water", "service": "hot, cold"}, "d3"),
	}
	for condition, want := range map[string][]string{
		"category == utility": {"A"},
		"category != utility": {"B", "C"},
		"category == water":   {"A", "C"},
		"service == hot":      {"A"},
		"service == cold":     {"A", "B"},
	} {
		if got := taken(t, condition, types, items...); !slices.Equal(got, want) {
			t.Errorf("%s: got %v, want %v", condition, got, want)
		}
	}
}

func TestSelectionTakesRevisionsNotCorrections(t *testing.T) {
	card := treetest.Item(tree.Item{ID: "A", Type: "rego", Kind: tree.KindDocument, Revisions: []tree.Revision{
		{ID: "a", Paper: "a", Digest: "d1", Fields: map[string]string{"date": "2024-03-15"}},
		{ID: "b", Paper: "a", Digest: "d1", Fields: map[string]string{"date": "2024-03-16"}},
		{ID: "c", Paper: "c", Digest: "d2", Fields: map[string]string{"date": "2025-03-15"}},
	}, Head: "c"})
	for selection, want := range map[Selection][]string{
		Head: {"x/2-2025-03-15.pdf"},
		All:  {"x/1-2024-03-16.pdf", "x/2-2025-03-15.pdf"},
	} {
		plan, err := Build(View{Name: "v", Folders: []Folder{{Name: "x", Take: Values{"rego"}, File: "{revision}-{date}", Defaults: Defaults{Revision: selection}}}}, []tree.Item{card}, Types{}, time.Unix(0, 0))
		if got := paths(plan); err != nil || !slices.Equal(got, want) {
			t.Errorf("%s: got %v %v, want %v", selection, got, err, want)
		}
	}
}

func paths(plan Plan) []string {
	var out []string
	for _, f := range plan.Files {
		out = append(out, f.Path)
	}
	return out
}

func TestEachRevisionIsNamedByItsOwnType(t *testing.T) {
	item := tree.Item{ID: "A", Type: "student_id", Kind: tree.KindDocument, Head: "new", Revisions: []tree.Revision{
		{ID: "old", Paper: "old", Type: "id_card", Digest: "a"},
		{ID: "new", Paper: "new", Type: "student_id", Digest: "b"},
	}}
	for revision, want := range map[int]string{0: "student_id", 1: "id_card", 2: "student_id"} {
		if got := KeysOf(item, revision)["type"]; got != want {
			t.Errorf("revision %d has type %q, want %q", revision, got, want)
		}
	}
}
