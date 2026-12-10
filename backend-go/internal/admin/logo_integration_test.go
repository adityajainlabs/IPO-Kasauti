package admin

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

// Logo aur website: asli DB par store, audit trigger, ipo_public.logo_url aur DB ke check constraints.
func TestIntegrationLogoAndWebsite(t *testing.T) {
	st, super := integration(t)
	ctx := context.Background()
	var ok bool
	if err := super.QueryRow(ctx, `select exists (select 1 from pg_catalog.pg_attribute
		where attrelid = 'public.ipo_public'::regclass and attname = 'logo_url')`).Scan(&ok); err != nil || !ok {
		t.Skip("20261216000100 not applied")
	}
	const by = "admin@example.com"
	// Audit log append-only hai: purane runs ki rows rehti hain, isliye sirf is run ki ginti.
	var began time.Time
	if err := super.QueryRow(ctx, `select clock_timestamp()`).Scan(&began); err != nil {
		t.Fatal(err)
	}
	logo := "https://cdn.example.com/storage/v1/object/public/ipo-logos/" + itIPO + "/0123456789ab.png"

	changed, err := st.SetLogo(ctx, itIPO, logo, by)
	if err != nil || !changed {
		t.Fatal(changed, err)
	}
	if a := latestAudit(t, st); a.Action != "ipo.logo.insert" || a.AdminEmail != by || a.OldValue != nil || *a.NewValue != logo || *a.IPOID != itIPO {
		t.Fatalf("%+v", a)
	}
	// Wahi dobara: kuch nahi likha.
	if changed, err := st.SetLogo(ctx, itIPO, logo, by); err != nil || changed {
		t.Fatal(changed, err)
	}
	// Public view (ipo_api ke haq se) me logo_url; ipo_api table ko nahi chhoo sakta.
	tx, err := super.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer tx.Rollback(ctx) //nolint:errcheck
	if _, err := tx.Exec(ctx, `set local role ipo_api`); err != nil {
		t.Fatal(err)
	}
	var got *string
	if err := tx.QueryRow(ctx, `select logo_url from public.ipo_public where id = $1`, itIPO).Scan(&got); err != nil || got == nil || *got != logo {
		t.Fatal(got, err)
	}
	if _, err := tx.Exec(ctx, `select 1 from public.ipo_settings`); err == nil {
		t.Fatal("ipo_api ipo_settings padh sakta hai")
	}
	_ = tx.Rollback(ctx)

	// Website: set, badlo, hatao. Logo waisa hi rahe; prefix/series ki audit row na bane.
	site := "https://www.example.com"
	if changed, err := st.SetWebsite(ctx, itIPO, &site, by); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if a := latestAudit(t, st); a.Action != "ipo.website.update" || a.OldValue != nil || *a.NewValue != site {
		t.Fatalf("%+v", a)
	}
	if changed, err := st.SetWebsite(ctx, itIPO, nil, by); err != nil || !changed {
		t.Fatal(changed, err)
	}
	if a := latestAudit(t, st); a.Action != "ipo.website.update" || *a.OldValue != site || a.NewValue != nil {
		t.Fatalf("%+v", a)
	}
	list, err := st.ListIPOs(ctx, 500)
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, i := range list {
		if i.ID == itIPO {
			found = i.LogoURL != nil && *i.LogoURL == logo && i.Website == nil
		}
	}
	if !found {
		t.Fatal("list me logo nahi")
	}
	// Doosri audit rows nahi bani (sirf 1 logo + 2 website).
	var n int
	if err := super.QueryRow(ctx, `select count(*) from public.admin_audit_log where ipo_id = $1 and admin_email = $2
		and action not like 'ipo.logo.%' and action not like 'ipo.website.%' and at >= $3`, itIPO, by, began).Scan(&n); err != nil || n != 0 {
		t.Fatal(n, err)
	}
	// DB ke check: http, space, 200 se lamba nahi chalta.
	for _, bad := range []string{"http://example.com/a.png", "https://example.com/a b.png", "https://example.com/" + strings.Repeat("a", 200)} {
		if _, err := st.SetLogo(ctx, itIPO, bad, by); err == nil {
			t.Fatalf("%q DB ne maan liya", bad[:30])
		}
	}
	if _, err := st.SetLogo(ctx, "99999999-9999-4999-8999-999999999999", logo, by); !errors.Is(err, ErrNotFound) {
		t.Fatal(err)
	}
}
