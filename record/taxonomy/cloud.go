package taxonomy

import (
	"strings"

	"github.com/PopGreenTh/OpenXOps/record/urn"
)

// Unknown is the OU code of an account that has cost but is not in the inventory (D-059).
const Unknown = "unknown"

// DiscoveredOU is an OU as the cloud names it: its id, path and display name.
type DiscoveredOU struct {
	ID, Path, Name string
}

// DiscoveredAccount is an account as the cloud names it: its id and display name. Name is "" when none is
// known, as for an account that has cost but is not in the inventory.
type DiscoveredAccount struct {
	ID, Name string
}

// Cloud holds the codes the taxonomy gives to the OUs and accounts of one LZ (D-059). The zero
// value lists none, as under an LZ the taxonomy does not know.
type Cloud struct {
	ouByID   map[string]entry // OU id -> entry, for entries with a ref_id
	ouByPath map[string]entry // path -> entry, for entries without one
	acctByID map[string]entry // account id -> entry
	lz       entry            // the LZ's own entry; its code is "" when the LZ is not listed
}

// entry is what the taxonomy says about one cloud node: its code and its two names (D-070).
type entry struct{ code, name, refName string }

// Cloud returns the codes the taxonomy lists for the LZ with this code, in any case.
func (t Taxonomy) Cloud(lz string) Cloud {
	c := Cloud{ouByID: map[string]entry{}, ouByPath: map[string]entry{}, acctByID: map[string]entry{}}
	for _, l := range t.LZs {
		if !Same(l.Code, lz) {
			continue
		}
		c.lz = entry{l.Code, l.Name, l.RefName}
		for _, ou := range l.OUPaths {
			e := entry{ou.Code, ou.Name, ou.RefName}
			switch {
			case ou.RefID != "":
				c.ouByID[ou.RefID] = e
			case ou.Path != "":
				c.ouByPath[ou.Path] = e
			}
			for _, a := range ou.Accounts {
				if a.RefID != "" {
					c.acctByID[a.RefID] = entry{a.Code, a.Name, a.RefName}
				}
			}
		}
	}
	return c
}

// OUCode is the code of a discovered OU: the `code` of the `ou_paths` entry that matches it (by
// ref_id when the entry has one, else by path), else the slug of its name. The root, `/`, is
// `root` unless the taxonomy lists it.
func (c Cloud) OUCode(ou DiscoveredOU) string {
	if e, ok := c.listedOU(ou); ok {
		return e.code
	}
	if strings.Trim(ou.Path, "/") == "" {
		return "root"
	}
	return urn.Slug(ou.Name)
}

// AccountCode is the code of an account: the `code` of its `accounts` entry, else the slug of its
// name, else its id when no name is known.
func (c Cloud) AccountCode(a DiscoveredAccount) string {
	if e, ok := c.acctByID[a.ID]; ok {
		return e.code
	}
	if a.Name != "" {
		return urn.Slug(a.Name)
	}
	return a.ID
}

// OUURN is the URN of an OU: `<lz>:org:<OU code>` (D-059). lz is the LZ's URN.
func (c Cloud) OUURN(lz urn.URN, ou DiscoveredOU) urn.URN {
	return lz.Child("org", c.OUCode(ou))
}

// AccountURN is the URN of an account: `<URN of its OU>:acc:<account code>`.
func (c Cloud) AccountURN(lz urn.URN, ou DiscoveredOU, a DiscoveredAccount) urn.URN {
	return c.OUURN(lz, ou).Child("acc", c.AccountCode(a))
}

// UnknownOUURN is the URN of the OU an account outside the inventory sits under.
func UnknownOUURN(lz urn.URN) urn.URN { return lz.Child("org", Unknown) }

// UnknownAccountURN is the URN of an account that has cost but is not in the inventory: under
// `org:unknown`, with its taxonomy code, else its id.
func (c Cloud) UnknownAccountURN(lz urn.URN, id string) urn.URN {
	return UnknownOUURN(lz).Child("acc", c.AccountCode(DiscoveredAccount{ID: id}))
}

// PathName is the last segment of an OU path (`/Workloads/Prod` gives `Prod`), "" for the root.
func PathName(path string) string {
	path = strings.TrimRight(path, "/")
	return path[strings.LastIndex(path, "/")+1:]
}

// listedOU finds the `ou_paths` entry that matches a discovered OU: by ref_id when the entry has
// one, else by path.
func (c Cloud) listedOU(ou DiscoveredOU) (entry, bool) {
	if e, ok := c.ouByID[ou.ID]; ok && ou.ID != "" {
		return e, true
	}
	e, ok := c.ouByPath[ou.Path]
	return e, ok
}

// Names are the two names of a cloud node (D-070): Name is the tenant's, RefName the cloud's.
// Mismatch is true when the taxonomy gave a `ref_name` and the cloud's name is a different,
// non-empty one; the taxonomy's `ref_name` is then the one kept, and the caller writes a
// `ref-name-mismatch` finding naming both.
type Names struct {
	Name, RefName string
	Mismatch      bool
	Taxonomy      string // the taxonomy's ref_name, set when Mismatch
	Discovered    string // the discovered name, set when Mismatch
}

// names applies the Cloud names table (D-070) to one node: listed is the taxonomy entry, if any,
// and discovered the name the cloud gave.
func names(e entry, listed bool, discovered string) Names {
	n := Names{Name: discovered, RefName: discovered}
	if listed && e.name != "" {
		n.Name = e.name
	}
	if listed && e.refName != "" {
		n.RefName = e.refName
		if discovered != "" && discovered != e.refName {
			n.Mismatch, n.Taxonomy, n.Discovered = true, e.refName, discovered
		}
	}
	return n
}

// OUNames are the names of a discovered OU. The root's discovered name defaults to `Root`.
func (c Cloud) OUNames(ou DiscoveredOU) Names {
	e, listed := c.listedOU(ou)
	if ou.Name == "" && strings.Trim(ou.Path, "/") == "" {
		ou.Name = "Root"
	}
	return names(e, listed, ou.Name)
}

// AccountNames are the names of a discovered account.
func (c Cloud) AccountNames(a DiscoveredAccount) Names {
	e, listed := c.acctByID[a.ID]
	return names(e, listed, a.Name)
}

// LZNames are the names of the LZ: its taxonomy `name`, and its `ref_name`, else the discovered
// name of its management account ("" when that account was not discovered). The LZ has the
// taxonomy's name even when the taxonomy lists no LZ with this code, as the empty string.
func (c Cloud) LZNames(managementName string) Names {
	n := names(c.lz, c.lz.code != "", managementName)
	n.Name = c.lz.name
	return n
}
