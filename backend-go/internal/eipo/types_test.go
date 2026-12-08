package eipo

import (
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestNumberReadsNumbersAndStrings(t *testing.T) {
	cases := []struct {
		in    string
		want  float64
		valid bool
		raw   string
	}{
		{`100`, 100, true, "100"}, {`"100"`, 100, true, "100"}, {`" 350.5 "`, 350.5, true, "350.5"},
		{`"1,50,000"`, 150000, true, "1,50,000"}, {`null`, 0, false, ""}, {`""`, 0, false, ""},
		{`"abc"`, 0, false, "abc"}, {`"NaN"`, 0, false, "NaN"}, {`true`, 0, false, "true"},
	}
	for _, c := range cases {
		var n Number
		if err := json.Unmarshal([]byte(c.in), &n); err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		v, ok := n.Float()
		if v != c.want || ok != c.valid || n.Raw() != c.raw {
			t.Fatalf("%s: got %v %v %q", c.in, v, ok, n.Raw())
		}
	}
	if p := NewNumber(-1).Positive(); p != nil {
		t.Fatal("negative Positive nahi")
	}
}

func TestNumberRoundTrip(t *testing.T) {
	var v struct{ A, B, C Number }
	if err := json.Unmarshal([]byte(`{"A":"100","B":null,"C":"x"}`), &v); err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(v)
	if string(b) != `{"A":100,"B":null,"C":"x"}` {
		t.Fatalf("%s", b)
	}
}

func TestFlag(t *testing.T) {
	cases := map[string][2]bool{ // [value, valid]
		`true`: {true, true}, `false`: {false, true}, `"Y"`: {true, true}, `"n"`: {false, true},
		`"YES"`: {true, true}, `1`: {true, true}, `0`: {false, true}, `null`: {false, false}, `"maybe"`: {false, false},
	}
	for in, want := range cases {
		var f Flag
		if err := json.Unmarshal([]byte(in), &f); err != nil {
			t.Fatal(err)
		}
		if v, ok := f.Bool(); v != want[0] || ok != want[1] {
			t.Fatalf("%s: %v %v", in, v, ok)
		}
	}
}

func TestTextAcceptsNonStrings(t *testing.T) {
	var v struct{ A, B, C Text }
	if err := json.Unmarshal([]byte(`{"A":" x ","B":123,"C":null}`), &v); err != nil {
		t.Fatal(err)
	}
	if v.A != "x" || v.B != "123" || v.C != "" {
		t.Fatalf("%+v", v)
	}
}

func TestIPOMasterNestedAndRaw(t *testing.T) {
	in := `{"symbol":"X","categoryDetails":[{"code":"RETAIL","startTime":"10:00:00","endTime":"17:00:00",
		"lastDayEndTime":"16:00:00"}],"subCategorySettings":[{"caCode":"RETAIL","subCatCode":"IND",
		"minValue":0,"maxValue":"200000","allowCutOff":"Y","discountType":"","discountPrice":null,
		"maxQuantity":540,"allowUpi":true,"maxUpiLimit":"500000"}],"unknownField":1}`
	var m IPOMaster
	if err := json.Unmarshal([]byte(in), &m); err != nil {
		t.Fatal(err)
	}
	s := m.SubCategorySettings[0]
	maxV, _ := s.MaxValue.Float()
	if m.CategoryDetails[0].Code != "RETAIL" || maxV != 200000 || !s.AllowCutOff.IsTrue() || !s.AllowUpi.IsTrue() {
		t.Fatalf("%+v", m)
	}
	if string(m.Raw) != in {
		t.Fatal("Raw asli row nahi hai")
	}
}

func TestIPOMasterCutOffPriceKey(t *testing.T) {
	var m IPOMaster
	if err := json.Unmarshal([]byte(`{"cutOffPrice":152.0}`), &m); err != nil {
		t.Fatal(err)
	}
	if v, ok := m.CutoffPrice.Float(); !ok || v != 152 {
		t.Fatalf("cutOffPrice = %v %v", v, ok)
	}
}

func TestDemandAndCatwiseKeys(t *testing.T) {
	var d []Demand
	_ = json.Unmarshal([]byte(`[{"cutOffIndicator":true,"series":"EQ","absoluteQuantity":100,
		"cumulativeQuantity":"100","absoluteBidCount":1,"cumulativeBidCount":1},
		{"cutOffIndicator":false,"price":"121.5","absoluteQuantity":200}]`), &d)
	p, _ := d[1].Price.Float()
	if !d[0].CutOffIndicator.IsTrue() || d[1].CutOffIndicator.IsTrue() || p != 121.5 || d[0].Series != "EQ" {
		t.Fatalf("%+v", d)
	}
	var c []Catwise
	_ = json.Unmarshal([]byte(`[{"category":"QIB","subCategory":"FII"},{"category":"RETAIL","subcategory":"IND"}]`), &c)
	if c[0].SubCategory != "FII" || c[1].SubCategory != "IND" {
		t.Fatalf("%+v", c)
	}
}

func TestDates(t *testing.T) {
	d, ok := ParseDate("03-01-2019")
	if !ok || !d.Equal(time.Date(2019, 1, 3, 0, 0, 0, 0, IST)) {
		t.Fatal(d)
	}
	if d, ok := ParseDate("15-05-2021 09:34:15"); !ok || d.Day() != 15 {
		t.Fatal("datetime ka date hissa")
	}
	for _, bad := range []string{"2019-01-03", "", "03-01-2019x", "31-02-2019"} {
		if _, ok := ParseDate(bad); ok {
			t.Fatalf("%q maan liya", bad)
		}
	}
	dt, ok := ParseDateTime("15-05-2021 09:34:15")
	if !ok || dt.UTC() != time.Date(2021, 5, 15, 4, 4, 15, 0, time.UTC) {
		t.Fatal(dt)
	}
	if d, ok := ParseTime("17:30:05"); !ok || d != 17*time.Hour+30*time.Minute+5*time.Second {
		t.Fatal(d)
	}
	if FormatDate(time.Date(2026, 12, 7, 20, 0, 0, 0, time.UTC)) != "08-12-2026" {
		t.Fatal("FormatDate IST me nahi")
	}
}

func TestErrorKinds(t *testing.T) {
	e := &Error{Op: "login", Msg: "x", Kind: ErrAuth}
	if !errors.Is(e, ErrAuth) || !errors.Is(e, ErrEIPO) || errors.Is(e, ErrRateLimited) {
		t.Fatal("errors.Is galat")
	}
	if got := reasonText(strings.Repeat("a", 150)+"\n", "-"); len(got) != 100 {
		t.Fatalf("len = %d", len(got))
	}
	if reasonText("  ", "fallback") != "fallback" || reasonText("a\nb", "") != "a b" {
		t.Fatal("reasonText")
	}
}
