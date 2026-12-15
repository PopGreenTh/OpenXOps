package taxonomy

import (
	"testing"

	"github.com/PopGreenTh/OpenXOps/record/urn"
)

const cloudDoc = `tenant: { code: testtnt, name: Test tenant }
lzs:
  - code: main
    name: Main
    csp: aws
    currency: USD
    management_account: "111111111111"
    ou_paths:
      - code: checkout-prod
        name: Prod
        path: /Workloads/Checkout/Prod
        accounts:
          - { code: chk-prod, name: chk-prod, ref_id: "200000000001" }
      - { code: by-id, name: By id, ref_id: ou-7 }
      - { code: top, name: Top, path: / }
`

func TestCloudURNs(t *testing.T) {
	tax, err := Parse([]byte(cloudDoc))
	if err != nil {
		t.Fatal(err)
	}
	lz := urn.Tenant("testtnt").Child("lzc", "main")
	c := tax.Cloud("MAIN")
	prod := DiscoveredOU{ID: "ou-3", Path: "/Workloads/Checkout/Prod", Name: "Prod"}
	otherProd := DiscoveredOU{ID: "ou-4", Path: "/Workloads/Payments/Prod", Name: "Prod"}

	cases := []struct {
		name string
		got  urn.URN
		want string
	}{
		{"a listed OU, by path", c.OUURN(lz, prod), "urn:tnt:testtnt:lzc:main:org:checkout-prod"},
		{"a listed OU, by ref_id", c.OUURN(lz, DiscoveredOU{ID: "ou-7", Path: "/Anywhere", Name: "Seven"}), "urn:tnt:testtnt:lzc:main:org:by-id"},
		{"an unlisted OU is the slug of its name", c.OUURN(lz, otherProd), "urn:tnt:testtnt:lzc:main:org:prod"},
		{"an unlisted OU with a CamelCase name", c.OUURN(lz, DiscoveredOU{ID: "ou-5", Path: "/Shared Services", Name: "SharedServices"}), "urn:tnt:testtnt:lzc:main:org:shared-services"},
		{"the root, listed", c.OUURN(lz, DiscoveredOU{ID: "r-1", Path: "/", Name: "Root"}), "urn:tnt:testtnt:lzc:main:org:top"},
		{"a listed account", c.AccountURN(lz, prod, DiscoveredAccount{ID: "200000000001", Name: "anything"}), "urn:tnt:testtnt:lzc:main:org:checkout-prod:acc:chk-prod"},
		{"an unlisted account is the slug of its name", c.AccountURN(lz, prod, DiscoveredAccount{ID: "200000000002", Name: "Chk NonProd"}), "urn:tnt:testtnt:lzc:main:org:checkout-prod:acc:chk-non-prod"},
		{"an unlisted account without a name", c.AccountURN(lz, prod, DiscoveredAccount{ID: "200000000003"}), "urn:tnt:testtnt:lzc:main:org:checkout-prod:acc:200000000003"},
		{"an account outside the inventory, listed", c.UnknownAccountURN(lz, "200000000001"), "urn:tnt:testtnt:lzc:main:org:unknown:acc:chk-prod"},
		{"an account outside the inventory, unlisted", c.UnknownAccountURN(lz, "300000000009"), "urn:tnt:testtnt:lzc:main:org:unknown:acc:300000000009"},
	}
	for _, tc := range cases {
		if tc.got.String() != tc.want {
			t.Errorf("%s: got %s, want %s", tc.name, tc.got, tc.want)
		}
		if !urn.ValidURN(tc.got.String()) {
			t.Errorf("%s: %s breaks the URN rule", tc.name, tc.got)
		}
	}

	t.Run("the root, unlisted, is root whatever its name", func(t *testing.T) {
		got := Taxonomy{}.Cloud("main").OUURN(lz, DiscoveredOU{ID: "r-1", Path: "/", Name: "Org Root"})
		if got.String() != "urn:tnt:testtnt:lzc:main:org:root" {
			t.Fatal(got)
		}
	})
	t.Run("an LZ the taxonomy does not list uses names only", func(t *testing.T) {
		unknown := tax.Cloud("other")
		got := unknown.AccountURN(urn.Tenant("testtnt").Child("lzc", "unalloc"), prod, DiscoveredAccount{ID: "200000000001", Name: "stray"})
		if got.String() != "urn:tnt:testtnt:lzc:unalloc:org:prod:acc:stray" {
			t.Fatal(got)
		}
	})
}

func TestPathName(t *testing.T) {
	for in, want := range map[string]string{"/": "", "": "", "/Prod": "Prod", "/Workloads/Checkout/Prod": "Prod", "/A/": "A"} {
		if got := PathName(in); got != want {
			t.Errorf("PathName(%q) = %q, want %q", in, got, want)
		}
	}
}

