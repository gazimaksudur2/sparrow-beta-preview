package items

import "testing"

func TestPageSlug(t *testing.T) {
	cases := []struct {
		path string
		slug string
		ok   bool
	}{
		{"/", "home", true},
		{"", "home", true},
		{"/privacy-policy", "privacy-policy", true},
		{"/privacy-policy/", "privacy-policy", true},
		{"/blog/untitled-post-wrurmp", "untitled-post-wrurmp", true},
		{"/a/b/c", "c", true},
		{"/api/v1/health", "", false},
		{"/static/img/x.svg", "", false},
		{"/healthz", "", false},
		{"/images/x.png", "", false},
		{"/header", "", false},
		{"/footer", "", false},
		{"/header/", "", false},
		{"/footer/", "", false},
		{"/.", "home", true},  // path.Clean("/.") == "/"
		{"/..", "home", true}, // path.Clean("/..") == "/"
	}

	for _, tc := range cases {
		slug, ok := PageSlug(tc.path)
		if ok != tc.ok || slug != tc.slug {
			t.Fatalf("PageSlug(%q)=(%q,%v); want (%q,%v)", tc.path, slug, ok, tc.slug, tc.ok)
		}
	}
}

func TestFragments(t *testing.T) {
	frags, ok := Fragments("/blog/untitled-post-wrurmp")
	if !ok {
		t.Fatal("expected ok")
	}
	want := []string{"header", "untitled-post-wrurmp", "footer"}
	if len(frags) != len(want) {
		t.Fatalf("got %#v", frags)
	}
	for i := range want {
		if frags[i] != want[i] {
			t.Fatalf("got %#v want %#v", frags, want)
		}
	}

	if _, ok := Fragments("/api/x"); ok {
		t.Fatal("reserved path should fail")
	}
}

func TestURL(t *testing.T) {
	got := URL("https://cdn.example.com/preview/", "home")
	want := "https://cdn.example.com/preview/home.json"
	if got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}