const namesDoc = `tenant: { code: testtnt, name: Test tenant }
lzs:
  - code: main
    name: Main landing zone
    ref_name: management
    csp: aws
    currency: USD
    management_account: "111111111111"
    ou_paths:
      - { code: checkout, name: Checkout team, ref_name: Checkout Team, path: /Workloads/Checkout }
      - { code: prod, name: Production, ref_name: Prod, path: /Workloads/Checkout/Prod, ref_id: ou-3 }
      - { code: plain, name: Plain, path: /Plain }
      - code: root
        name: Root
        path: /
        accounts:
          - { code: chk-prod, name: Checkout production, ref_id: "200000000001", ref_name: chk-prod-old }
          - { code: same, name: Same name, ref_id: "200000000002", ref_name: same }
          - { code: bare, name: Bare, ref_id: "200000000003" }
`

// TestCloudNames checks the Cloud names table of D-070.
func TestCloudNames(t *testing.T) {
	tax, err := Parse([]byte(namesDoc))
	if err != nil {
		t.Fatal(err)
	}
	c := tax.Cloud("main")

	ou := []struct {
		name string
		ou   DiscoveredOU
		want Names
	}{
		{"listed, ref_name differs", DiscoveredOU{ID: "ou-2", Path: "/Workloads/Checkout", Name: "Checkout"},
			Names{Name: "Checkout team", RefName: "Checkout Team", Mismatch: true, Taxonomy: "Checkout Team", Discovered: "Checkout"}},
		{"listed by ref_id, ref_name equal", DiscoveredOU{ID: "ou-3", Path: "/anywhere", Name: "Prod"},
			Names{Name: "Production", RefName: "Prod"}},
		{"listed without a ref_name", DiscoveredOU{ID: "ou-4", Path: "/Plain", Name: "PlainOU"},
			Names{Name: "Plain", RefName: "PlainOU"}},
		{"unlisted", DiscoveredOU{ID: "ou-5", Path: "/Other", Name: "Other"}, Names{Name: "Other", RefName: "Other"}},
		{"the root, listed", DiscoveredOU{ID: "r-1", Path: "/", Name: "Root"}, Names{Name: "Root", RefName: "Root"}},
		{"the root with no name", DiscoveredOU{ID: "r-9", Path: "/"}, Names{Name: "Root", RefName: "Root"}},
	}
	for _, tc := range ou {
		if got := c.OUNames(tc.ou); got != tc.want {
			t.Errorf("OU %s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}

	acct := []struct {
		name string
		a    DiscoveredAccount
		want Names
	}{
		{"listed, ref_name differs", DiscoveredAccount{ID: "200000000001", Name: "chk-prod"},
			Names{Name: "Checkout production", RefName: "chk-prod-old", Mismatch: true, Taxonomy: "chk-prod-old", Discovered: "chk-prod"}},
		{"listed, ref_name equal", DiscoveredAccount{ID: "200000000002", Name: "same"}, Names{Name: "Same name", RefName: "same"}},
		{"listed without a ref_name", DiscoveredAccount{ID: "200000000003", Name: "bare-aws"}, Names{Name: "Bare", RefName: "bare-aws"}},
		{"unlisted", DiscoveredAccount{ID: "200000000004", Name: "loose"}, Names{Name: "loose", RefName: "loose"}},
		{"listed, nothing discovered", DiscoveredAccount{ID: "200000000001"}, Names{Name: "Checkout production", RefName: "chk-prod-old"}},
		{"unlisted, nothing discovered", DiscoveredAccount{ID: "300000000009"}, Names{}},
	}
	for _, tc := range acct {
		if got := c.AccountNames(tc.a); got != tc.want {
			t.Errorf("account %s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}

	lz := []struct {
		name, discovered string
		want             Names
	}{
		{"ref_name differs", "management-aws", Names{Name: "Main landing zone", RefName: "management", Mismatch: true, Taxonomy: "management", Discovered: "management-aws"}},
		{"ref_name equal", "management", Names{Name: "Main landing zone", RefName: "management"}},
		{"management account not discovered", "", Names{Name: "Main landing zone", RefName: "management"}},
	}
	for _, tc := range lz {
		if got := c.LZNames(tc.discovered); got != tc.want {
			t.Errorf("LZ %s: got %+v, want %+v", tc.name, got, tc.want)
		}
	}

	t.Run("an LZ with no ref_name takes the discovered name of its management account", func(t *testing.T) {
		tax, err := Parse([]byte("tenant: { code: testtnt, name: T }\nlzs:\n  - { code: main, name: Main, csp: aws, currency: USD, management_account: \"1\" }\n"))
		if err != nil {
			t.Fatal(err)
		}
		if got := tax.Cloud("main").LZNames("mgmt"); got != (Names{Name: "Main", RefName: "mgmt"}) {
			t.Fatalf("got %+v", got)
		}
	})
	t.Run("an LZ the taxonomy does not list has no taxonomy names", func(t *testing.T) {
		if got := tax.Cloud("other").AccountNames(DiscoveredAccount{ID: "200000000001", Name: "stray"}); got != (Names{Name: "stray", RefName: "stray"}) {
			t.Fatalf("got %+v", got)
		}
	})
}
